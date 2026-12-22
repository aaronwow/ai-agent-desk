# 在本机启动 AgentDesk：数据库、升级表结构、测试账号、页面和服务。按 Ctrl+C 停止服务。
#Requires -Version 7
param([switch]$Rebuild)
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$root = Split-Path $PSScriptRoot -Parent
function Invoke-Checked([scriptblock]$Command, [string]$Failure) { & $Command; if ($LASTEXITCODE) { throw $Failure } }

& "$PSScriptRoot\db.ps1" start
$index = "$root\web\dist\index.html"
$sources = @(Get-ChildItem "$root\web\src" -Recurse -File) + @(Get-Item "$root\web\index.html", "$root\web\package.json", "$root\web\vite.config.ts")
if ($Rebuild -or -not (Test-Path $index) -or ($sources | Where-Object LastWriteTime -gt (Get-Item $index).LastWriteTime)) {
    Push-Location "$root\web"
    try {
        Invoke-Checked { pnpm install --frozen-lockfile } '前端依赖安装失败'
        Invoke-Checked { pnpm build } '页面编译失败'
    } finally { Pop-Location }
}
Push-Location "$root\server"
try {
    $exe = "$root\.local\agentdesk.exe"
    Invoke-Checked { go build -p 4 -o $exe . } '服务编译失败。如果 AgentDesk 已经在运行，请先停掉它。'
    Invoke-Checked { & $exe migrate up } '升级表结构失败'
    Invoke-Checked { & $exe seed-dev } '准备测试账号失败'
    '打开 http://127.0.0.1:8790'
    & $exe
} finally { Pop-Location }
