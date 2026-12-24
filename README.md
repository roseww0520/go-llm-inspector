# go-llm-inspector

一个用于调试和比较大模型接口的中文 Web 控制台。你可以发送普通或流式消息，批量检查模型对协议的支持情况，再从同一份报告里比较首字时间、耗时、Token 用量和失败原因。

[快速开始](#快速开始) · [系统截图](#系统截图) · [示例报告](reports/inspection-7.json) · [参与开发](CONTRIBUTING.md) · [安全说明](SECURITY.md) · [MIT 许可证](LICENSE)

## 快速开始

安装 Git 和支持 `include` 的 Docker Compose，启动 Linux 容器引擎。在仓库页面复制克隆地址，执行 `git clone https://github.com/roseww0520/go-llm-inspector.git`，再进入 `go-llm-inspector` 根目录。下载源码压缩包的用户直接进入解压后的项目根目录。

**Windows** 使用 PowerShell 7.4 或更新版本。

```powershell
pwsh -NoProfile -File scripts/setup.ps1
```

**Linux 和 macOS** 使用 Bash，需安装 curl。

```bash
bash scripts/setup.sh
```

首次运行时，脚本自动生成本地配置、构建镜像、迁移数据库。按提示为 **admin** 设置 12 至 72 字节的密码，输入时屏幕不会显示字符。脚本随后创建 Local Mock 服务并同步三个模拟模型。已有用户的数据库会跳过账号和模型初始化。已有 `.env` 会保留，升级前请先备份数据。

打开 [http://127.0.0.1:8088](http://127.0.0.1:8088)，在“模型对话”中选择 `mock-gpt`。也可以到“创建任务”选择三个模拟模型，勾选“普通对话”“流式文本”“结束标记”，预览后提交。预期收到 **6 次请求、9 条检查结果**。

无需本机安装 Go、Node.js、MySQL 或 Redis。默认关闭外部调用，无需真实 API Key。首次构建需要访问镜像和依赖源。如遇端口冲突，在本地 `.env` 中调整相应端口并重新运行安装脚本。

## 能检测什么

| 功能 | 你可以验证的内容 |
| --- | --- |
| 对话调试 | JSON 普通回复、SSE 增量回复、停止生成、多轮消息和参数 |
| 批量巡检 | 13 个内置用例，按请求类型合并执行，支持预览、进度查询和取消 |
| 检测报告 | 模型对比、兼容性矩阵、TTFT、P50、P95、Token 用量和 JSON / CSV 导出 |
| 资源管理 | Provider 和模型目录、角色授权、账户限额、调用记录和操作审计 |

首次安装不会导入历史账号、调用记录或任务。报告评估接口行为，不评判回答质量。

## 系统截图

### 模型对比

在同一份报告里比较首字时间、响应耗时和 Token 用量。下图来自一次小样本巡检，结果仅代表当次请求。

![千问与 Kimi 三款模型的协议通过率、响应速度和 Token 用量](assets/screenshots/comparison.png)

<details>
<summary>系统概览 · 查看近七天的调用趋势和最近的检测任务</summary>

![系统概览中的可用模型、调用趋势和最近任务](assets/screenshots/dashboard.png)

</details>

<details>
<summary>模型对话 · 调整参数并查看单次请求的耗时和用量</summary>

![使用本地 mock-gpt 调试普通对话并查看响应指标](assets/screenshots/chat.png)

</details>

<details>
<summary>兼容性矩阵 · 逐项对照不同模型的协议检测结果</summary>

![三款模型在普通对话、流式文本、结束标记等九项检查中的结果](assets/screenshots/matrix.png)

</details>

## 部署结构

Vue 3 和 TypeScript 控制台通过 Nginx 访问 Go API。MySQL 保存业务数据和额度账本，Redis 处理限流与并发控制，独立的 Mock 服务模拟上游响应。Compose 默认将端口绑定到本机。当前面向个人单实例使用。

## 第八阶段 · 开源部署

当前数据库版本 **13**。新增 Windows 与 Bash 安装入口、首次启动初始化、可配置共享预算、Kimi 固定温度适配、发布检查和 GitHub Actions。升级不会清空账本。
