@echo off
setlocal
call "%~dp0run.cmd" --trial 3
set "RESULT=%ERRORLEVEL%"
pause
exit /b %RESULT%
