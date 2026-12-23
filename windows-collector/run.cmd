@echo off
setlocal
set "PY=%~dp0.venv\Scripts\python.exe"
if not exist "%PY%" (
    echo Run setup.cmd first.
    exit /b 1
)
if "%~1"=="" (
    "%PY%" -X utf8 "%~dp0collector.py" --scan --loop
) else (
    "%PY%" -X utf8 "%~dp0collector.py" %*
)
