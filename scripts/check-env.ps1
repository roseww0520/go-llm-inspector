#requires -Version 7.4
[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'

function Invoke-InspectorCompose {
    docker compose --env-file .env -f compose.yaml @args
    if ($LASTEXITCODE) { throw 'Docker Compose 失败，请检查上面的错误。' }
}

function Test-InspectorEngine {
    if (!(Get-Command docker -ErrorAction SilentlyContinue)) { throw '请先安装 Docker 和 Compose。' }
    $engine = docker info --format '{{.OSType}}'
    if ($LASTEXITCODE -or $engine -ne 'linux') { throw '请启动 Docker 的 Linux 容器引擎。' }
    docker compose version
    if ($LASTEXITCODE) { throw '需要带 include 支持的 Docker Compose。' }
}

function Test-InspectorConfiguration {
    if (!(Test-Path -LiteralPath .env -PathType Leaf)) { throw '缺少 .env，请先运行 scripts/setup.ps1。' }
    Invoke-InspectorCompose config --quiet
    $ports = @{}
    $listeners = [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners()
    foreach ($row in @('web WEB_PORT 8088 80','api HTTP_PORT 8080 8080','mysql MYSQL_HOST_PORT 3307 3306','redis REDIS_HOST_PORT 6380 6379','mock MOCK_PORT 9090 9090')) {
        $service,$name,$default,$inner = $row.Split(' ')
        $port = [Environment]::GetEnvironmentVariable($name)
        if (!$port) {
            $line = Get-Content -LiteralPath .env | Where-Object { $_ -match "^\s*$name\s*=" } | Select-Object -Last 1
            if ($line) { $port = (($line -split '=',2)[1] -split '#')[0].Trim().Trim('"').Trim("'") }
        }
        if (!$port) { $port = $default }
        if ($port -notmatch '^[1-9][0-9]{0,4}$' -or [int]$port -gt 65535) { throw "$name 需要填写 1 到 65535 之间的端口。" }
        if ($ports.ContainsKey($port)) { throw "$name 与 $($ports[$port]) 端口重复。" }
        $ports[$port] = $name
        if ($listeners.Port -contains [int]$port) {
            $own = docker compose --env-file .env -f compose.yaml port $service $inner 2>$null
            if ($own -ne "127.0.0.1:$port") { throw "端口 $port 已被占用，请在 .env 修改 $name 后重试。" }
        }
        else {
            $probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,[int]$port)
            try { $probe.Start() }
            catch { throw "端口 $port 被系统保留或不可绑定，请在 .env 修改 $name。" }
            finally { $probe.Stop() }
        }
        if ($service -eq 'web') { $script:InspectorWebPort = $port }
    }
    Write-Host 'Compose 配置与端口检查通过。'
}

if ($MyInvocation.InvocationName -ne '.') {
    Push-Location "$PSScriptRoot/.."
    try {
        Test-InspectorEngine
        Test-InspectorConfiguration
    } finally { Pop-Location }
}
