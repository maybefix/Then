#Requires -Version 5.1
<#
.SYNOPSIS
    Then を Windows のユーザー領域からアンインストールします。
.DESCRIPTION
    既定ではアプリ本体・ショートカット・アンインストール登録のみを削除し、
    設定 (%AppData%\ThenNative) と復旧データ (%LocalAppData%\ThenNative\recovery) は保護します。
    Tauri 版 Then (%LocalAppData%\Then / %AppData%\local.then) や作品ライブラリには一切触れません。
#>
[CmdletBinding()]
param(
    [string]$InstallDir = "",
    [string]$StateDir = "",
    [switch]$RemoveUserData,
    [switch]$SkipShortcuts,
    [switch]$SkipRegistry,
    [switch]$Force
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($InstallDir)) {
    $InstallDir = Join-Path $env:LOCALAPPDATA "ThenNative"
}
if ([string]::IsNullOrWhiteSpace($StateDir)) {
    $StateDir = Join-Path $env:APPDATA "ThenNative"
}

$InstallDir = [IO.Path]::GetFullPath($InstallDir).TrimEnd('\')
if ($InstallDir -eq (Join-Path $env:LOCALAPPDATA "Then")) {
    throw "この場所は旧版 Then のインストール先です。"
}
$ownedExePaths = @((Join-Path $InstallDir "Then.exe"), (Join-Path $InstallDir "ThenNative.exe"))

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
        Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
    }
    Start-Sleep -Milliseconds 400
}

foreach ($rel in @("Then.exe", "ThenNative.exe", "install-manifest.json")) {
    $p = Join-Path $InstallDir $rel
    if (Test-Path -LiteralPath $p -PathType Leaf) {
        Remove-Item -LiteralPath $p -Force
    }
}

$licenseDir = Join-Path $InstallDir "THIRD_PARTY_LICENSES"
if (Test-Path -LiteralPath $licenseDir -PathType Container) {
    Remove-Item -LiteralPath $licenseDir -Recurse -Force
}

if (-not $SkipShortcuts) {
    $shortcuts = @(
        (Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Then\Then.lnk"),
        (Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Then (Go).lnk"),
        (Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Then Native.lnk")
    )
    $desktop = [Environment]::GetFolderPath("Desktop")
    if ($desktop) {
        $shortcuts += (Join-Path $desktop "Then.lnk"), (Join-Path $desktop "Then (Go).lnk"), (Join-Path $desktop "Then Native.lnk")
    }
    $shell = New-Object -ComObject WScript.Shell
    foreach ($lnk in $shortcuts) {
        if (-not [string]::IsNullOrWhiteSpace($lnk) -and (Test-Path -LiteralPath $lnk -PathType Leaf)) {
            $shortcut = $shell.CreateShortcut($lnk)
            if ($ownedExePaths -contains $shortcut.TargetPath) {
                Remove-Item -LiteralPath $lnk -Force
            }
        }
    }
}

if (-not $SkipRegistry) {
    $regPath = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\ThenNative"
    if (Test-Path -LiteralPath $regPath) {
        Remove-Item -LiteralPath $regPath -Recurse -Force
    }
}

if ($RemoveUserData) {
    $recoveryDir = Join-Path $InstallDir "recovery"
    if (Test-Path -LiteralPath $recoveryDir) {
        Remove-Item -LiteralPath $recoveryDir -Recurse -Force
    }
    if (-not [string]::IsNullOrWhiteSpace($StateDir) -and (Test-Path -LiteralPath $StateDir)) {
        Remove-Item -LiteralPath $StateDir -Recurse -Force
    }
}

# 自分自身のコピー以外が空なら InstallDir を片付ける（recovery が残っている場合は保持）
if (Test-Path -LiteralPath $InstallDir -PathType Container) {
    $remaining = @(Get-ChildItem -LiteralPath $InstallDir -Force | Where-Object { $_.Name -ne "uninstall-windows.ps1" })
    if ($remaining.Count -eq 0) {
        $selfCopy = Join-Path $InstallDir "uninstall-windows.ps1"
        if ((Test-Path -LiteralPath $selfCopy) -and -not [string]::Equals($MyInvocation.MyCommand.Path, $selfCopy, [System.StringComparison]::OrdinalIgnoreCase)) {
            Remove-Item -LiteralPath $selfCopy -Force -ErrorAction SilentlyContinue
        }
        $after = @(Get-ChildItem -LiteralPath $InstallDir -Force -ErrorAction SilentlyContinue)
        if ($after.Count -eq 0) {
            Remove-Item -LiteralPath $InstallDir -Force -ErrorAction SilentlyContinue
        }
    }
}

Write-Host "Then のアンインストールが完了しました。"
if (-not $RemoveUserData) {
    Write-Host "  設定 ($StateDir) および未保存復旧データ・作品ライブラリは保持しています。"
}
Write-Host "  Tauri 版 Then および作品ライブラリは変更していません。"
