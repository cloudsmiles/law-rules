@echo off
setlocal
call "%~dp0run.cmd" --auto-trial 3
set "RESULT=%ERRORLEVEL%"
if not "%RESULT%"=="0" pause
exit /b %RESULT%
