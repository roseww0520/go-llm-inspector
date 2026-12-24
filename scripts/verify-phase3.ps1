# Run with pwsh -NoProfile -File scripts/verify-phase3.ps1 in a fresh process.
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$project = 'inspector-test-' + [guid]::NewGuid().ToString('N').Substring(0,10)
function New-TestValue {
    [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
}
$env:TEST_PASSWORD = New-TestValue
$env:TEST_ROOT = New-TestValue
$env:TEST_JWT = New-TestValue
$env:DB_HOST = '127.0.0.1'
$env:DB_PORT = '40306'
$env:DB_USER = 'tester'
$env:DB_NAME = 'inspector_test'
$env:DB_PASSWORD = $env:TEST_PASSWORD
$env:REDIS_ADDR = '127.0.0.1:40379'
$env:REDIS_DB = '0'
$env:REDIS_PASSWORD = ''
$env:REDIS_USERNAME = ''
$env:INSPECTOR_INTEGRATION = '1'
$env:TEST_USER_LIMIT = '6'
$env:TEST_MOCK_DELAY = '100ms'
$env:TEST_LOCAL_MOCK = '0'
function Invoke-TestCompose {
    docker compose -p $project --env-file .env.example -f compose.test.yaml @args
    if ($LASTEXITCODE) { throw 'Test Compose failed' }
}
function Invoke-TestAPI($method,$path,$token,$payload,$expected=200) {
    $options = @{Method=$method;Uri="http://127.0.0.1:48080/api/v1$path";TimeoutSec=10;NoProxy=$true;SkipHttpErrorCheck=$true}
    if ($token) { $options.Headers = @{Authorization="Bearer $token"} }
    if ($payload) { $options.Body = ($payload | ConvertTo-Json -Compress); $options.ContentType='application/json' }
    $r = Invoke-WebRequest @options
    if ($r.StatusCode -ne $expected) { throw "Unexpected HTTP status on $path ($($r.StatusCode))" }
    if ($expected -eq 429 -and !$r.Headers['Retry-After']) { throw 'Retry-After missing' }
    ($r.Content | ConvertFrom-Json).data
}
try {
    Invoke-TestCompose config --quiet
    if ($env:GOPROXY) { Invoke-TestCompose build --build-arg "GOPROXY=$env:GOPROXY" api mock }
    else { Invoke-TestCompose build api mock }
    Invoke-TestCompose up -d --no-build --wait --wait-timeout 120 mysql redis mock
    Invoke-TestCompose run --rm -T --no-deps --entrypoint /migrate api up
    Invoke-TestCompose run --rm -T --no-deps --entrypoint /migrate api up
    New-Item -ItemType Directory -Force .smoke | Out-Null
    go test -count=1 "-coverpkg=./internal/..." "-coverprofile=.smoke/p3.out" ./internal/...
    if ($LASTEXITCODE) { throw 'Go integration tests failed' }

    # Only the new project's tmpfs database can be rolled back here.
    Invoke-TestCompose run --rm -T --no-deps -e INSPECTOR_INTEGRATION=1 --entrypoint /migrate api down
    Invoke-TestCompose run --rm -T --no-deps --entrypoint /migrate api up
    Invoke-TestCompose up -d --no-build --wait --wait-timeout 60 api
    $password = New-TestValue
    $password | docker compose -p $project --env-file .env.example -f compose.test.yaml exec -T api /admin create
    if ($LASTEXITCODE) { throw 'Initialization failed' }
    $admin = (Invoke-TestAPI POST /auth/login '' @{username='admin';password=$password}).access_token
    $null = Invoke-TestAPI GET /auth/me $admin
    $null = Invoke-TestAPI POST /admin/users $admin @{username='reader';role='user';password=$password}
    $provider = Invoke-TestAPI POST /admin/providers $admin @{name='local';protocol='openai_compatible';base_url='http://mock:9090';timeout_ms=30000;enabled=$true}
    $path = "/admin/providers/$($provider.id)"
    $sync = Invoke-TestAPI POST "$path/sync-models" $admin
    if ($sync.added -ne 3) { throw 'Sync failed' }
    $list = Invoke-TestAPI GET /admin/models $admin
    if ($list.total -ne 3) { throw 'List failed' }
    $reader = (Invoke-TestAPI POST /auth/login '' @{username='reader';password=$password}).access_token
    if (@(Invoke-TestAPI GET /models $reader).Count -ne 3) { throw 'Expected 3' }
    $null = Invoke-TestAPI GET /admin/users $reader $null 403
    $null = Invoke-TestAPI PATCH "/admin/models/$($list.items[0].id)/status" $admin @{enabled=$false}
    if (@(Invoke-TestAPI GET /models $reader).Count -ne 2) { throw 'Expected 2' }
    $null = Invoke-TestAPI PATCH "$path/status" $admin @{enabled=$false}
    if (@(Invoke-TestAPI GET /models $reader).Count -ne 0) { throw 'Expected 0' }
    $null = Invoke-TestAPI POST /auth/logout $reader
    $null = Invoke-TestAPI GET /auth/me $reader $null 401
    1..5 | ForEach-Object { $null = Invoke-TestAPI GET /auth/me $admin }
    $null = Invoke-TestAPI GET /auth/me $admin $null 429
    $null = Invoke-TestAPI POST /chat $admin $null 429
    $null = Invoke-TestAPI POST /tasks $admin $null 429
    $count = Invoke-TestCompose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u"$MYSQL_USER" "$MYSQL_DATABASE" -N -e "SELECT COUNT(*) FROM audit_logs"'
    if ([int]$count -lt 9) { throw 'Audit missing' }
    $logs = (Invoke-TestCompose logs --no-color api | Out-String)
    foreach ($marker in @($password,$admin,$reader,'password_hash','Authorization','Bearer ',$env:TEST_JWT)) {
        if ($logs.Contains($marker)) { throw 'Log redaction failed' }
    }
    Invoke-TestCompose stop redis
    $ready = Invoke-WebRequest -NoProxy -TimeoutSec 6 -SkipHttpErrorCheck 'http://127.0.0.1:48080/ready'
    if ($ready.StatusCode -ne 503) { throw 'Readiness failed' }
    $null = Invoke-TestAPI GET /auth/me $admin $null 503
    $null = Invoke-WebRequest -NoProxy -TimeoutSec 5 'http://127.0.0.1:48080/health'
    Write-Host "PASS. Model counts 3/2/0. HTTP 401/403/429/503. Audit count $count. Logs checked."
} finally {
    Invoke-TestCompose down
}
