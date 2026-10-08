@echo off
setlocal
echo =====================================================================
echo BUILDING PRODUCTION ARTIFACTS (BACKEND, WORKER, FRONTEND)
echo =====================================================================

REM Ensure Go is in PATH
if exist "C:\Users\JAY\go\bin\go.exe" set "PATH=%PATH%;C:\Users\JAY\go\bin"

echo [1/3] Building Go Backend API...
cd /d "%~dp0..\backend"
if not exist "bin" mkdir bin
go build -v -o bin/api.exe ./cmd/api
if %ERRORLEVEL% neq 0 (
    echo [ERROR] Backend build failed!
    exit /b %ERRORLEVEL%
)
echo [OK] Backend binary generated at backend/bin/api.exe

echo [2/3] Building Go Worker Daemon...
cd /d "%~dp0..\worker"
if not exist "bin" mkdir bin
go build -v -o bin/worker.exe ./cmd/worker
if %ERRORLEVEL% neq 0 (
    echo [ERROR] Worker build failed!
    exit /b %ERRORLEVEL%
)
echo [OK] Worker binary generated at worker/bin/worker.exe

echo [3/3] Building Next.js Frontend...
cd /d "%~dp0..\frontend"
if exist "package.json" (
    call cmd /c "npm run build"
    if %ERRORLEVEL% neq 0 (
        echo [ERROR] Frontend build failed!
        exit /b %ERRORLEVEL%
    )
    echo [OK] Next.js frontend built successfully!
)

echo =====================================================================
echo ALL BUILDS COMPLETED SUCCESSFULLY!
echo =====================================================================
endlocal
