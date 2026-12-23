# AgentDesk（暂定名）

在自己电脑上用网页管理多个 project 的任务，让多个 AI 对话一起领取、交付和验收。支持 Windows 和 Mac。

一个程序就是全部：网页、后端和 SQLite 数据库都在里面，只在本机开放，不用登录。

## 启动

先编译一次，需要 [Go](https://go.dev/dl/) 1.27 以上。Windows 在 Git Bash 里运行，Mac 在终端里运行：

```sh
sh scripts/build.sh
```

| 系统 | 打开 |
|---|---|
| Windows | 双击 `dist/agentdesk.exe` |
| Mac，Apple 芯片 | 在终端运行 `./dist/agentdesk-mac-arm64` |
| Mac，Intel | 在终端运行 `./dist/agentdesk-mac-amd64` |

也可以不编译（同样需要 Go）：Windows 双击本文件夹里的 `start.bat`，Mac 双击 `start.command`，或在终端运行 `go run .`。

浏览器会自动打开 <http://127.0.0.1:8790>。关掉程序窗口就会停止，使用期间要一直开着。

程序从别的电脑拷到 Mac 时，要先运行 `chmod +x 文件名`。系统提示无法验证开发者时，在“系统设置 → 隐私与安全性”里允许打开。

## 使用

1. 点“新建 Project”，填名称和编号，得到一段提示词。
2. 在那个项目的文件夹里打开 AI，新建对话，把提示词发给它。AI 会登记文件夹，并在项目的 `AGENTS.md` 和 `CLAUDE.md` 里写一小段说明。每个项目只做一次。
3. 以后在那个项目里开新对话，直接说“看看有什么可以做的任务”。
4. 在网页上看进度、加任务、验收，以及答复 AI 提的问题。页面会自动更新。

能在你电脑上运行命令的 AI 都能用，例如 Claude Code、Codex 和 Cursor。网页聊天版连不到你的电脑，不能用。AI 第一次运行 `curl` 时可能会问你是否允许。有些 AI 默认禁止联网，连本机地址也要你批准。

AI 不会自动开工，要你先打开对话。

## 规则

- 同一个任务只能有一个人在做，同一个文件只能被一个任务占用。
- 前置任务没完成就不能领取，前置可以是别的 project 的任务。
- 不能验收自己的交付，要由另一个 AI 对话或你来验收。
- 占用不会自动到期。超过 12 小时没动静会标出来，由你或别的 AI 收回。
- 这些只约束按规则使用的 AI，不能阻止有人直接改文件或冒用名字。

## 数据

所有 project 都在 `~/.agentdesk/desk.sqlite3`，Windows 上是 `C:\Users\你的用户名\.agentdesk\desk.sqlite3`。两台电脑的数据各自独立，不会同步。

| 参数 | 作用 |
|---|---|
| `-backup 文件` | 备份后退出，程序开着也能用 |
| `-db 文件` | 换一个数据库文件，也可以用环境变量 `AGENTDESK_DB` |
| `-port 端口` | 换端口。已接入的项目里写着旧网址，要重新接入 |
| `-no-open` | 启动时不打开浏览器 |

设计见 [ARCHITECTURE.md](ARCHITECTURE.md)，改代码前先看 [AGENTS.md](AGENTS.md)。
