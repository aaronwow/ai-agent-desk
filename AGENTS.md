# AI 协作规则

AgentDesk 是多人多 AI 的任务平台。先读 [ARCHITECTURE.md](ARCHITECTURE.md) 了解范围，[README.md](README.md) 里有启动和测试命令。

## 不能破坏的规则

- **一次写入一个事务。** 所有 project 内的写入都走 `projectdb.Write`。它先锁住 project 行，检查、修改、事件和幂等记录在同一事务里完成。锁内不做网络请求。
- **规则只写在 `internal/service`。** 页面接口和 MCP 调用同一批函数。前端隐藏按钮只是方便，不算权限检查。
- **每次请求重新查权限。** 用 `access.Authorize`，不缓存成员关系。非成员一律得到“不存在”。
- **查询都要带 `project_id`。** 行级安全是第二道防线，不能只靠它。数据库应用账号不能是超级用户。
- **修改要带修订号。** 冲突时返回最新内容。领取后的写入还要带领取编号，编号作废就拒绝。
- **事件只增不改。** 需要撤销时写一条新事件。
- **令牌和会话只存摘要。** 不写进日志、事件或错误信息。

## 任务的两个状态

- `stage` 由平台固定，表示谁拿着：`idle offered running review accepted stopped blocked merged retired`。
- `status` 表示流程走到哪：`todo doing verify blocked paused done`。第二阶段起由 project 自定。
- 页面上的队列（可领取、进行中等）由 `task_query.go` 的 SQL 根据两者和前置任务算出，不存表。

## 代码约定

- 后端沿用 unified-erp：接口都是 `POST /api/v1/...`，返回 `{code,message,data}`，分层为 api、controller、service、dao。不建 `internal/logic`。
- `dao`、`do`、`entity` 和 `api` 对应的接口文件由 `gf` 生成，不手改。
- 接口的请求结构直接内嵌 service 的输入类型，与 ERP 不同。页面和 MCP 用同一份输入，分开写两份容易不一致。
- 修订冲突时 `data` 带最新任务，其他失败为 `null`。
- MCP 工具数量要少，返回用短文字，不返回整段 JSON。
- 页面不解释内部实现，文字用大白话。

## 验证

- 领取、锁、权限和验收的改动必须有连真实 PostgreSQL 的测试。涉及抢占的加进 `race_test.go`。
- 与旧系统行为的对应关系在 [docs/aaemu-tests.md](docs/aaemu-tests.md)，改动其中的行为要同步更新。
- 测试只连 `TEST_DB_NAME` 指定的 `_test` 库。
- 不部署、不对外监听、不接真实的外部登录，除非用户明确要求。
