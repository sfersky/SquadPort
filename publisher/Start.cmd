@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0"
"%~dp0Publisher.exe"
if errorlevel 1 (
 echo Не удалось подготовить выпуск. Проверьте сообщение выше и GUIDE.txt.
 pause
 exit /b 1
)
echo Дальше следуйте инструкции в GUIDE.txt.
pause
