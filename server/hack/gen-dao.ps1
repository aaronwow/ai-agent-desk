# 按已迁移的开发库重新生成 DAO、DO、Entity。
$ErrorActionPreference = 'Stop'
$server = Split-Path $PSScriptRoot -Parent
$cfg = @{}; Get-Content (Join-Path $server '..\.env') | ForEach-Object { $k, $v = $_ -split '=', 2; $cfg[$k] = $v }
$link = "pgsql:$($cfg.DB_USER):$($cfg.DB_PASSWORD)@tcp($($cfg.DB_HOST):$($cfg.DB_PORT))/$($cfg.DB_NAME)?search_path=$($cfg.DB_SCHEMA)"
$file = Join-Path $PSScriptRoot 'config.yaml'
$clean = [IO.File]::ReadAllText($file)
Push-Location $server
try {
    [IO.File]::WriteAllText($file, $clean.Replace('      - tables:', "      - link: `"$link`"`n        tables:"))
    gf gen dao
} finally { [IO.File]::WriteAllText($file, $clean); Pop-Location }
