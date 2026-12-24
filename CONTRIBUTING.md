# 参与开发

请优先用 Local Mock 复现问题。提交前说明改动目的、复现步骤和验证结果。不要在自动化测试里使用真实模型密钥。

## 本地检查

后端使用 go.mod 指定的 Go 工具链，前端使用 Node.js 24 与 pnpm 11.25.0。安装说明见[快速开始](README.md#快速开始)。

```bash
go vet ./...
go test ./...
docker build --target race .
cd web
pnpm install --frozen-lockfile
pnpm typecheck
pnpm lint
pnpm test:unit
pnpm build
```

Windows 无 C 编译器时可用上面的 Docker 目标完成竞态检测。前端本地开发运行 `pnpm dev`。

## 隔离测试

在项目根目录完成本地安装后，使用 PowerShell 7.4+ 和 Chrome 运行。脚本使用临时 Compose 项目及临时数据库，依赖本机构建的镜像。若镜像前缀不是 go-llm-inspector，先将 TEST_IMAGE_PREFIX 设置成部署时的 Compose 项目名。

```powershell
pwsh -NoProfile -File scripts/verify-phase6-isolated.ps1 -GoCoverageOnly
pwsh -NoProfile -File scripts/verify-phase6-isolated.ps1
```

请预留 40306、40379、48080、48088 和 49090 端口。第一条验证 Go 与 MySQL、Redis 和 Mock 的交互，第二条执行 Playwright 并核对依赖故障时的就绪响应。

## 持续集成

[GitHub Actions](.github/workflows/ci.yml) 在 push、拉取请求和手动触发时执行检查。一个作业运行 Git 索引检查、Go 静态检查和竞态测试、前端类型检查、单测及构建。另一个作业在 Ubuntu 中通过 Bash 新装，再通过 PowerShell 重跑，核对配置和原密码保留，随后验证模拟请求、隔离数据库和浏览器流程。工作流只读取仓库，不要求模型密钥，也不自动发布。

提交前按[安全说明](SECURITY.md)检查工作区、暂存区及截图。贡献按仓库的 [MIT 许可证](LICENSE)发布。
