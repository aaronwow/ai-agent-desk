# 管理 AgentDesk 自己的 PostgreSQL 测试实例。只监听 127.0.0.1，数据在 .local/pg，不碰本机其他数据库。
#Requires -Version 7
param([ValidateSet('start', 'stop', 'status')][string]$Action = 'start')
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$local = Join-Path $root '.local'
$data = Join-Path $local 'pg'
$envFile = Join-Path $root '.env'
$port = 55440
$bin = $env:AGENTDESK_PG_BIN
if (-not $bin) { $bin = 'C:\Program Files\PostgreSQL\16\bin' }
if (-not (Test-Path "$bin\initdb.exe")) { throw "找不到 PostgreSQL 16：$bin。可用环境变量 AGENTDESK_PG_BIN 指定 bin 目录。" }

function Test-Running { & "$bin\pg_ctl.exe" status -D $data *> $null; return $LASTEXITCODE -eq 0 }
function New-Secret { -join ((1..40) | ForEach-Object { '{0:x}' -f [Security.Cryptography.RandomNumberGenerator]::GetInt32(16) }) }

if ($Action -eq 'status') { if (Test-Running) { "数据库运行中，127.0.0.1:$port" } else { '数据库未运行' }; return }
if ($Action -eq 'stop') { if (Test-Running) { & "$bin\pg_ctl.exe" stop -D $data -m fast -s; '数据库已停止' } else { '数据库未运行' }; return }

New-Item -ItemType Directory -Force $local | Out-Null
$fresh = -not (Test-Path "$data\PG_VERSION")
if ($fresh) {
    $admin = New-Secret; $app = New-Secret
    $pw = Join-Path $local 'pw.tmp'
    [IO.File]::WriteAllText($pw, $admin)
    try {
        & "$bin\initdb.exe" -D $data -U postgres -A scram-sha-256 --pwfile=$pw -E UTF8 --locale=C | Out-Null
        if ($LASTEXITCODE) { throw 'initdb 失败' }
    } finally { Remove-Item $pw -Force }
    Add-Content "$data\postgresql.conf" "`nlisten_addresses = '127.0.0.1'`nport = $port`nmax_connections = 100`nshared_buffers = 64MB`nlog_timezone = 'UTC'`ntimezone = 'UTC'"
    [IO.File]::WriteAllText($envFile, "DB_HOST=127.0.0.1`nDB_PORT=$port`nDB_NAME=agentdesk`nDB_USER=agentdesk`nDB_PASSWORD=$app`nDB_SCHEMA=agentdesk`nTEST_DB_NAME=agentdesk_test`nDB_ADMIN_PASSWORD=$admin`n")
}
if (-not (Test-Running)) {
    & "$bin\pg_ctl.exe" start -D $data -l (Join-Path $local 'pg.log') -w -s
    if ($LASTEXITCODE) { throw '数据库启动失败，见 .local/pg.log' }
}
if ($fresh) {
    $cfg = @{}; Get-Content $envFile | ForEach-Object { $k, $v = $_ -split '=', 2; $cfg[$k] = $v }
    $env:PGPASSWORD = $cfg.DB_ADMIN_PASSWORD
    try {
        # 应用账号不是超级用户，行级安全策略对它生效。
        $sql = "create role agentdesk login password '$($cfg.DB_PASSWORD)' nosuperuser nobypassrls;"
        $sql | & "$bin\psql.exe" -h 127.0.0.1 -p $port -U postgres -d postgres -v ON_ERROR_STOP=1 -q
        foreach ($name in 'agentdesk', 'agentdesk_test') {
            & "$bin\createdb.exe" -h 127.0.0.1 -p $port -U postgres -O agentdesk $name
            if ($LASTEXITCODE) { throw "建库失败 $name" }
        }
    } finally { Remove-Item Env:PGPASSWORD }
}
"数据库已就绪，127.0.0.1:$port"
