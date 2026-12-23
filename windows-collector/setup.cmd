@echo off
setlocal
cd /d "%~dp0"
where uv >nul 2>&1
if not errorlevel 1 (
    set UV_SYSTEM_CERTS=true
    if not exist ".venv\Scripts\python.exe" uv venv --python 3.12 .venv
    if not exist ".venv\Scripts\python.exe" exit /b 1
    uv pip install --python ".venv\Scripts\python.exe" -r requirements.txt || exit /b 1
) else (
    if not exist ".venv\Scripts\python.exe" py -3 -m venv .venv
    if not exist ".venv\Scripts\python.exe" python -m venv .venv
    ".venv\Scripts\python.exe" -m pip install -r requirements.txt || exit /b 1
)
call run.cmd --status
