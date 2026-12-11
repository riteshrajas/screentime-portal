@echo off
setlocal

set "EXE_PATH="
if exist "%~dp0ScreenTimePortal.exe" (
    set "EXE_PATH=%~dp0ScreenTimePortal.exe"
) else if exist "%~dp0..\ScreenTimePortal.exe" (
    set "EXE_PATH=%~dp0..\ScreenTimePortal.exe"
) else if exist "%ProgramFiles%\ScreenTimePortal\ScreenTimePortal.exe" (
    set "EXE_PATH=%ProgramFiles%\ScreenTimePortal\ScreenTimePortal.exe"
)

if "%EXE_PATH%"=="" (
    echo [ScreenTime Portal] ERROR: Could not find ScreenTimePortal.exe.
    echo Checked:
    echo   "%~dp0ScreenTimePortal.exe"
    echo   "%~dp0..\ScreenTimePortal.exe"
    echo   "%ProgramFiles%\ScreenTimePortal\ScreenTimePortal.exe"
    echo.
    pause
    exit /b 1
)

start "" "%EXE_PATH%" --portable %*

endlocal
exit /b 0
