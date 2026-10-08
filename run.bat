@echo off
echo ========================================================
echo        OmniVerify Pro - Email Verification Platform
echo        ZeroBounce & Hunter.io Alternative
echo ========================================================
echo.

REM Check Node.js
where node >nul 2>&1
if %errorlevel% equ 0 (
    echo [OK] Starting OmniVerify Pro with Node.js on http://127.0.0.1:8000 ...
    start http://127.0.0.1:8000
    node server.js
    pause
    exit /b
)

REM Fallback to Python
where python >nul 2>&1
if %errorlevel% equ 0 (
    echo [OK] Starting OmniVerify Pro with Python FastAPI...
    start http://127.0.0.1:8000
    python -m uvicorn main:app --host 127.0.0.1 --port 8000 --reload
    pause
    exit /b
)

echo [ERROR] Neither Node.js nor Python was found on PATH.
pause
