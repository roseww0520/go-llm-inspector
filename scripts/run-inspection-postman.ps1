param([switch]$IsolatedCancel)
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
if ($IsolatedCancel) {
    if ($env:INSPECTOR_INTEGRATION -ne '1' -or $env:DB_NAME -ne 'inspector_test' -or !$env:ISOLATED_API_ID) {throw 'Requires the temporary test project'}
    $container=$env:ISOLATED_API_ID
    $password=$env:TEST_ADMIN_PASSWORD
    $file='InspectionCancel'
} else {
    $container=docker compose ps -q api
    $password=(Import-Clixml .local/admin.xml).GetNetworkCredential().Password
    $file='Inspection'
}
if (!$password -or $container -notmatch '^[a-f0-9]{64}$') {throw 'Missing credentials or API container'}
$collection=(Resolve-Path "postman/$file.postman_collection.json").Path
$values=@(@{key='adminPassword';value=$password;enabled=$true})
if ($IsolatedCancel) {$values+=@{key='isolated';value='yes';enabled=$true}}
try {
    @{name='local';values=$values} | ConvertTo-Json -Compress -Depth 6 | docker run --rm -i --network "container:$container" --mount "type=bind,source=$collection,target=/etc/newman/inspection.json,readonly" --tmpfs /run/local:rw,noexec,nosuid,size=1m --entrypoint sh postman/newman:alpine -ec 'umask 077; cat >/run/local/env.json; newman run /etc/newman/inspection.json -e /run/local/env.json --ignore-redirects --timeout-request 10000 --timeout 60000 --bail --color off'
    if ($LASTEXITCODE) {throw 'Inspection collection failed'}
} finally {Remove-Variable values,password}
