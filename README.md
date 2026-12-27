# ProjectDesk

给单个项目用的任务管理系统。装进任意项目，AI 按它规划、领任务、交付和验收，几条线可以同时跑。你在网页上看进度、做决定。不想用了随时移除，项目原来的规范一字不变。

整套就是一个 `desk.exe`，提示词、看板和 SQLite 都在里面，不用装别的。

## 装进项目

空文件夹和老项目都一样，二选一：

- **双击。** 把 `desk.exe` 复制到项目文件夹，双击，按回车确认。装好会自动打开看板。
- **命令。** 在项目文件夹里运行：

```powershell
D:\ProjectDesk\desk.exe init
```

它只做两件事：建一个 `.desk` 文件夹（程序自己也复制进去），在 `AGENTS.md` 末尾加一小段引用，没有就新建。之后项目外面的那份 `desk.exe` 就用不到了。

## 放 skill

把整个 skill 文件夹放进 `.desk\skills`，马上生效，不用重装。游戏项目：

```powershell
Copy-Item -Recurse D:\ProjectDesk\skills\game .desk\skills\game
```

放对的样子是 `.desk\skills\game\SKILL.md`。运行 `.desk\desk.exe doctor` 可以检查。

## 开始用

在这个项目里开一个 AI 对话，用平常的话说：

- 老项目：“用任务系统管理这个项目，把现在要做的事整理进去。”
- 新项目：“用任务系统管理这个项目，我想做一个……”

它会先看项目和 skill，问你几个关键问题，再把任务建好。之后让它派工，或你自己多开几个对话，各说一句“你负责服务端”之类的话。

看板：双击 `.desk\desk.exe`。

## 先定稿再开工

设计、图纸这类要先点头的，让负责人把后面的任务挂到一道闸上。没放行谁都领不了，看板上写着“等放行”。

```powershell
.desk\desk.exe gate 登录页 --add T5 T6 --as lead
```

```powershell
.desk\desk.exe gate 登录页 --open "图和文字一致，用户点过头" --as lead
```

## 岗位知识怎么跟着项目更新

不用你管，它自己转：

1. 岗位做任务时学到的东西，例如接口在哪、哪一步有坑，记成一条经验，写明给哪些岗位、和哪些文件有关。
2. 用得上的岗位开工、领任务时会看到。对话还开着的，下次运行命令时会收到提醒。
3. 有关的文件后来被改过，这条经验会标成“用前先核对”。核对后更新或作废。
4. 每完成 10 项，负责人整理一次，把必须遵守的升成规矩。拖到 20 项还没整理，就不能再派新活。

看板的“经验”页能看到每个岗位积累了什么。岗位手册本身不变，换个项目还能用。

## 移除

```powershell
.desk\desk.exe detach
```

`AGENTS.md` 恢复原样。任务记录还在 `.desk` 里，彻底不要了再手动删掉这个文件夹。

## 升级

用新版 `desk.exe` 在项目里再运行一次 `init`。任务、`config.json`、`rules.json`、`notes` 和 `skills` 都不动。项目里直接改过的系统文件会先备份到 `.desk\data`。

## 项目自己的设置

| `.desk` 里的文件 | 用途 |
|---|---|
| `config.json` | 看板端口、同时做几项（0 不限）、重操作同时跑几个和谁先（`heavy_order`）、公用文件、复盘间隔、补充规则最多几行（`notes_lines`）、耗时上限、交付时自动跑的检查 |
| `rules.json` | 本项目的写法限制，格式同 skill 的 `rules.json` |
| `notes/all.md`、`notes/岗位编号.md` | 本项目对流程和岗位的补充 |
| `roles/岗位编号.md` | 本项目自己加的岗位 |

```json
{
  "heavy": ["build"],
  "heavy_order": [["lead"], ["server"]],
  "shared": ["server/cmd/server/main.go"],
  "checks": [{"name": "单元测试", "when": ["server/**"], "cmd": "cd server && go test ./...", "minutes": 10}],
  "limits": {"build": 300}
}
```

## 自己写一个 skill

一个文件夹，只有 `SKILL.md` 必须有，开头写 `name` 和 `description`，格式和 Claude、Codex 的 skill 相同。其余按需要加：

| 文件 | 作用 |
|---|---|
| `roles/*.md` | 岗位手册，写法见 [游戏 skill 的说明](skills/game/roles/_FORMAT.md) |
| `skill.json` | 部门、层次名称、要计时的操作（`heavy` 会自动排队）、起步计划的文件名 |
| `rules.json` | 交付时自动检查的写法 |

## 改这个工具

需要 Go。改完先测再编译：

```powershell
go test .
```

```powershell
go build -trimpath -ldflags "-s -w" -o desk.exe .
```

为什么这样设计，见 [DESIGN.md](DESIGN.md)。
