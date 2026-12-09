#Requires -Version 5.1
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$IdentityName,
    [Parameter(Mandatory)][string]$Publisher,
    [Parameter(Mandatory)][string]$PublisherDisplayName,
    [string]$ThenExe,
    [string]$OutDir,
    [string]$MakeAppx
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$version = (Get-Content -LiteralPath (Join-Path $repoRoot 'internal/release/VERSION') -Raw).Trim()
if (!$ThenExe) { $ThenExe = Join-Path $repoRoot 'dist/Then.exe' }
if (!$OutDir) { $OutDir = Join-Path $repoRoot 'dist' }
$binary = Get-Item -LiteralPath $ThenExe
if ($binary.VersionInfo.ProductVersion -ne $version) {
    throw "Build Then $version for Windows x64 and pass its executable with -ThenExe."
}
$pe = [IO.BinaryReader]::new($binary.OpenRead())
try {
    $pe.BaseStream.Position = 0x3c
    $pe.BaseStream.Position = $pe.ReadUInt32()
    if ($pe.ReadUInt32() -ne 0x00004550 -or $pe.ReadUInt16() -ne 0x8664) {
        throw 'Then.exe must be a Windows x64 executable.'
    }
} finally {
    $pe.Dispose()
}
if (!$MakeAppx) {
    $sdkBin = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits/10/bin'
    $tool = Get-ChildItem -LiteralPath $sdkBin -Directory |
        Where-Object { $_.Name -match '^\d+\.\d+\.\d+\.\d+$' } |
        Sort-Object -Property { [version]$_.Name } -Descending |
        ForEach-Object { Join-Path $_.FullName 'x64/makeappx.exe' } |
        Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } |
        Select-Object -First 1
    if (!$tool) { throw 'MakeAppx.exe is required. Install the Windows SDK or specify -MakeAppx.' }
    $MakeAppx = $tool
}

[IO.Directory]::CreateDirectory($OutDir) | Out-Null
$out = (Resolve-Path -LiteralPath $OutDir).Path
$stage = Join-Path $out ('_store-' + [Guid]::NewGuid().ToString('N'))
$assets = Join-Path $stage 'Assets'
[IO.Directory]::CreateDirectory($assets) | Out-Null
try {
    Copy-Item -LiteralPath $binary.FullName -Destination (Join-Path $stage 'Then.exe')
    Copy-Item -LiteralPath (Join-Path $repoRoot 'THIRD_PARTY_LICENSES') -Destination $stage -Recurse

    Add-Type -AssemblyName System.Drawing
    $icon = [Drawing.Image]::FromFile((Join-Path $repoRoot 'internal/brand/assets/icon-256.png'))
    try {
        foreach ($size in 44, 50, 150) {
            $bitmap = [Drawing.Bitmap]::new($size, $size)
            $graphics = [Drawing.Graphics]::FromImage($bitmap)
            try {
                $graphics.InterpolationMode = [Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
                $graphics.DrawImage($icon, 0, 0, $size, $size)
                $bitmap.Save((Join-Path $assets "Logo$size.png"), [Drawing.Imaging.ImageFormat]::Png)
            } finally {
                $graphics.Dispose()
                $bitmap.Dispose()
            }
        }
    } finally {
        $icon.Dispose()
    }

    $nameXML = [Security.SecurityElement]::Escape($IdentityName)
    $publisherXML = [Security.SecurityElement]::Escape($Publisher)
    $publisherDisplayXML = [Security.SecurityElement]::Escape($PublisherDisplayName)
    $manifest = @"
<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
         xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
         xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
         IgnorableNamespaces="uap rescap">
  <Identity Name="$nameXML" Publisher="$publisherXML" Version="$version.0" ProcessorArchitecture="x64" />
  <Properties>
    <DisplayName>Then</DisplayName>
    <PublisherDisplayName>$publisherDisplayXML</PublisherDisplayName>
    <Logo>Assets\Logo50.png</Logo>
  </Properties>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.19041.0" MaxVersionTested="10.0.19041.0" />
  </Dependencies>
  <Resources>
    <Resource Language="ja-JP" />
  </Resources>
  <Applications>
    <Application Id="Then" Executable="Then.exe" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="Then" Description="Then"
          Square150x150Logo="Assets\Logo150.png" Square44x44Logo="Assets\Logo44.png" BackgroundColor="transparent" />
    </Application>
  </Applications>
  <Capabilities>
    <rescap:Capability Name="runFullTrust" />
  </Capabilities>
</Package>
"@
    [IO.File]::WriteAllText((Join-Path $stage 'AppxManifest.xml'), $manifest)
    $package = Join-Path $out "Then-$version-windows-amd64.msix"
    & $MakeAppx pack /d $stage /p $package /o
    if ($LASTEXITCODE -ne 0) { throw "MakeAppx failed with exit code $LASTEXITCODE." }
    Get-FileHash -Algorithm SHA256 -LiteralPath $package
} finally {
    $resolvedStage = (Resolve-Path -LiteralPath $stage).Path
    if ([IO.Path]::GetDirectoryName($resolvedStage) -eq $out -and
        [IO.Path]::GetFileName($resolvedStage) -match '^_store-[a-f0-9]{32}$') {
        Remove-Item -LiteralPath $resolvedStage -Recurse -Force
    }
}
