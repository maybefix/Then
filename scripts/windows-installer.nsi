Unicode true
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"

Name "Then ${THEN_VERSION}"
OutFile "${THEN_OUT}"
Icon "${THEN_ICON}"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ShowInstDetails show

VIProductVersion "${THEN_VERSION}.0"
VIAddVersionKey /LANG=1033 "ProductName" "Then"
VIAddVersionKey /LANG=1033 "FileDescription" "Then Setup"
VIAddVersionKey /LANG=1033 "ProductVersion" "${THEN_VERSION}"
VIAddVersionKey /LANG=1033 "FileVersion" "${THEN_VERSION}"
VIAddVersionKey /LANG=1033 "LegalCopyright" "Copyright (c) 2026 MaybeFix"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_LANGUAGE "Japanese"
!insertmacro MUI_LANGUAGE "English"

Function .onInit
    ${IfNot} ${RunningX64}
        SetErrorLevel 1
        IfSilent unsupported
        MessageBox MB_OK|MB_ICONSTOP "Then Setup requires a 64-bit version of Windows."
unsupported:
        Quit
    ${EndIf}
FunctionEnd

Section
    InitPluginsDir
    SetOutPath "$PLUGINSDIR"
    File /r "${THEN_PAYLOAD}\*"

    ${GetParameters} $0
    StrCpy $1 ""
    ${GetOptions} $0 "/SkipShortcuts" $2
    IfErrors +2
        StrCpy $1 "$1 -SkipShortcuts"
    ${GetOptions} $0 "/SkipRegistry" $2
    IfErrors +2
        StrCpy $1 "$1 -SkipRegistry"

    ; A caller using PowerShell 7 can pass a module path that omits Windows PowerShell modules.
    System::Call 'Kernel32::SetEnvironmentVariableW(w "PSModulePath", w "$WINDIR\System32\WindowsPowerShell\v1.0\Modules") i'
    ${DisableX64FSRedirection}
    nsExec::ExecToStack '"$WINDIR\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\install-windows.ps1" -Version ${THEN_VERSION}$1'
    ${EnableX64FSRedirection}
    Pop $0
    Pop $2
    DetailPrint "$2"
    StrCmp $0 "0" done
    GetTempFileName $3
    FileOpen $4 "$3" w
    FileWriteUTF16LE /BOM $4 "Then Setup exit code: $0$\r$\n$2"
    FileClose $4
    SetErrorLevel 1
    IfSilent exitFailed
    MessageBox MB_OK|MB_ICONSTOP "Then のセットアップに失敗しました。ログ: $3"
    Abort
exitFailed:
    Quit
done:
SectionEnd
