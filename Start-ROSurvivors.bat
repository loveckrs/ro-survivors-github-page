@echo off
setlocal
cd /d "%~dp0"
title RO Survivors - TCP 8080
set "WEBROOT=ro-survivors-frontend-2026-12-02"
if not exist "%WEBROOT%\index.html" (
    echo [ERROR] Game files not found.
    pause
    exit /b 1
)
set "PYTHON="
python --version >nul 2>&1 && set "PYTHON=python"
if not defined PYTHON (
    py -3 --version >nul 2>&1 && set "PYTHON=py -3"
)
if not defined PYTHON (
    echo [ERROR] Python 3 not found. Install Python 3 first.
    pause
    exit /b 1
)
echo ==========================================
echo RO Survivors - Test Web Server
echo Local:  http://127.0.0.1:8080
echo Public: http://114.32.114.14:8080
echo Keep this window open. Ctrl+C to stop.
echo ==========================================
%PYTHON% -m http.server 8080 --bind 0.0.0.0 --directory "%WEBROOT%"
echo Server stopped. Check the messages above.
pause
