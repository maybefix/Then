@echo off
setlocal
set "THEN_NATIVE_STATE_DIR=%~dp0winui-profile"
if not exist "%~dp0Then.exe" exit /b 1
if not exist "%THEN_NATIVE_STATE_DIR%\" mkdir "%THEN_NATIVE_STATE_DIR%"
if not exist "%THEN_NATIVE_STATE_DIR%\" exit /b 1
if not exist "%THEN_NATIVE_STATE_DIR%\app-state.json" (
  >"%THEN_NATIVE_STATE_DIR%\app-state.json" echo {"settings":{"theme":"winui-light","showDocumentTabIcons":true}}
)
start "" "%~dp0Then.exe"
