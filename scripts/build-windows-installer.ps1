#Requires -Version 5.1
<#
.SYNOPSIS
    Then の Windows x64 向け NSIS セットアップ EXE (Then-<Version>-windows-amd64-setup.exe) を生成します。
#>
[CmdletBinding()]
param(
    [string]$Version = "0.8.0",
    [string]$SourceExe = "",
    [string]$OutDir = "",
    [string]$Makensis = "",
    [switch]$SkipBuild
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

if ($Version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Invalid Then version: $Version"
}

$repoRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot "..")).Path
if ([string]::IsNullOrWhiteSpace($OutDir)) {
    $OutDir = Join-Path $repoRoot "dist"
}
New-Item -ItemType Directory -Path $OutDir -Force | Out-Null
$outputRoot = (Resolve-Path -LiteralPath $OutDir).Path

if ([string]::IsNullOrWhiteSpace($SourceExe)) {
    $SourceExe = Join-Path $repoRoot "dist\ThenNative-writing.exe"
}

if (-not $SkipBuild) {
    Push-Location $repoRoot
    try {
        $env:CGO_ENABLED = "0"
        $env:GOOS = "windows"
        $env:GOARCH = "amd64"
        Write-Host "Building Windows amd64 -> $SourceExe (version $Version)"
        & go build -trimpath -ldflags "-H=windowsgui -X main.appVersion=$Version" -o $SourceExe .
        if ($LASTEXITCODE -ne 0) {
            throw "Windows build failed"
        }
    } finally {
        Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
        Pop-Location
    }
}

$resolvedExe = (Resolve-Path -LiteralPath $SourceExe).Path
$exeInfo = (Get-Item -LiteralPath $resolvedExe).VersionInfo
if ($exeInfo.ProductName -ne "Then" -or $exeInfo.ProductVersion -ne $Version) {
    throw "Executable version mismatch (got ProductName=$($exeInfo.ProductName) ProductVersion=$($exeInfo.ProductVersion), want Then $Version). Run 'go generate .' and rebuild."
}

if ([string]::IsNullOrWhiteSpace($Makensis)) {
    $cmd = Get-Command "makensis.exe" -CommandType Application -ErrorAction SilentlyContinue
    if ($cmd) {
        $Makensis = $cmd.Source
    } else {
        $bundled = Join-Path $repoRoot ".tmp\nsis-3.13-portable\nsis-3.13\makensis.exe"
        if (Test-Path -LiteralPath $bundled -PathType Leaf) {
            $Makensis = $bundled
        }
    }
}
if ([string]::IsNullOrWhiteSpace($Makensis) -or -not (Test-Path -LiteralPath $Makensis -PathType Leaf)) {
    throw "makensis.exe が見つかりません。NSIS をインストールするか -Makensis でパスを指定してください。"
}

$setup = Join-Path $outputRoot "Then-$Version-windows-amd64-setup.exe"
$stage = Join-Path $outputRoot ("_setup-" + [Guid]::NewGuid().ToString("N"))

try {
    $payload = Join-Path $stage "payload"
    New-Item -ItemType Directory -Path $payload -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot "install-windows.ps1") -Destination $payload -Force
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot "uninstall-windows.ps1") -Destination $payload -Force
    $licenses = Join-Path $repoRoot "THIRD_PARTY_LICENSES"
    if (Test-Path -LiteralPath $licenses -PathType Container) {
        Copy-Item -LiteralPath $licenses -Destination $payload -Recurse -Force
    }

    $temporarySetup = Join-Path $stage (Split-Path -Leaf $setup)
    $icon = Join-Path $repoRoot "internal\brand\assets\icon.ico"
    $nsi = Join-Path $PSScriptRoot "windows-installer.nsi"
    & $Makensis /INPUTCHARSET UTF8 /V2 "/DTHEN_VERSION=$Version" "/DTHEN_PAYLOAD=$payload" "/DTHEN_EXE=$resolvedExe" "/DTHEN_ICON=$icon" "/DTHEN_OUT=$temporarySetup" $nsi
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $temporarySetup -PathType Leaf)) {
        throw "NSIS failed to produce a setup executable."
    }

    $setupInfo = (Get-Item -LiteralPath $temporarySetup).VersionInfo
    if ($setupInfo.ProductName -ne "Then" -or $setupInfo.ProductVersion -ne $Version) {
        throw "Unexpected setup executable version metadata."
    }

    Move-Item -LiteralPath $temporarySetup -Destination $setup -Force
    $hash = (Get-FileHash -LiteralPath $setup -Algorithm SHA256).Hash.ToLowerInvariant()
    Write-Host "Installer written: $setup"
    Write-Host "SHA-256: $hash"
} finally {
    if (Test-Path -LiteralPath $stage -PathType Container) {
        $resolvedStage = (Resolve-Path -LiteralPath $stage).Path
        if ((Split-Path -Parent $resolvedStage) -eq $outputRoot -and
            (Split-Path -Leaf $resolvedStage) -match '^_setup-[0-9a-f]{32}$') {
            Remove-Item -LiteralPath $resolvedStage -Recurse -Force
        }
    }
}
