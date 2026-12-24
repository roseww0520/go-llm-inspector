#requires -Version 7
param([Parameter(Mandatory)][ValidateSet('qwen-max','qwen3.7-plus','kimi-k3.1-pro','compare')][string]$Model,[switch]$Inspection)
$ErrorActionPreference='Stop'
. "$PSScriptRoot/phase7-login.ps1"
$before=Invoke-InspectorLocalApi '/quota'
$available=Invoke-InspectorLocalApi '/models'
$targets=@($Model)
if($Model -eq 'compare'){
    if(!$Inspection){throw 'Comparison requires -Inspection'}
    $targets=@('qwen-max','qwen3.7-plus','kimi-k3.1-pro')
}
$m=@(foreach($code in $targets){
    $match=@($available|Where-Object {$_.external -and $_.code -ceq $code})
    if ($match.Count -ne 1){throw 'Model unavailable or ambiguous'}
    $match[0]
})
if ($m.Count -ne $targets.Count -or $before.global.held -ne 0){throw 'Missing grant, ambiguous model or unresolved reservation'}
$id=$m.id
try{
    if($Inspection){
        if($m | Where-Object {!$_.can_inspect}){throw 'Inspection grant missing'}
        $inputData=@{name="百炼 · $Model 协议联调";model_ids=@($id);case_codes=@('model_available','chat_basic','usage_basic','stream_basic','stream_done','stream_delta','usage_stream','stream_finish_reason','ttft');allow_external=$true;concurrency=1}
        $plan=Invoke-InspectorLocalApi '/tasks/preview' POST $inputData
        if ($plan.estimated_requests -ne (2*$targets.Count)){throw 'Unexpected request count'}
        $headers['Idempotency-Key']="phase7-live-$Model-v1"
        $task=Invoke-InspectorLocalApi '/tasks' POST $inputData
        for ($n=0;$n -lt (70*$targets.Count);$n++){
            Start-Sleep -Seconds 1
            $row=Invoke-InspectorLocalApi "/tasks/$($task.task_id)"
            if($row.status -notin 'queued','running','cancelling'){break}
        }
        "task #$($task.task_id) status=$($row.status) passed=$($row.passed_count)/$($row.total_count) errors=$($row.error_count)"
        if ($row.passed_count -ne (9*$targets.Count)){throw 'Check report'}
    }else{
        if(!$m[0].can_chat){throw 'Chat grant missing'}
        $body=@{model_id=$m[0].id;messages=@(@{role='user';content='Reply OK.'});stream=$false;allow_external=$true;max_tokens=16}
        $reply=Invoke-InspectorLocalApi '/chat' POST $body
        if(!$reply.content -or !$reply.usage.total_tokens){throw 'Missing text or usage'}
        "$Model JSON tokens=$($reply.usage.total_tokens) duration_ms=$($reply.metrics.duration_ms)"
    }
} finally {
    $after=Invoke-InspectorLocalApi '/quota'
    "stage micro-CNY=$($after.global.micros) held=$($after.global.held) total_tokens=$($after.global.tokens)"
}
