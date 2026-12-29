#Requires -Version 5.1
<#
.SYNOPSIS
    Then を Windows のユーザー領域へインストールまたは上書き更新します。
.DESCRIPTION
    Tauri 版 Then (%LocalAppData%\Then / %AppData%\local.then) とは別の場所
    (%LocalAppData%\ThenNative / %AppData%\ThenNative) に配置するため、
    Tauri 版を残したまま安全に共存・試行・更新できます。
#>
[CmdletBinding()]
param(
    [string]$SourceExe = "",
    [string]$InstallDir = "",
    [string]$Version = "",
    [switch]$DesktopShortcut,
    [switch]$SkipShortcuts,
    [switch]$SkipRegistry,
    [switch]$Force
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path

if ([string]::IsNullOrWhiteSpace($SourceExe)) {
    $candidates = @(
        (Join-Path $scriptDir "Then.exe"),
        (Join-Path $scriptDir "..\dist\Then.exe")
    )
    foreach ($cand in $candidates) {
        if (Test-Path -LiteralPath $cand -PathType Leaf) {
            $SourceExe = (Resolve-Path -LiteralPath $cand).Path
            break
        }
    }
}

if ([string]::IsNullOrWhiteSpace($SourceExe) -or -not (Test-Path -LiteralPath $SourceExe -PathType Leaf)) {
    throw "実行ファイルが見つかりません。-SourceExe で Then.exe のパスを指定してください。"
}
$exeVersion = (Get-Item -LiteralPath $SourceExe).VersionInfo.ProductVersion
if ($exeVersion -notmatch '^\d+\.\d+\.\d+$' -or ($Version -and $Version -ne $exeVersion)) {
    throw "実行ファイルの製品バージョンを確認してください。実行ファイル: $exeVersion / 指定値: $Version"
}
$Version = $exeVersion

if ([string]::IsNullOrWhiteSpace($InstallDir)) {
    $InstallDir = Join-Path $env:LOCALAPPDATA "ThenNative"
}

$InstallDir = [IO.Path]::GetFullPath($InstallDir).TrimEnd('\')
if ($InstallDir -eq (Join-Path $env:LOCALAPPDATA "Then")) {
    throw "この場所には旧版の Then がインストールされます。別のインストール先を指定してください。"
}
$targetExe = Join-Path $InstallDir "Then.exe"
$previousExe = Join-Path $InstallDir "ThenNative.exe"
$ownedExePaths = @($targetExe, $previousExe)
$isUpdate = (Test-Path -LiteralPath $targetExe -PathType Leaf) -or (Test-Path -LiteralPath $previousExe -PathType Leaf)
$mode = if ($isUpdate) { "update" } else { "fresh" }

# 同名の旧版もあり得るので、実行ファイルのフルパスで照合する。
$running = @(Get-Process -Name "Then","ThenNative" -ErrorAction SilentlyContinue | Where-Object {
    try {
        $_.Path -and $ownedExePaths -contains $_.Path
    } catch {
        $false
    }
})
if ($running.Count -gt 0) {
    if (-not $Force) {
        throw "Then が実行中です。アプリを閉じてから再実行するか、-Force を指定してください。"
    }
    foreach ($proc in $running) {
        $proc.CloseMainWindow() | Out-Null
    }
    Start-Sleep -Milliseconds 800
    foreach ($proc in $running) {
        if (-not $proc.HasExited) {
            Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
        }
    }
}

New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null

# 既存のアプリデータ (%AppData%\ThenNative) と復旧データ (%LocalAppData%\ThenNative\recovery) は一切消さずに実行ファイルのみ置換
$tempExe = Join-Path $InstallDir (".ThenNative." + [Guid]::NewGuid().ToString("N") + ".tmp")
try {
    Copy-Item -LiteralPath $SourceExe -Destination $tempExe -Force
    Move-Item -LiteralPath $tempExe -Destination $targetExe -Force
} catch {
    if (Test-Path -LiteralPath $tempExe) {
        Remove-Item -LiteralPath $tempExe -Force -ErrorAction SilentlyContinue
    }
    throw
}

# アンインストーラを同梱コピー（自己完結して削除できるようにする）
$uninstallSrc = Join-Path $scriptDir "uninstall-windows.ps1"
$uninstallDst = Join-Path $InstallDir "uninstall-windows.ps1"
if ((Test-Path -LiteralPath $uninstallSrc -PathType Leaf) -and -not [string]::Equals($uninstallSrc, $uninstallDst, [System.StringComparison]::OrdinalIgnoreCase)) {
    Copy-Item -LiteralPath $uninstallSrc -Destination $uninstallDst -Force
}

# ライセンス表記があれば同梱コピー
$licenseSrc = Join-Path $scriptDir "THIRD_PARTY_LICENSES"
$licenseDst = Join-Path $InstallDir "THIRD_PARTY_LICENSES"
if ((Test-Path -LiteralPath $licenseSrc -PathType Container) -and -not [string]::Equals($licenseSrc, $licenseDst, [System.StringComparison]::OrdinalIgnoreCase)) {
    New-Item -ItemType Directory -Path $licenseDst -Force | Out-Null
    Get-ChildItem -LiteralPath $licenseSrc -File | ForEach-Object {
        Copy-Item -LiteralPath $_.FullName -Destination $licenseDst -Force
    }
}

$hash = (Get-FileHash -LiteralPath $targetExe -Algorithm SHA256).Hash.ToLowerInvariant()
$manifest = [ordered]@{
    product      = "Then"
    version      = $Version
    mode         = $mode
    installedAt  = (Get-Date).ToString("o")
    exePath      = $targetExe
    sha256       = $hash
    stateDir     = (Join-Path $env:APPDATA "ThenNative")
    recoveryDir  = (Join-Path $InstallDir "recovery")
}
$manifestPath = Join-Path $InstallDir "install-manifest.json"
$manifest | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $manifestPath -Encoding UTF8

function New-AppShortcut([string]$ShortcutPath) {
    $shortcut = $shell.CreateShortcut($ShortcutPath)
    if ((Test-Path -LiteralPath $ShortcutPath -PathType Leaf) -and $ownedExePaths -notcontains $shortcut.TargetPath) {
        return
    }
    $shortcut.TargetPath = $targetExe
    $shortcut.WorkingDirectory = $InstallDir
    $shortcut.Description = "Then"
    $shortcut.IconLocation = "$targetExe,0"
    $shortcut.Save()
}

function Remove-PreviousShortcuts([string]$Directory) {
    $removed = $false
    foreach ($name in "Then Native.lnk", "Then (Go).lnk") {
        $path = Join-Path $Directory $name
        if ((Test-Path -LiteralPath $path -PathType Leaf) -and $ownedExePaths -contains $shell.CreateShortcut($path).TargetPath) {
            Remove-Item -LiteralPath $path -Force
            $removed = $true
        }
    }
    return $removed
}

if (-not $SkipShortcuts) {
    $shell = New-Object -ComObject WScript.Shell
    $startMenuDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
    if (Test-Path -LiteralPath $startMenuDir -PathType Container) {
        $group = Join-Path $startMenuDir "Then"
        New-Item -ItemType Directory -Path $group -Force | Out-Null
        New-AppShortcut (Join-Path $group "Then.lnk")
        [void](Remove-PreviousShortcuts $startMenuDir)
    }
    $desktopDir = [Environment]::GetFolderPath("Desktop")
    if ($desktopDir -and (Test-Path -LiteralPath $desktopDir -PathType Container)) {
        $previousDesktopShortcut = Remove-PreviousShortcuts $desktopDir
        if ($DesktopShortcut -or $previousDesktopShortcut) {
            New-AppShortcut (Join-Path $desktopDir "Then.lnk")
        }
    }
}

if (-not $SkipRegistry) {
    $regPath = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\ThenNative"
    New-Item -Path $regPath -Force | Out-Null
    $sizeKB = [int][Math]::Ceiling((Get-Item -LiteralPath $targetExe).Length / 1KB)
    $uninstallCmd = "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$uninstallDst`""
    Set-ItemProperty -Path $regPath -Name "DisplayName" -Value "Then"
    Set-ItemProperty -Path $regPath -Name "DisplayVersion" -Value $Version
    Set-ItemProperty -Path $regPath -Name "Publisher" -Value "Then"
    Set-ItemProperty -Path $regPath -Name "InstallLocation" -Value $InstallDir
    Set-ItemProperty -Path $regPath -Name "DisplayIcon" -Value "$targetExe,0"
    Set-ItemProperty -Path $regPath -Name "UninstallString" -Value $uninstallCmd
    Set-ItemProperty -Path $regPath -Name "EstimatedSize" -Type DWord -Value $sizeKB
    Set-ItemProperty -Path $regPath -Name "NoModify" -Type DWord -Value 1
    Set-ItemProperty -Path $regPath -Name "NoRepair" -Type DWord -Value 1
}

if (Test-Path -LiteralPath $previousExe -PathType Leaf) {
    Remove-Item -LiteralPath $previousExe -Force
}

$actionLabel = if ($isUpdate) { "更新" } else { "インストール" }
# Prepare the local PDFium compilation cache before the first launch.
try {
    Write-Host "PDF の表示を準備しています。"
    Start-Process -FilePath $targetExe -ArgumentList "--prepare-pdf" -WindowStyle Hidden -Wait
} catch {
    Write-Warning "PDF の表示は次回起動時に準備します。"
}

Write-Host "Then $Version の${actionLabel}が完了しました。"
Write-Host "  配置先: $targetExe"
Write-Host "  SHA-256: $hash"

$tauriState = Join-Path $env:APPDATA "local.then\app-state.json"
if (Test-Path -LiteralPath $tauriState -PathType Leaf -ErrorAction SilentlyContinue) {
    Write-Host "  共存確認: Tauri 版 Then の設定 ($tauriState) は変更していません。"
    Write-Host "  設定や履歴を引き継ぐには、Then の起動ポータルまたは「設定 → ファイルと起動」から「Tauri 版から引き継ぐ…」を実行してください。"
}
