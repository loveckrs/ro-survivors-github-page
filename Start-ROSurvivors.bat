@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0backend"

title RO Survivors 遊戲伺服器

echo ==========================================
echo       RO Survivors 遊戲伺服器
echo ==========================================
echo.

echo [1/3] 正在更新 Go 依賴...
go mod tidy
if errorlevel 1 goto failed

echo [2/3] 正在設定資料庫連線...
set "RO_DB_PASSWORD=root"

echo [3/3] 正在啟動遊戲伺服器...
echo.
echo 本機網址：http://localhost:8080
echo.

go run .
if errorlevel 1 goto failed

pause
exit /b 0

:failed
echo.
echo [錯誤] 伺服器啟動失敗！
pause
exit /b 1