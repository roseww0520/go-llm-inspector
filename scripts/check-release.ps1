#requires -Version 7.4
# 只输出风险类别和文件名。默认检查工作目录及未忽略的新文件，-Staged 检查索引快照。
[CmdletBinding()]
param([switch]$Staged)
$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/.."
try {
    $top=git rev-parse --show-toplevel 2>$null
    if ($LASTEXITCODE -or (Resolve-Path -LiteralPath $top).Path -ne $PWD.Path) {
        throw '请在此项目根目录初始化独立 Git 仓库后再检查。'
    }
    $options=@('--cached')
    if(!$Staged){$options+=@('--others','--exclude-standard')}
    $files=@(git -c core.quotePath=false ls-files @options)
    if($LASTEXITCODE){throw 'Cannot read Git file list'}
    $issues=0
    foreach($required in '.env.example','web/.env.example','LICENSE','README.md','.github/workflows/ci.yml','compose.yaml','web/pnpm-lock.yaml','scripts/setup.sh','scripts/setup.ps1'){
        if($files -cnotcontains $required){Write-Warning "缺少 $required";$issues++}
    }
    $patterns=@{
        'private-key'='-----BEGIN (?:[A-Z ]+ )?PRIVATE KEY-----'
        'provider-token'='(?<![a-z0-9])(?:sk-[a-z0-9_-]{16,}|gh[pousr]_[a-z0-9]{30,}|github_pat_[a-z0-9_]{20,}|AKIA[0-9A-Z]{16})'
        'jwt'='\beyJ[\w-]{8,}\.eyJ[\w-]{8,}\.[\w-]{10,}'
        'secret-setting'='(?m)^\s*(?:export\s+)?(?:DB_PASSWORD|MYSQL_ROOT_PASSWORD|JWT_SECRET|REDIS_PASSWORD|BAILIAN_API_KEY|NEW_API_\w+_KEY)[ \t]*=[ \t]*[^\s$#|]+'
        'local-profile'='(?i)[a-z]:[\\/]Users[\\/][^\s\\/]+[\\/]'
    }
    $links = git -c core.quotePath=false ls-files --stage | Where-Object { $_ -match '^(120000|160000) ' }
    if($LASTEXITCODE -or $links){throw '索引包含链接或子模块，请人工复核并使用普通源码文件。'}
    foreach($file in $files){
        if ($file -match '^docs/|(^|/)(\.env(?!\.example$)(\.|$)|\.local/|\.smoke/|\.cache/|\.gopath/|node_modules/|backups/|test-results/|dist/|coverage/|playwright-report/)|\.(xml|bak|pem|key|p12|pfx|dump|exe|zip|sql\.gz)$|^(?!migrations/).*\.sql$' -or $file.StartsWith('"')) {
            Write-Warning "禁止发布的路径 $file";$issues++;continue
        }
        if ($file -match '\.png$'){continue}
        if ($Staged){
            $body=(git cat-file blob ":$file") -join "`n"
            if($LASTEXITCODE){throw "Index read failed for $file"}
        } else {
            if(!(Test-Path -LiteralPath $file -PathType Leaf)){Write-Warning "缺失文件 $file";$issues++;continue}
            if((Get-Item -Force -LiteralPath $file).LinkType){Write-Warning "链接文件 $file";$issues++;continue}
            $body=[IO.File]::ReadAllText((Join-Path $PWD $file))
        }
        if ($file -eq '.env.example' -and ($body -notmatch '(?m)^INSPECTOR_ALLOW_EXTERNAL=false\r?$' -or $body -match '(?m)^INSPECTOR_ALLOW_EXTERNAL=(?!false\r?$)')) {
            Write-Warning '示例配置必须关闭外部调用。';$issues++
        }
        foreach($rule in $patterns.Keys){
            if($body -match $patterns[$rule]){Write-Warning "$file [$rule]";$issues++}
        }
    }
    if($issues){throw "发现 $issues 项风险，请修正后重试。"}
    Write-Host "PASS $($files.Count) 个文件通过路径和文本规则检查。截图、历史提交及示例数据仍需人工复核。"
} finally {Pop-Location}
