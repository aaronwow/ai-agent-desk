# AI 协作规则

AgentDesk 是单人本机使用的多 project 任务工具，代码在 `local/`。先读 [ARCHITECTURE.md](ARCHITECTURE.md) 了解设计，用法见 [local/README.md](local/README.md)。

## 不能破坏的规则

- **一次写入一个事务。** 所有写入都走 `store.write`，检查、修改和日志一起成功或一起撤回。
- **规则只写在 `local/store.py`。** `desk.py` 只管命令和显示。
- **修改和验收要带修订号。** 领取后的写入只允许当前执行者。
- **操作日志只增不改。** 需要撤销时写一条新的。
- **project 之间互不影响。** 查询任务列表和文件占用时要限定 project，只有总览和跨 project 前置例外。

## 约定

- 只用 Python 标准库，不加第三方依赖。
- 输出用短文字，不返回整段 JSON，少占 AI 的上下文。
- 提示文字用大白话，拒绝时说明原因和下一步。

## 验证

- 在 `local` 里运行 `python -B -m unittest`。
- 改动领取、占用、前置和验收要有测试，涉及抢占的用多进程测试。
- 测试和试用用 `AGENTDESK_DB` 指定临时文件，不碰 `~/.agentdesk` 里的真实数据。
- 改了设计或命令，同步更新文档。
