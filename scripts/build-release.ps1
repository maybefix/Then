#Requires -Version 5.1
<#
.SYNOPSIS
    Then Native の配布バイナリと Windows 向け ZIP パッケージ、SHA256SUMS.txt を生成します。
#>
[CmdletBinding()]
param(
    [string]$Version = "0.7.0",
    [string]$OutDir = "",
    [switch]$AllPlatforms,
    [switch]$SkipTests,
    [switch]$PackageOnly
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$repoRoot = (Resolve-Path (Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) "..")).Path
if ([string]::IsNullOrWhiteSpace($OutDir)) {
    $OutDir = Join-Path $repoRoot "dist"
}
New-Item -ItemType Directory -Path $OutDir -Force | Out-Null

Push-Location $repoRoot
try {
    if (-not $SkipTests) {
        Write-Host "Running go test -count=1 ./..."
        & go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) {
            throw "go test failed with exit code $LASTEXITCODE"
        }
    }

    $winExe = Join-Path $OutDir "ThenNative-writing.exe"
    $artifacts = @($winExe)

    if (-not $PackageOnly) {
        $env:CGO_ENABLED = "0"
        $env:GOOS = "windows"
        $env:GOARCH = "amd64"
        Write-Host "Building Windows amd64 -> $winExe"
        & go build -trimpath -ldflags "-H=windowsgui -X main.appVersion=$Version" -o $winExe .
        if ($LASTEXITCODE -ne 0) {
            throw "Windows build failed"
        }

        if ($AllPlatforms) {
            $macBin = Join-Path $OutDir "then-native-writing-darwin-arm64"
            $env:GOOS = "darwin"
            $env:GOARCH = "arm64"
            Write-Host "Building macOS arm64 -> $macBin"
            & go build -trimpath -ldflags "-X main.appVersion=$Version" -o $macBin .
            if ($LASTEXITCODE -ne 0) {
                throw "macOS build failed"
            }
            $artifacts += $macBin

            $linuxBin = Join-Path $OutDir "then-native-writing-linux-amd64"
            $env:GOOS = "linux"
            $env:GOARCH = "amd64"
            Write-Host "Building Linux amd64 -> $linuxBin"
            & go build -trimpath -ldflags "-X main.appVersion=$Version" -o $linuxBin .
            if ($LASTEXITCODE -ne 0) {
                throw "Linux build failed"
            }
            $artifacts += $linuxBin
        }
    } else {
        if (-not (Test-Path -LiteralPath $winExe -PathType Leaf)) {
            throw "Windows binary not found: $winExe"
        }
        if ($AllPlatforms) {
            foreach ($bin in @("then-native-writing-darwin-arm64", "then-native-writing-linux-amd64")) {
                $p = Join-Path $OutDir $bin
                if (Test-Path -LiteralPath $p -PathType Leaf) {
                    $artifacts += $p
                }
            }
        }
    }

    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue

    # Portable + installer-ready Windows ZIP
    $stageDir = Join-Path $OutDir ("_stage-win-" + $Version)
    if (Test-Path -LiteralPath $stageDir) {
        Remove-Item -LiteralPath $stageDir -Recurse -Force
    }
    New-Item -ItemType Directory -Path $stageDir -Force | Out-Null
    Copy-Item -LiteralPath $winExe -Destination (Join-Path $stageDir "ThenNative.exe") -Force
    Copy-Item -LiteralPath (Join-Path $repoRoot "scripts\install-windows.ps1") -Destination $stageDir -Force
    Copy-Item -LiteralPath (Join-Path $repoRoot "scripts\uninstall-windows.ps1") -Destination $stageDir -Force
    Copy-Item -LiteralPath (Join-Path $repoRoot "DISTRIBUTION.md") -Destination $stageDir -Force

    $quickStart = @"
Then Native $Version (Windows x64)
==================================

1. ポータブル起動（インストール不要）
   ThenNative.exe をそのまま実行できます。

2. ユーザー領域へのインストール・上書き更新（Tauri 版と共存可能）
   PowerShell で次を実行してください:
     powershell -ExecutionPolicy Bypass -File .\install-windows.ps1 -Version $Version

   配置先: %LocalAppData%\ThenNative\ThenNative.exe
   設定先: %AppData%\ThenNative\app-state.json
   ※ Tauri 版 Then (%LocalAppData%\Then / %AppData%\local.then) は一切変更しません。

3. Tauri 版 Then からの設定・履歴の引き継ぎ
   起動ポータル、または「設定 → ファイルと起動」の「Tauri 版から引き継ぐ…」から
   引き継ぎたい項目だけを選んでコピーできます（Tauri 版のファイルは読み取り専用）。

4. PDF 書き出し用の任意フォント
   ThenNative.exe と同じ場所に fonts\ フォルダを置き Noto CJK OTF を配置すると、
   Vivliostyle PDF 出力で自動使用されます（未配置時は Windows 標準和文フォントを使用）。
"@
    Set-Content -LiteralPath (Join-Path $stageDir "README-Windows.txt") -Value $quickStart -Encoding UTF8

    $zipPath = Join-Path $OutDir "ThenNative-$Version-windows-amd64.zip"
    if (Test-Path -LiteralPath $zipPath) {
        Remove-Item -LiteralPath $zipPath -Force
    }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [System.IO.Compression.ZipFile]::CreateFromDirectory(
        $stageDir,
        $zipPath,
        [System.IO.Compression.CompressionLevel]::Optimal,
        $false
    )
    Remove-Item -LiteralPath $stageDir -Recurse -Force
    $artifacts += $zipPath

    $sumLines = foreach ($file in $artifacts) {
        $h = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
        "$h  $(Split-Path -Leaf $file)"
    }
    $sumPath = Join-Path $OutDir "SHA256SUMS.txt"
    Set-Content -LiteralPath $sumPath -Value $sumLines -Encoding UTF8

    Write-Host "Release artifacts written to $OutDir"
    $sumLines | ForEach-Object { Write-Host "  $_" }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Pop-Location
}
