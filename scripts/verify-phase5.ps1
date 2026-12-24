# Run with pwsh -NoProfile -File scripts/verify-phase5.ps1 in a fresh process.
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
$env:TEST_USER_LIMIT = '300'
$env:TEST_MOCK_DELAY = '100ms'
$env:TEST_LOCAL_MOCK = '0'
function Invoke-TestCompose {
    docker compose -p $project --env-file .env.example -f compose.test.yaml @args
    if ($LASTEXITCODE) { throw 'Test Compose failed' }
}
function Invoke-TestAPI($method,$path,$token,$payload,$expected=200) {
    $options = @{Method=$method;Uri="http://127.0.0.1:48080/api/v1$path";TimeoutSec=10;NoProxy=$true;SkipHttpErrorCheck=$true}
    if ($token) { $options.Headers = @{Authorization="Bearer $token"} }
    if ($payload) { $options.Body = ($payload | ConvertTo-Json -Depth 8 -Compress); $options.ContentType='application/json' }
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
    go test -count=1 "-coverpkg=./internal/..." "-coverprofile=.smoke/p5.out" ./internal/...
    if ($LASTEXITCODE) { throw 'Go integration tests failed' }

    # Only the new project's tmpfs database can be rolled back here.
    Invoke-TestCompose run --rm -T --no-deps -e INSPECTOR_INTEGRATION=1 --entrypoint /migrate api down
    Invoke-TestCompose run --rm -T --no-deps --entrypoint /migrate api up
    Invoke-TestCompose up -d --no-build --wait --wait-timeout 60 api
    $password = New-TestValue
    $password | docker compose -p $project --env-file .env.example -f compose.test.yaml exec -T api /admin create
    if ($LASTEXITCODE) { throw 'Initialization failed' }
    $admin = (Invoke-TestAPI POST /auth/login '' @{username='admin';password=$password}).access_token
    $p=Invoke-TestAPI POST /admin/providers $admin @{name='Local Mock';protocol='openai_compatible';base_url='http://mock:9090';enabled=$true;timeout_ms=30000}
    $sync=Invoke-TestAPI POST "/admin/providers/$($p.id)/sync-models" $admin
    if ($sync.added -ne 3) {throw 'Isolated mock sync'}
    $env:ISOLATED_API_ID=Invoke-TestCompose ps -q api
    $env:TEST_ADMIN_PASSWORD=$password
    pwsh -NoProfile -File scripts/run-inspection-postman.ps1 -IsolatedCancel
    if ($LASTEXITCODE) {throw 'Isolated cancellation collection'}
    Remove-Item Env:TEST_ADMIN_PASSWORD
    $models=@(Invoke-TestAPI GET /models $admin)
    $in=@{name='restart-check';model_ids=@($models.id);case_codes=@('models_list','chat_basic','stream_basic','stream_done','chat_multi_turn','chat_parameters');concurrency=1}
    function Wait-Inspection($id,$state) {
        foreach ($i in 1..90) {
            $r=Invoke-TestAPI GET "/tasks/$id/progress" $admin
            if ($r.status -eq $state -and ($state -ne 'running' -or $r.completed_count -ge 3)) {return $r}
            Start-Sleep -Milliseconds 70
        }
        throw "Expected $state"
    }
    $multi=1..3 | ForEach-Object { (Invoke-TestAPI POST /tasks $admin $in 202).task_id }
    $observed=@()
    foreach($id in $multi) {
        $null=Wait-Inspection $id completed
        $r=Invoke-TestAPI GET "/tasks/$id/report" $admin
        if ($r.actual_request_count -ne 15 -or $r.passed_count -ne 18 -or @($r.executions.execution_id | Sort-Object -Unique).Count -ne 15) {throw 'Execution consistency'}
        $observed+=$r.executions
    }
    # Half-open execution intervals avoid double counting a shared endpoint.
    $peak=($observed | ForEach-Object {
        $at=[datetimeoffset]$_.started_at
        @($observed | Where-Object {[datetimeoffset]$_.started_at -le $at -and [datetimeoffset]$_.finished_at -gt $at}).Count
    } | Measure-Object -Maximum).Maximum
    if ($peak -ne 3 -or @($observed.execution_id | Sort-Object -Unique).Count -ne 45) {throw "Unexpected overlap or duplicate execution, peak=$peak"}
    Write-Host "PASS. Three concurrent tasks, 45 executions and 54 checks. Peak=$peak"
    $id=(Invoke-TestAPI POST /tasks $admin $in 202).task_id
    $null=Wait-Inspection $id running
    $null=Invoke-TestAPI POST "/tasks/$id/cancel" $admin
    $cancelled=Wait-Inspection $id cancelled
    if ($cancelled.passed_count -lt 3 -or !$cancelled.cancelled_count -or $cancelled.completed_count -ne 18){throw 'Cancellation consistency'}
    $final=Invoke-TestAPI GET "/tasks/$id/report" $admin
    if ($final.actual_request_count -ge 15 -or @($final.executions | Where-Object {$_.status -eq 'cancelled' -and !$_.attempted}).Count -lt 1) {throw 'Expected undispatched executions'}
    Write-Host "PASS. Cancelled. Passed=$($cancelled.passed_count), cancelled=$($cancelled.cancelled_count)"
    $id=(Invoke-TestAPI POST /tasks $admin $in 202).task_id
    $null=Wait-Inspection $id running
    # Only the disposable project API is interrupted. MySQL stays up.
    Invoke-TestCompose kill -s SIGKILL api
    Invoke-TestCompose up -d --no-build --wait --wait-timeout 60 api
    $recovered=Wait-Inspection $id interrupted
    $r=Invoke-TestAPI GET "/tasks/$id/report" $admin
    if ($r.error_code -ne 'SERVER_RESTART' -or $r.passed_count -lt 3 -or $r.completed_count -ne 18 -or $r.actual_request_count -ge 15){throw 'Recovery consistency'}
    Write-Host "PASS. Restart preserved $($r.passed_count) checks, interrupted task was not resumed."
    $in.timeout_ms=5
    $id=(Invoke-TestAPI POST /tasks $admin $in 202).task_id
    $null=Wait-Inspection $id completed
    $r=Invoke-TestAPI GET "/tasks/$id/report" $admin
    if (!$r.error_count -or $r.failed_count -ne 0) {throw 'Timeout misclassified'}
    Write-Host "PASS. Isolated short deadlines caused $($r.error_count) errors, no protocol failures."
    $logs=Invoke-TestCompose logs --no-color api | Out-String
    foreach($marker in @($password,$admin,'Reply OK.','Authorization','Bearer ','Say OK.','Repeat.',$env:TEST_JWT)) {
        if($logs.Contains($marker)){throw 'Sensitive log marker'}
    }
} finally {
    Invoke-TestCompose down
}
