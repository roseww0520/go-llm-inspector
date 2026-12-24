#requires -Version 7
# 仅建立本机资源和首次授权，不发起推理。不读取或输出百炼密钥。
. "$PSScriptRoot/phase7-login.ps1"
$origin=(Invoke-InspectorLocalApi '/admin/bailian').origin
if ($origin -notmatch '^https://(dashscope\.aliyuncs\.com|[a-z0-9-]+\.cn-beijing\.maas\.aliyuncs\.com)$'){throw 'Check the external gate and backend key'}
$p=(Invoke-InspectorLocalApi '/admin/providers?page_size=100').items | Where-Object base_url -eq $origin
$initial= !$p # 不覆盖已存在的服务授权
if (!$p){
    $p=Invoke-InspectorLocalApi '/admin/providers' POST @{name='百炼 · 北京';protocol='openai_compatible';base_url=$origin;secret_ref='BAILIAN_API_KEY';enabled=$true;timeout_ms=30000;priority=0;description='北京区域 · 受控调用'}
}
if (@($p).Count -ne 1 -or !$p.enabled){throw 'Check existing provider'}
$all=(Invoke-InspectorLocalApi "/admin/models?provider_id=$($p.id)&page_size=100").items
$grants=foreach($code in 'qwen-max','qwen3.7-plus','kimi-k3.1-pro'){
    $m=$all|Where-Object code -ceq $code
    if (!$m){
        $m=Invoke-InspectorLocalApi '/admin/models' POST @{provider_id=$p.id;name=$code;code=$code;display_name="百炼 · $code";enabled=$true;support_stream=$true;max_output_tokens=64;description='个人测试 · 输出上限 64 Token'}
    }
    if ($m.provider_id -ne $p.id -or !$m.enabled){throw 'Check model'}
    @{provider_id=$p.id;model_id=$m.id;code=$code;chat=$true;inspection=$true}
}
$quota=Invoke-InspectorLocalApi '/quota'
if ($initial -and !$quota.micros -and !$quota.tokens -and !$quota.grants -and !$quota.used.count){
    $null=Invoke-InspectorLocalApi "/admin/quotas/$($me.id)" PUT @{micros=$quota.limit.micros;tokens=$quota.limit.tokens;grants=$grants}
}
$quota=Invoke-InspectorLocalApi '/quota'
"Provider #$($p.id), authorized models $($quota.grants.Count), stage charged or held $($quota.global.micros) micro-CNY"
