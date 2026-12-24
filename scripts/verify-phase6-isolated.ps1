# 在独立 pwsh 进程内执行。临时项目和开发项目使用不同端口、网络与数据库。
param([switch]$GoCoverageOnly)
$ErrorActionPreference='Stop'
Set-Location "$PSScriptRoot/.."
$project='inspector-web-test-'+[guid]::NewGuid().ToString('N').Substring(0,10)
function New-InspectorValue { [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)) }
function Invoke-InspectorCompose {
    docker compose -p $project --env-file .env.example -f compose.test.yaml -f compose.web-test.yaml @args
    if ($LASTEXITCODE) { throw 'Isolated Compose failed' }
}
$env:TEST_PASSWORD=New-InspectorValue
$env:TEST_ROOT=New-InspectorValue
$env:TEST_JWT=New-InspectorValue
$env:TEST_USER_LIMIT=25
$env:TEST_MOCK_DELAY='2s'
if ($GoCoverageOnly) { $env:TEST_MOCK_DELAY='100ms' }
try {
    Invoke-InspectorCompose up -d --wait --no-build mysql redis mock
    Invoke-InspectorCompose run --rm -T --no-deps --entrypoint /migrate api up
    if ($GoCoverageOnly) {
        # TestManagement 要求空库，不能复用浏览器流程已初始化的管理员。
        $env:DB_HOST='127.0.0.1'
        $env:DB_PORT='40306'
        $env:DB_NAME='inspector_test'
        $env:DB_USER='tester'
        $env:DB_PASSWORD=$env:TEST_PASSWORD
        $env:REDIS_ADDR='127.0.0.1:40379'
        $env:REDIS_DB='0'
        $env:REDIS_PASSWORD=''
        $env:REDIS_USERNAME=''
        $env:INSPECTOR_INTEGRATION='1'
        $env:TEST_LOCAL_MOCK='1'
        New-Item -ItemType Directory -Force .smoke | Out-Null
        go test -count=1 "-coverpkg=./internal/..." "-coverprofile=.smoke/phase6-integration.out" ./internal/...
        if ($LASTEXITCODE) { throw 'Go integration failed' }
        go tool cover "-func=.smoke/phase6-integration.out" | Select-Object -Last 1
        if ($LASTEXITCODE) { throw 'Go coverage failed' }
        return
    }
    $env:ISOLATED_SECRET=New-InspectorValue
    $env:ISOLATED_SECRET | docker compose -p $project --env-file .env.example -f compose.test.yaml -f compose.web-test.yaml run --rm -T --no-deps --entrypoint /admin api create
    if ($LASTEXITCODE) { throw 'Isolated bootstrap failed' }
    Invoke-InspectorCompose up -d --wait --no-build api web
    Push-Location web
    try {
        pnpm exec playwright test isolated
        if ($LASTEXITCODE) { throw 'Isolated checks failed' }
    } finally { Pop-Location }
    Invoke-InspectorCompose stop redis
    $r=Invoke-WebRequest -NoProxy -SkipHttpErrorCheck http://127.0.0.1:48088/ready
    if ($r.StatusCode -ne 503) { throw 'Expected 503' }
    Write-Host 'PASS Redis unavailable 503'
} finally {
    Invoke-InspectorCompose down
}
