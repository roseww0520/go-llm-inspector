#requires -Version 7.4
[CmdletBinding()]
param([switch]$PasswordStdin)
$ErrorActionPreference = 'Stop'
# Docker 子进程可能读取管道输入，先取得安装密码。
if ($PasswordStdin) { $password = [Console]::ReadLine() }
. "$PSScriptRoot/check-env.ps1"
Push-Location "$PSScriptRoot/.."
try {
    Test-InspectorEngine
    if (!(Test-Path -LiteralPath .env)) {
        $config = Get-Content -LiteralPath .env.example -Raw
        foreach ($name in 'DB_PASSWORD','MYSQL_ROOT_PASSWORD','JWT_SECRET','REDIS_PASSWORD') {
            $value = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
            $pattern = "(?m)^$name=(?=\r?$)"
            if ([regex]::Matches($config,$pattern).Count -ne 1) { throw ".env.example 缺少唯一的 $name 空配置。" }
            $config = $config -replace $pattern, "$name=$value"
        }
        $file = [IO.File]::Open((Join-Path $PWD '.env'),[IO.FileMode]::CreateNew,[IO.FileAccess]::Write)
        try {
            if (!$IsWindows) { [IO.File]::SetUnixFileMode($file.Name,[IO.UnixFileMode]384) }
            $file.Write([Text.Encoding]::UTF8.GetBytes($config))
        } finally { $file.Dispose() }
        Remove-Variable config,value
        Write-Host '已创建 .env，四项密钥分别随机生成。'
    } else { Write-Host '保留现有 .env。' }
    Test-InspectorConfiguration
    Invoke-InspectorCompose build api web mock
    Invoke-InspectorCompose up -d --wait --wait-timeout 180 mysql redis mock
    Invoke-InspectorCompose run --rm --no-deps -T --entrypoint /migrate api up
    if ($PasswordStdin) {
        try {
            $password | docker compose --env-file .env -f compose.yaml run --rm --no-deps -T --entrypoint /admin api setup
            if ($LASTEXITCODE) { throw '初始化失败，请检查管理员密码和 Mock 状态。' }
        } finally { Remove-Variable password }
    } else {
        Invoke-InspectorCompose run --rm --no-deps --entrypoint /admin api setup
    }
    Invoke-InspectorCompose up -d --wait --wait-timeout 180 api web
    $url = "http://127.0.0.1:$InspectorWebPort"
    $null = Invoke-WebRequest -NoProxy -Uri "$url/ready" -TimeoutSec 10 -MaximumRedirection 0
    Write-Host "部署完成，访问 $url 。新装账号为 admin，密码由你设置。"
} finally { Pop-Location }
