# AgentDesk 本机版

一个命令管理多个 project 的任务，给同一台电脑上的多个 AI 会话用。没有网页、登录和后台服务，只需要 Python（在 3.15 上测过）。

所有 project 存在一个 SQLite 文件 `~/.agentdesk/desk.sqlite3`，第一次使用时自动建好。要放别处，用环境变量 `AGENTDESK_DB` 指定。

## 开始用

新建 project，`--root` 是它的文件夹，`--shared` 是允许几个 AI 同时改的文件：

```powershell
python C:\Users\Aaron\Desktop\agent-desk\local\desk.py --agent me project add SHOP "Shopify 主题" --root D:\shop --shared "*.md"
```

命令会给出一段说明，放进那个文件夹的 `AGENTS.md` 或 `CLAUDE.md`。以后在那里打开 Claude Code 或 Codex，说“看看有什么可以做的任务”就行。

查看所有 project 的情况，等你处理的事排在最前面：

```powershell
python C:\Users\Aaron\Desktop\agent-desk\local\desk.py
```

## 常用命令

下面省略 `python …\desk.py`。在 project 文件夹里会自动认出是哪个 project，其他地方加 `-p 编号`。

| 要做的事 | 命令 |
|---|---|
| 看规则和任务 | `here` |
| 看一个任务 | `show SHOP-1` |
| 新建任务 | `add "标题" --body "说明" --accept "验收条件" --priority 1 --need SHOP-3` |
| 领取 | `claim SHOP-1 --files src/a.js src/b.css` |
| 增减占用的文件 | `files SHOP-1 --add src/c.js --drop src/a.js` |
| 记进展 | `note SHOP-1 "做到哪了" --next "下一步"` |
| 交付 | `finish SHOP-1 "做了什么" --evidence 文件或测试结果` |
| 停手，卡住加 `--blocked` | `handoff SHOP-1 "做到哪了" --next "下一步或等什么"` |
| 验收、退回 | `accept SHOP-1 3 "核对了什么"`、`return SHOP-1 3 "要改什么"` |
| 收回没人在做的任务 | `release SHOP-1 "原因"` |
| 等用户处理的事 | `ask "要用户做什么" --why "原因"`、`answer 1 "答复"` |
| 备份 | `backup D:\backup\desk.sqlite3` |

还有 `edit`、`find`、`locks`、`history`、`pause`、`resume`、`close`、`reopen`、`project`，用 `--help` 查看。`accept` 等命令里的数字是 `show` 显示的修订号，别人改过就会被拒绝。

长文字可以写进 UTF-8 文件，用 `"@文件"` 代替，在 PowerShell 里要带引号。写 `-` 则从标准输入读取。

## 规则

- 同一个任务只能有一个人在做，同一个文件只能被一个任务占用。整个目录要写成 `!目录`。文件以外的东西写成 `类型:名称`，例如 `theme:staging`。
- 路径相对 project 文件夹。`.claude/worktrees` 里的副本按原文件算。
- 前置任务没完成就不能领取，前置可以是别的 project 的任务。
- 不能验收自己的交付。Claude Code 和 Codex 的每个会话自动算一个人，其他 AI 和你自己用 `--agent 名字`。子 Agent 和主会话算同一个人，单独领任务时要各自加名字。
- 占用不会自动到期。超过 12 小时没动静会标出来，由你或别的 AI 用 `release` 收回。
- 这些只约束按规则使用的 AI，不能阻止有人直接改文件或冒用名字。

## 开发

规则都在 `store.py`，`desk.py` 只管命令和显示。在 `local` 里运行测试，约 5 秒：

```powershell
python -B -m unittest
```
