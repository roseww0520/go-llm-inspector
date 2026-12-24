$ErrorActionPreference = 'Stop'
Push-Location "$PSScriptRoot/../web"
try {
    $credential = if (Test-Path ../.local/admin-phase7.xml) {Import-Clixml ../.local/admin-phase7.xml} else {Import-Clixml ../.local/admin.xml}
    $env:INSPECTOR_USER = $credential.UserName
    $env:INSPECTOR_PASSWORD = $credential.GetNetworkCredential().Password
    pnpm e2e
    if ($LASTEXITCODE) { throw '浏览器验收未通过' }
} finally {
    Remove-Item Env:INSPECTOR_USER,Env:INSPECTOR_PASSWORD -ErrorAction SilentlyContinue
    Pop-Location
}
