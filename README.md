# ProjectDesk

给单个项目用的任务管理系统。装进任意项目，AI 按它领任务、交付和验收，你在网页上看进度、做决定。不想用了随时移除，项目原来的规范一字不变。

只需要 Python 3.9 以上，不用装别的。

## 装进项目

```powershell
python D:\ProjectDesk\install.py D:\你的项目 --ext game
```

不做游戏就去掉 `--ext game`。它只做两件事：建一个 `.desk` 文件夹，在 `AGENTS.md` 末尾加一小段引用。没有 `AGENTS.md` 就新建一份。

## 开始用

在项目文件夹里：

```powershell
python .desk/desk.py serve
```

这是给你看的看板。然后开一个 AI 对话，说一句“你是这个项目的负责人”，它会读手册并接管任务。全新的游戏项目，再请它“用起步计划建好第一批任务”。

两种用法都行：

- **一个负责人对话，加若干岗位对话。** 负责人派工，岗位做，做完交回。
- **只开一个对话。** 它轮流用不同岗位的身份，一项一项做完，每项由另一个独立的子 Agent 核对。

## 移除

```powershell
python .desk/desk.py detach
```

`AGENTS.md` 恢复原样。任务记录还在 `.desk` 里，彻底不要了再手动删掉这个文件夹。

## 升级

改 `D:\ProjectDesk` 里的文件，再运行一次安装命令。任务数据、`config.json`、`rules.json` 和 `notes` 不会被覆盖。项目里直接改过的系统文件会先提醒，不会悄悄盖掉。

## 里面有什么

| 位置 | 内容 |
|---|---|
| [desk/START.md](desk/START.md) | 所有 AI 开工先读的一页 |
| [desk/prompts/lead.md](desk/prompts/lead.md) | 负责人手册 |
| [desk/prompts/worker.md](desk/prompts/worker.md) | 执行者手册 |
| [desk/prompts/review.md](desk/prompts/review.md) | 验收手册 |
| [desk/prompts/improve.md](desk/prompts/improve.md) | 计时、复盘和改进提示词 |
| [extensions/game](extensions/game/README.md) | 游戏开发扩展：7 个部门、31 个岗位 |
| [DESIGN.md](DESIGN.md) | 为什么这样设计 |

## 项目自己的设置

都在项目的 `.desk` 里，升级不会动。

| 文件 | 用途 |
|---|---|
| `config.json` | 同时做几项、看板端口、复盘间隔、耗时上限、交付时自动跑的检查 |
| `rules.json` | 本项目的写法限制，格式同扩展的 `rules.json` |
| `notes/all.md`、`notes/岗位编号.md` | 本项目对流程和岗位的补充，由负责人写 |

交付时自动跑测试的写法：

```json
{
  "checks": [{"name": "单元测试", "when": ["server/**"], "cmd": "cargo test", "minutes": 10}],
  "limits": {"build-client": 300}
}
```

## 改完怎么验

```powershell
python -B D:\ProjectDesk\tests\test_desk.py
```
