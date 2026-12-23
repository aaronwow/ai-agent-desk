@echo off
rem Double-click to start on Windows. Arguments are passed on, e.g. start.bat -port 8791
rem Keep this file UTF-8 with CRLF line endings, or cmd may misread the Chinese text.
chcp 65001 >nul
cd /d "%~dp0"
set "PATH=%PATH%;%ProgramFiles%\Go\bin"
where go >nul 2>nul
if errorlevel 1 goto nogo
echo 正在启动，第一次要下载依赖并编译，请稍等……
go run . %*
if errorlevel 1 pause
exit /b

:nogo
echo 没有找到 Go，请先安装：https://go.dev/dl/ ，装好后再双击一次。
pause
exit /b 1
