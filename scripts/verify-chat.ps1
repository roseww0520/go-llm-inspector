# Run in a fresh PowerShell 7 process. Never put credentials in curl arguments.
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$base = 'http://127.0.0.1:8080/api/v1'
$cred = Import-Clixml .local/admin.xml
$opts = @{NoProxy=$true; TimeoutSec=10; MaximumRedirection=0; ContentType='application/json'}
$login = @{username='admin';password=$cred.GetNetworkCredential().Password} | ConvertTo-Json -Compress
$token = (Invoke-RestMethod @opts -Uri "$base/auth/login" -Method Post -Body $login).data.access_token
if (!$token) { throw 'Login failed' }
$opts.Headers = @{Authorization="Bearer $token"}
$providers = (Invoke-RestMethod @opts -Uri "$base/admin/providers?q=Local%20Mock&page_size=100").data.items
$mock = @($providers | Where-Object {$_.is_mock -and $_.enabled -and $_.base_url -ceq 'http://mock:9090' -and $_.name -ceq 'Local Mock'})
if ($mock.Count -ne 1) {throw 'Expected a single authorized Local Mock'}
$models = (Invoke-RestMethod @opts -Uri "$base/admin/models?provider_id=$($mock[0].id)&page_size=100").data.items
foreach ($name in 'mock-gpt','mock-deepseek','mock-qwen') {
    $model = @($models | Where-Object {$_.code -ceq $name -and $_.provider_id -eq $mock[0].id -and $_.enabled -and $_.support_stream})
    if ($model.Count -ne 1) {throw 'Expected a single enabled local model'}
    $body = @{model_id=$model[0].id;stream=$true;messages=@(@{role='user';content='inspector-curl-local'})} | ConvertTo-Json -Depth 5 -Compress
    $watch = [Diagnostics.Stopwatch]::StartNew()
    $times = @()
    $rid = $null
    $metrics = $null
    $done = $false
    $eventName = ''
    "header = `"Authorization: Bearer $token`"" | curl.exe -q -sS -f -N -i --noproxy '*' --max-time 12 --config - -H 'Content-Type: application/json' --data-raw $body "$base/chat" | ForEach-Object {
        if ($_ -match '^X-Request-Id: ([0-9a-f]{32})') {$rid = $Matches[1]}
        if ($_ -match '^event: (.+)$') {$eventName = $Matches[1]}
        if ($_ -match '^data: (.+)$') {
            $value = $Matches[1]
            if ($value -eq '[DONE]') {$done = $true}
            elseif ($eventName -eq 'message') {$times += $watch.ElapsedMilliseconds}
            elseif ($eventName -eq 'metrics') {$metrics = $value | ConvertFrom-Json}
            elseif ($eventName -eq 'error') {throw 'Stream error'}
        }
    }
    if ($LASTEXITCODE -or !$done -or !$rid -or !$metrics -or $times.Count -ne 4 -or $times[-1] -le $times[0]) {throw 'No progressive SSE delivery'}
    $page = (Invoke-RestMethod @opts -Uri "$base/call-logs?request_id=$rid").data
    $row = $page.items[0]
    if ($page.total -ne 1 -or $row.model_code -cne $name -or $row.status -ne 'success' -or $row.ttft_ms -ne $metrics.ttft_ms -or $row.duration_ms -ne $metrics.duration_ms -or $row.total_tokens -ne 7) {throw 'Stored metrics mismatch'}
    Write-Host "$name request_id=$rid frames_ms=$($times -join ',') ttft_ms=$($row.ttft_ms) duration_ms=$($row.duration_ms) tokens=$($row.total_tokens)"
}
