@echo off
setlocal
cd /d "%~dp0"
where go >nul 2>&1 || (echo Go 1.23+ is required. & pause & exit /b 1)
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H windowsgui" -o GTAIV_ANKP_Setup_1.6.3.exe .
if errorlevel 1 (echo Build failed. & pause & exit /b 1)
echo Build complete: GTAIV_ANKP_Setup_1.6.3.exe
pause
