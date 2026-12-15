@echo off
setlocal
cd /d "%~dp0"
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H windowsgui" -o OCR-PDF-Studio-Update.exe .
if errorlevel 1 (
  echo Build fehlgeschlagen.
  pause
  exit /b 1
)
echo OCR-PDF-Studio-Update.exe wurde erstellt.
pause
endlocal
