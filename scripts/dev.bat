@echo off
setlocal
echo =====================================================================
echo STARTING EMAIL VERIFIER PRO LOCAL DEVELOPMENT SERVERS
echo =====================================================================

REM Ensure Go is in PATH
if exist "C:\Users\JAY\go\bin\go.exe" set "PATH=%PATH%;C:\Users\JAY\go\bin"

echo [1/2] Starting Go Backend API (Port 8080)...
start "Go API Server" cmd /k "cd /d %~dp0..\backend && go run ./cmd/api"

echo [2/2] Starting Next.js Frontend (Port 3000)...
start "Next.js Frontend" cmd /k "cd /d %~dp0..\frontend && npm run dev"

echo.
echo Dev servers launched in separate windows!
echo - Backend API:  http://localhost:8080/healthz
echo - Frontend UI:  http://localhost:3000
echo =====================================================================
endlocal
