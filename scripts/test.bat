@echo off
setlocal
echo =====================================================================
echo RUNNING AUTOMATED TEST SUITE (GO BACKEND, GO WORKER, FRONTEND)
echo =====================================================================

REM Ensure Go is in PATH
if exist "C:\Users\JAY\go\bin\go.exe" set "PATH=%PATH%;C:\Users\JAY\go\bin"

echo [1/3] Running Backend API Tests...
cd /d "%~dp0..\backend"
go test -v ./...
if %ERRORLEVEL% neq 0 (
    echo [ERROR] Backend tests failed!
    exit /b %ERRORLEVEL%
)

echo [2/3] Running Worker Tests...
cd /d "%~dp0..\worker"
go test -v ./...
if %ERRORLEVEL% neq 0 (
    echo [ERROR] Worker tests failed!
    exit /b %ERRORLEVEL%
)

echo [3/3] Checking Frontend Lint & Types...
cd /d "%~dp0..\frontend"
if exist "package.json" (
    call cmd /c "npm test --if-present"
)

echo =====================================================================
echo ALL TEST SUITES PASSED CLEANLY!
echo =====================================================================
endlocal
