#Requires -Version 5.1
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$PackagePath,
    [string]$Makensis = "makensis.exe",
    [string]$OutDir = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repoRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot "..")).Path
$package = (Resolve-Path -LiteralPath $PackagePath).Path
$compiler = (Get-Command $Makensis -CommandType Application -ErrorAction Stop).Source
$version = (Get-Content -LiteralPath (Join-Path $repoRoot "internal\release\VERSION") -Raw).Trim()
if ($version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Invalid Then version: $version"
}
if (-not $OutDir) {
    $OutDir = Split-Path -Parent $package
}
New-Item -ItemType Directory -Path $OutDir -Force | Out-Null
$outputRoot = (Resolve-Path -LiteralPath $OutDir).Path
$setup = Join-Path $outputRoot "Then-$version-windows-amd64-setup.exe"
if (Test-Path -LiteralPath $setup) {
    throw "Setup already exists: $setup"
}
$stage = Join-Path $outputRoot ("_setup-" + [Guid]::NewGuid().ToString("N"))

try {
    $payload = Join-Path $stage "payload"
    Expand-Archive -LiteralPath $package -DestinationPath $payload
    $exe = Get-Item -LiteralPath (Join-Path $payload "Then.exe")
    if ($exe.VersionInfo.ProductName -ne "Then" -or $exe.VersionInfo.ProductVersion -ne $version -or
        $exe.VersionInfo.OriginalFilename -ne "Then.exe") {
        throw "The Windows package must contain Then $version."
    }
    foreach ($file in "install-windows.ps1", "uninstall-windows.ps1") {
        if (-not (Test-Path -LiteralPath (Join-Path $payload $file) -PathType Leaf)) {
            throw "The Windows package is missing $file."
        }
    }

    $temporarySetup = Join-Path $stage (Split-Path -Leaf $setup)
    $icon = Join-Path $repoRoot "internal\brand\assets\icon.ico"
    $source = Join-Path $PSScriptRoot "windows-installer.nsi"
    & $compiler /INPUTCHARSET UTF8 /V3 "/DTHEN_VERSION=$version" "/DTHEN_PAYLOAD=$payload" "/DTHEN_ICON=$icon" "/DTHEN_OUT=$temporarySetup" $source
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $temporarySetup -PathType Leaf)) {
        throw "NSIS failed to produce a setup executable."
    }
    Move-Item -LiteralPath $temporarySetup -Destination $setup
    Get-FileHash -LiteralPath $setup -Algorithm SHA256
} finally {
    if (Test-Path -LiteralPath $stage -PathType Container) {
        $resolvedStage = (Resolve-Path -LiteralPath $stage).Path
        if ((Split-Path -Parent $resolvedStage) -eq $outputRoot -and
            (Split-Path -Leaf $resolvedStage) -match '^_setup-[0-9a-f]{32}$') {
            Remove-Item -LiteralPath $resolvedStage -Recurse -Force
        }
    }
}
