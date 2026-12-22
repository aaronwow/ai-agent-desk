# AgentDesk（暂定名）

人和 AI 共用的任务平台：新建 project，让 AI 连上来，一起领取、交付和验收任务，页面实时更新。

现在是第一阶段，只在本机使用。整体设计见 [ARCHITECTURE.md](ARCHITECTURE.md)，改代码前先看 [AGENTS.md](AGENTS.md)。

## 启动

需要 PowerShell 7、Go 1.27、Node 26、pnpm 12 和 PostgreSQL 16 的程序文件（默认在 `C:\Program Files\PostgreSQL\16\bin`，其他位置用环境变量 `AGENTDESK_PG_BIN` 指定）。

```powershell
pwsh -File scripts/start.ps1
```

打开 <http://127.0.0.1:8790>，点一个测试账号的名字登录。演示 project 里的内容可以随意改。按 `Ctrl+C` 停止服务。

脚本会另建一个数据库实例：只监听 `127.0.0.1:55440`，数据在 `.local/pg`，随机密码写在 `.env`。它不会连接你电脑上原有的 PostgreSQL。停止服务后数据库仍在运行，需要时单独停：

```powershell
pwsh -File scripts/db.ps1 stop
```

## 连接 AI

1. 进入 project，打开“设置”，点“连接 AI”，填名称和权限。
2. 页面给出一条命令，在要让 Claude Code 工作的文件夹里运行：

   ```
   claude mcp add --transport http agentdesk http://127.0.0.1:8790/mcp --header "Authorization: Bearer <令牌>"
   ```

3. 在那个文件夹打开 Claude Code，说“看看 agentdesk 里有什么可以做的任务”。

令牌只显示一次，只对这一个 project 有效，默认 90 天到期，随时可以在设置里更换或停用。AI 的权限不会超过你自己的。

干活的和验收的要用两个 AI 身份，因为谁都不能验收自己的交付。其他支持远程 MCP 的 AI 用同样的地址和请求头。

## 开发

| 要做的事 | 命令 |
|---|---|
| 启动数据库 | `pwsh -File scripts/db.ps1 start` |
| 后端测试（用独立的测试库） | 在 `server` 运行 `go test -p 2 ./...` |
| 只启动后端 | 在 `server` 运行 `go run .` |
| 前端热更新，地址 <http://127.0.0.1:5190> | 在 `web` 运行 `pnpm dev`，后端要同时开着 |
| 前端类型检查和编译 | 在 `web` 运行 `pnpm build` |
| 改表结构 | 在 `server/manifest/sql/migrations` 加迁移，把 `RequiredSchemaVersion` 加一，运行 `go run . migrate up`，再运行 `hack/gen-dao.ps1` |

## 登录

目前只有本机测试账号，服务监听非本机地址时会拒绝启动。以后接公司单点登录，实现 `server/internal/service/auth/provider.go` 里的 `RedirectProvider` 并传给 `auth.New`，业务代码不用改。
