@echo off
setlocal
set "APP_DIR=%~dp0"
set "STARTUP_DIR=%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup"
set "BAT_TARGET=%STARTUP_DIR%\LofiDesk-Start.bat"

(
  echo @echo off
  echo cd /d "%APP_DIR%"
  echo start "" "%APP_DIR%lofidesk.exe"
) > "%BAT_TARGET%"

echo LofiDesk berhasil ditambahkan ke Windows Startup!
echo File startup: "%BAT_TARGET%"
pause
