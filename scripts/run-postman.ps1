# Run with PowerShell 7 in the workspace. Only mount the collection.
param([switch]$Chat)
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$admin = Import-Clixml -LiteralPath .local/admin.xml
$name = if ($Chat) {'Chat'} else {'Inspector'}
$collection = (Resolve-Path "postman/$name.postman_collection.json").Path
$container = docker compose ps -q api
if (!$container -or $LASTEXITCODE) {throw 'Start the API container first'}
$envData = @{name='local';values=@(@{key='adminPassword';value=$admin.GetNetworkCredential().Password;enabled=$true})}
try {
    $envData | ConvertTo-Json -Compress -Depth 5 | docker run --rm -i --network "container:$container" --mount "type=bind,source=$collection,target=/etc/newman/inspector.json,readonly" --tmpfs /run/local:rw,noexec,nosuid,size=1m --entrypoint sh postman/newman:alpine -ec 'umask 077; cat >/run/local/env.json; newman run /etc/newman/inspector.json -e /run/local/env.json --ignore-redirects --timeout-request 10000 --timeout 60000 --bail --color off'
    if ($LASTEXITCODE) { throw "Postman collection failed" }
} finally {
    Remove-Variable envData,admin
}
