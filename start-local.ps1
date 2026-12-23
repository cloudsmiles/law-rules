param([switch]$NoBrowser)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
$homeDir = Join-Path $env:LOCALAPPDATA 'LawRules'
$dbDir = Join-Path $homeDir 'data'
$bin = Join-Path $env:ProgramFiles 'MySQL\MySQL Server 8.0\bin'
$site = 'http://127.0.0.1:5173/'
New-Item -ItemType Directory -Path $homeDir -Force | Out-Null
$keys = Join-Path $homeDir 'keys.txt'
if (!(Test-Path -LiteralPath $keys)) {
    1..3 | ForEach-Object { [guid]::NewGuid().ToString('N') } | Set-Content -Encoding ASCII -LiteralPath $keys
}
$adminKey, $dbKey, $rootKey = Get-Content -LiteralPath $keys
function Test-LocalPort([int]$port) {
    $tcp = New-Object System.Net.Sockets.TcpClient
    try { $tcp.Connect('127.0.0.1',$port); return $true } catch { return $false } finally { $tcp.Dispose() }
}
function Confirm-Listener([int]$port, [string]$expected) {
    $listener = Get-NetTCPConnection -LocalAddress '127.0.0.1' -LocalPort $port -State Listen
    if ((Get-Process -Id $listener.OwningProcess).Path -ne $expected) { throw "Port $port is occupied." }
}
function Wait-LocalPort([int]$port, $process) {
    for ($i=0; $i -lt 90; $i++) {
        if ($process.HasExited) { throw "Service exited. Check logs at $homeDir" }
        if (Test-LocalPort $port) { return }
        Start-Sleep -Milliseconds 500
    }
    throw "Timeout on port $port"
}
if (!(Test-LocalPort 5173)) {
    if (!(Test-Path "$bin\mysqld.exe")) { throw 'MySQL Server 8.0 is required.' }
    Push-Location frontend
    try {
        if (!(Test-Path node_modules)) {
            npm.cmd ci
            if ($LASTEXITCODE) { throw 'npm ci failed' }
        }
        npm.cmd run build
        if ($LASTEXITCODE) { throw 'Vue build failed' }
    } finally { Pop-Location }
    Push-Location backend
    try {
        go build -o "$homeDir\law.exe" .
        if ($LASTEXITCODE) { throw 'Go build failed' }
        go build -o "$homeDir\wechat-reprint.exe" ./cmd/wechat-reprint
        if ($LASTEXITCODE) { throw 'Reprint worker build failed' }
    } finally { Pop-Location }
    if (!(Test-LocalPort 33792)) {
        Push-Location $homeDir
        try {
            if (!(Test-Path "$dbDir\mysql")) {
                & "$bin\mysqld.exe" --no-defaults --initialize-insecure "--datadir=$dbDir" --console
                if ($LASTEXITCODE) { throw 'Database initialization failed' }
            }
            $init = Join-Path $homeDir 'init.sql'
            @"
ALTER USER 'root'@'localhost' IDENTIFIED BY '$rootKey';
CREATE DATABASE IF NOT EXISTS law CHARACTER SET utf8mb4;
CREATE USER IF NOT EXISTS 'law'@'localhost' IDENTIFIED BY '$dbKey';
GRANT ALL PRIVILEGES ON law.* TO 'law'@'localhost';
"@ | Set-Content -Encoding ASCII -LiteralPath $init
            $argsDB = @('--no-defaults', "--datadir=`"$dbDir`"", "--init-file=`"$init`"", '--mysqlx=OFF','--port=33792','--bind-address=127.0.0.1')
            $mysql = Start-Process "$bin\mysqld.exe" -ArgumentList $argsDB -WorkingDirectory $homeDir -WindowStyle Hidden -PassThru
            Wait-LocalPort 33792 $mysql
        } finally { Pop-Location }
    }
    Confirm-Listener 33792 "$bin\mysqld.exe"
    $env:LISTEN='127.0.0.1:5173'
    $env:REPRINT_WORKER='1'
    $env:LAW_PUBLIC_ACCESS='1'
    $env:MYSQL_ADDR='127.0.0.1:33792'
    $env:MYSQL_PASSWORD=$dbKey
    $env:ADMIN_PASSWORD=$adminKey
    $uploadKey = Join-Path $homeDir 'wechat-upload.key'
    if (!(Test-Path -LiteralPath $uploadKey)) {
        ([guid]::NewGuid().ToString('N') + [guid]::NewGuid().ToString('N')) | Set-Content -Encoding ASCII -LiteralPath $uploadKey
    }
    $env:WECHAT_UPLOAD_TOKEN=(Get-Content -LiteralPath $uploadKey -Raw).Trim()
    $env:WEB_ROOT=Join-Path $PSScriptRoot 'frontend\dist'
    $env:FEED_FILE=Join-Path $PSScriptRoot 'feed\articles.txt'
    $app = Start-Process "$homeDir\law.exe" -WorkingDirectory $homeDir -WindowStyle Hidden -RedirectStandardError "$homeDir\app.log" -PassThru
    Wait-LocalPort 5173 $app
}
Confirm-Listener 5173 "$homeDir\law.exe"
$page = Invoke-WebRequest -UseBasicParsing -Uri $site -TimeoutSec 5
if ($page.Content -notmatch 'id="app"' -or $page.Content -notmatch 'start.cmd') { throw 'Port 5173 is occupied.' }
$auth = [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("admin:$adminKey"))
Invoke-RestMethod -Uri "${site}api/overview" -Method Post -Headers @{Authorization="Basic $auth"} -ContentType application/json -Body '{}' | Out-Null
Write-Host "Ready: $site"
if (!$NoBrowser) { Start-Process $site }
