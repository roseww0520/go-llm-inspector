# PowerShell 7, 仅从本机 API 导出当前管理员已完成的三模型 Mock 样例。
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$base = 'http://127.0.0.1:8080/api/v1'
$opts = @{MaximumRedirection=0;NoProxy=$true;TimeoutSec=10}
try {
    $login = @{username='admin';password=(Import-Clixml .local/admin.xml).GetNetworkCredential().Password} | ConvertTo-Json -Compress
    $token = (Invoke-RestMethod @opts -Uri "$base/auth/login" -Method Post -ContentType 'application/json' -Body $login).data.access_token
    if (!$token) { throw 'Login failed' }
    $opts.Headers = @{Authorization="Bearer $token"}
    $tasks = (Invoke-RestMethod @opts -Uri "$base/tasks?keyword=Local%20Mock&status=completed&page_size=50").data.items
    $id = ($tasks | Where-Object total_count -eq 30 | Select-Object -First 1).id
    if ("$id" -notmatch '^[1-9][0-9]*$') { throw 'Run the Inspection collection first' }
    $report = (Invoke-RestMethod @opts -Uri "$base/tasks/$id/report").data
    if ($report.total_models -ne 3 -or $report.provisional -or @($report.models | Where-Object {$_.provider_name -ne 'Local Mock'}).Count) {throw 'Unexpected task'}
    New-Item -ItemType Directory -Force reports | Out-Null
    foreach ($format in 'json','csv') {
        $target = "reports/inspection-$id.$format"
        if (Test-Path -LiteralPath $target) {throw 'Existing report, refusing to overwrite'}
        Invoke-WebRequest @opts -Uri "$base/tasks/$id/export?format=$format" -OutFile $target
    }
    $raw = Get-Content -Raw -Encoding utf8 "reports/inspection-$id.json" | ConvertFrom-Json
    $rows = @(Import-Csv -Encoding utf8 "reports/inspection-$id.csv")
    if ($raw.task_id -ne $id -or $rows.Count -ne 30 -or $raw.results.Count -ne 30 -or $raw.executions.Count -ne 9) {throw 'Unexpected exported data'}
    $raw | Select-Object task_id,status,total_models,passed_count,actual_request_count,compatibility_score,total_tokens,duration_ms,avg_ttft_ms,p50_ms,p95_ms
    "CSV rows=$($rows.Count)"
} finally { Remove-Variable login,token,opts -ErrorAction SilentlyContinue }
