#requires -Version 7
# 由独立脚本加载。仅连接本地控制台，禁止重定向。
$ErrorActionPreference='Stop'
$base='http://127.0.0.1:8088/api/v1'
$file="$PSScriptRoot/../.local/admin-phase7.xml"
if (!(Test-Path -LiteralPath $file)) { $file="$PSScriptRoot/../.local/admin.xml" }
$cred=Import-Clixml $file
function Invoke-InspectorLocalApi([string]$Path,[string]$Method='GET',$Data=$null) {
    $options=@{Uri=$base+$Path;Method=$Method;Headers=$headers;NoProxy=$true;SkipHttpErrorCheck=$true;MaximumRedirection=0;TimeoutSec=40}
    if ($null -ne $Data) {
        $options.ContentType='application/json; charset=utf-8'
        $options.Body=ConvertTo-Json -InputObject $Data -Depth 8 -Compress
    }
    $r=Invoke-WebRequest @options
    if ($r.StatusCode -notin 200,202) {throw "Local API $Path HTTP $($r.StatusCode)"}
    return ($r.Content|ConvertFrom-Json).data
}
$headers=@{}
$jwt=(Invoke-InspectorLocalApi '/auth/login' POST @{username=$cred.UserName;password=$cred.GetNetworkCredential().Password}).access_token
$headers.Authorization="Bearer $jwt"
$me=Invoke-InspectorLocalApi '/auth/me'
if ($me.role -ne 'admin'){throw 'Admin required'}
