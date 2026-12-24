#requires -Version 7.4
# 仅使用审核过的 Git 索引，不读取本地环境变量或未暂存文件。
$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/.."
try {
    $tree=git write-tree
    if($LASTEXITCODE){throw '无法读取 Git 暂存区。'}
    & "$PSScriptRoot/check-release.ps1" -Staged
    $verified=git write-tree
    if($LASTEXITCODE -or $tree -ne $verified){throw '暂存区发生变化，请重新检查。'}
    $null=New-Item -ItemType Directory -Force release
    $zip="release/go-llm-inspector-$($tree.Substring(0,12)).zip"
    git archive --format=zip --prefix=go-llm-inspector/ --output=$zip $tree
    if($LASTEXITCODE){throw '归档失败。'}
    $hash=(Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $(Split-Path $zip -Leaf)" | Set-Content -LiteralPath "$zip.sha256" -Encoding ascii
    Write-Host "Created $zip and $zip.sha256"
} finally { Pop-Location }
