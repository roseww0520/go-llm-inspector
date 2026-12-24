# 安全与发布检查

默认部署只在回环地址开放服务，关闭真实调用。将服务提供给其他机器前，请独立评估 HTTPS、访问控制、密钥存储、备份恢复和监控。当前方案面向个人单实例使用。

## 发布前

- 只发布空白 .env.example。真实 .env、本机凭据、数据库备份、日志和测试输出不要纳入仓库。不要向他人提供展开后的 Docker Compose 配置。
- 使用独立的 Git 仓库。在首次提交前运行下方两次检查。第一步检查工作区，第二步读取 Git 索引里的实际文件内容。
- 逐个查看计划发布的截图和样例报告，确认没有私密对话、个人身份信息或真实凭据。文本规则无法判定截图、完整 Git 历史或全部可能的秘密格式。样例以外的新报告默认忽略。

```powershell
pwsh -NoProfile -File scripts/check-release.ps1
git status --short
git add -- .
pwsh -NoProfile -File scripts/check-release.ps1 -Staged
git diff --cached --stat
```

若已有密钥被提交或公开，优先在签发方撤销并轮换，检查使用记录，再处理泄露文件和仓库历史。仅删除文件或更新忽略规则无法撤销已公开的密钥。

## 生成源码包

核对暂存内容后，在仓库根目录运行以下命令。

```powershell
pwsh -NoProfile -File scripts/package-release.ps1
```

脚本重新检查 Git 暂存区，确认目录树没有变化，再通过 `git archive` 生成 `release/` 下的 ZIP 和 SHA-256 校验文件。文件名取自目录树哈希的前 12 位。包中不含 Git 历史、未暂存修改或本地运行环境。脚本不会提交或上传文件。使用 `Get-FileHash -Algorithm SHA256 <压缩包路径>` 核对下载文件与可信来源提供的校验值。

## 报告问题

如仓库已启用 GitHub 私密漏洞报告，请从 Security 页面联系维护者。否则先向维护者索取私密联络方式。请提供版本、受影响模块和脱敏复现步骤，不要在公开 Issue 中粘贴密钥、密码、完整请求或业务数据。
