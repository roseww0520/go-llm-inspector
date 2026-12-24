#requires -Version 7
param([switch]$RealSSE,[int]$ReportId=0)
$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/../web"
try{
    $file='../.local/admin-phase7.xml'
    if (!(Test-Path -LiteralPath $file)) { $file='../.local/admin.xml' }
    $credential=Import-Clixml $file
    $env:INSPECTOR_USER=$credential.UserName
    $env:INSPECTOR_PASSWORD=$credential.GetNetworkCredential().Password
    $env:PHASE7_UI='1'
    $env:PHASE7_REPORT=$ReportId
    $env:PHASE7_REAL_SSE=if ($RealSSE) {'1'} else {'0'}
    pnpm exec playwright test e2e/phase7.spec.ts
    if ($LASTEXITCODE) { throw 'Phase 7 UI verification failed' }
} finally {
    Remove-Item Env:INSPECTOR_USER,Env:INSPECTOR_PASSWORD,Env:PHASE7_UI,Env:PHASE7_REAL_SSE,Env:PHASE7_REPORT -ErrorAction SilentlyContinue
    Pop-Location
}
