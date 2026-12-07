@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0"
where node >nul 2>&1
if errorlevel 1 (
  echo 找不到 Node.js，請先安裝 Node.js 再重開。
  pause
  exit /b 1
)
node tools\map-editor.mjs
pause
