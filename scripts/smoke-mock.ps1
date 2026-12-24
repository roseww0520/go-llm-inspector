#requires -Version 7.4
# 仅用于刚安装的本机模拟环境。通过标准输入传入一次性的测试账号密码。
[CmdletBinding()]
param([ValidateRange(1,65535)][int]$Port=8088)
$ErrorActionPreference='Stop'
$base="http://127.0.0.1:$Port/api/v1"
$headers=@{}
function Invoke-LocalCheck([string]$Path,$Payload=$null) {
    $opt=@{Uri=$base+$Path;Headers=$headers;NoProxy=$true;MaximumRedirection=0;TimeoutSec=20;SkipHttpErrorCheck=$true}
    if($null -ne $Payload) {
        $opt.Method='POST'
        $opt.ContentType='application/json'
        $opt.Body=ConvertTo-Json -InputObject $Payload -Depth 6 -Compress
    }
    $response=Invoke-WebRequest @opt
    if($response.StatusCode -notin 200,202){throw "Check $Path failed (HTTP $($response.StatusCode))"}
    return ($response.Content | ConvertFrom-Json).data
}
$session=Invoke-LocalCheck '/auth/login' @{username='admin';password=[Console]::ReadLine()}
$headers.Authorization="Bearer $($session.access_token)"
$providers=(Invoke-LocalCheck '/admin/providers').items
if ($providers.Count -ne 1 -or !$providers[0].is_mock -or (Invoke-LocalCheck '/admin/bailian').origin) {
    throw 'Requires a fresh local Mock-only deployment.'
}
$models=@(Invoke-LocalCheck '/models')
if (($models.code | Sort-Object) -join ',' -ne 'mock-deepseek,mock-gpt,mock-qwen') {throw 'Unexpected mock catalog'}
$reply=Invoke-LocalCheck '/chat' @{model_id=$models[0].id;messages=@(@{role='user';content='OK'})}
if (!$reply.content -or !$reply.usage.total_tokens) {throw 'Mock response missing'}
$data=@{model_ids=@($models.id);case_codes=@('chat_basic','stream_basic','stream_done');concurrency=1;name='Quick start check'}
$preview=Invoke-LocalCheck '/tasks/preview' $data
if ($preview.estimated_requests -ne 6) {throw 'Preview mismatch'}
$id=(Invoke-LocalCheck '/tasks' $data).task_id
for($i=0;$i -lt 30;$i++){
    Start-Sleep -Seconds 1
    $task=Invoke-LocalCheck "/tasks/$id"
    if($task.status -notin 'running','queued'){break}
}
$report=Invoke-LocalCheck "/tasks/$id/report"
if($report.passed_count -ne 9 -or $report.actual_request_count -ne 6 -or (Invoke-LocalCheck '/quota').global.count -ne 0) {
    throw 'Inspection or quota mismatch'
}
Write-Host 'PASS admin login, three mock models, JSON, SSE, report 9/9, zero paid requests.'
