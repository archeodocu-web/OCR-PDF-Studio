@echo off
setlocal
cd /d "%~dp0"
title OCR PDF Studio - Einrichtung ohne WinGet
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0Setup-OCR.ps1"
if errorlevel 1 (
  echo.
  echo Die Einrichtung ist fehlgeschlagen. Die Details stehen oben und in Setup-OCR.log.
  pause
)
endlocal
