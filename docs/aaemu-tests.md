# AAEMU 旧测试对照表

来源是 `D:\AAEMU\UE\Progress` 的测试，2026-12-22 逐条核对，只读未改。新测试除另注明外都在 `server/internal/service/task`。

- **已改写**：新测试覆盖同样的行为，全部通过。
- **不适用**：旧系统特有，新系统没有对应的东西。
- **后续**：想保留的能力，放在后面的阶段。

## 领取与交付（test_tasks.py）

| 旧测试 | 结果 | 新测试或原因 |
|---|---|---|
| test_direct | 已改写 | TestDirectClaim |
| test_directed_inbox | 已改写 | TestOfferAndInbox |
| test_serial | 已改写 | TestOfferAndInbox |
| test_scope_and_receipt | 已改写 | TestStaleRevisionAndTransfer |
| test_transfer | 已改写 | TestStaleRevisionAndTransfer、TestOldClaimOfSameHolderIsVoid |
| test_race | 已改写 | TestRaceSameTask，另加 TestRaceConflictingResources、TestRaceRetry、TestRaceEventSequence |
| test_fill_missing_criteria | 已改写 | TestAcceptanceCriteria |
| test_create | 已改写 | TestPrerequisites |
| test_portable_agent_cli | 已改写 | `internal/cmd` 的 TestTwoAgentsThroughMCP：不同身份领取、交付、验收。命令行参数部分不适用 |
| test_web | 已改写 | `internal/cmd` 的 TestHTTPGuards 和 TestTwoAgentsThroughMCP：读取需要登录、写入来源受限、变化能推到页面 |
| test_agent_priority | 不适用 | 从环境变量认身份，现在由令牌决定，调用方不能自称是谁 |
| test_routing | 不适用 | 按 AAEMU 的领域指定阅读文件，由 project 的规则说明代替 |
| test_brief | 不适用 | 检查 AAEMU 文档路径。简报在 MCP 测试中只检查了领取编号不外泄 |
| test_soft_contract | 后续 | 接口约定变化后提示复核，随知识条目和证据一起做 |

## 占用（test_locks.py、test_shared_doc.py）

| 旧测试 | 结果 | 新测试或原因 |
|---|---|---|
| test_server_tasks_run_side_by_side | 已改写 | TestParallelTasksShareRegistrationFile。后端最多三个执行者是 AAEMU 的规则，不做 |
| test_wide_scope_needs_a_mark | 已改写 | TestWideScopeNeedsMark |
| test_rescope | 已改写 | TestAdjustLocks |
| test_directory_and_exceptions | 已改写 | TestSharedDocuments 覆盖领取部分。平台不写本地文件，写入部分不适用 |
| test_writers | 不适用 | 平台代写共享文件，新平台不碰代码仓库，由 Git 合并 |
| test_hub_edit_and_migration_chain | 不适用 | 数据库迁移编号和代写文件，属于 AAEMU 自己的规则 |

## 关联（test_links.py）

| 旧测试 | 结果 | 新测试 |
|---|---|---|
| test_merge_restore | 已改写 | TestMergeAndUndo |
| test_cycle_stale_and_active | 已改写 | TestMergeRefusals |
| test_retire | 已改写 | TestRetireAndUndo |
| test_group_and_cover | 已改写 | TestClaimGroupAndCover |
| test_split_related | 已改写 | TestSplitAndRelated |
| test_stale_undo_and_split_rollback | 已改写 | TestStaleUndoAndSplitRollback |
| test_group_hard_gate | 已改写 | TestGroupRespectsPrerequisites |

## 优先级（test_priority.py）

| 旧测试 | 结果 | 新测试或原因 |
|---|---|---|
| test_missing_table_degrades | 已改写 | TestPlanOrder 中没有排过优先级时的顺序。缺表的情况不适用，由迁移保证 |
| test_order_and_revision | 已改写 | TestPlanOrder |
| test_plan_is_atomic | 已改写 | TestPlanIsAtomic |
| test_change_keeps_history_and_clear | 已改写 | TestPlanHistoryAndClear |
| test_lanes | 已改写 | TestLanes |
| test_resume_and_pause | 已改写 | TestPauseAndResume |
| test_grade | 已改写 | TestLevels |
| test_parity_and_brief | 不适用 | 客户端与服务端对账，AAEMU 专用 |
| test_accept_rechecks_current_files | 后续 | 验收时核对文件是否又变了。平台看不到本地文件，等第四阶段的执行器 |

## 旧任务库原型（test_task_store.py、test_task_preview.py）

| 旧测试 | 结果 | 新测试或原因 |
|---|---|---|
| test_cycle | 已改写 | 重复请求 TestIdempotencyKey，自己不能验收 TestDirectClaim，前置完成通知 TestPrerequisiteNotice，卡点后重领 TestOfferAndInbox。部署和契约步骤不适用 |
| test_replay_revision_and_resources | 已改写 | TestIdempotencyKey、TestDirectClaim、TestStaleRevisionAndTransfer |
| test_rollback_on_evidence_error | 已改写 | 出错时全部撤回由 TestStaleUndoAndSplitRollback 和 TestPlanIsAtomic 覆盖 |
| test_concurrent_claims | 已改写 | TestRaceSameTask |
| test_refresh、test_reimport_and_differences、test_historical_protection | 后续 | 导入和比对旧数据，第五阶段导入 AAEMU 时再做 |
| test_freeze_restore | 不适用 | SQLite 文件的冻结和复制，PostgreSQL 用自己的备份 |

## 其他

| 旧测试 | 结果 | 原因 |
|---|---|---|
| test_people.test_ask_and_nick | 后续 | 向人提问放在第三阶段。称呼由 AI 名称代替 |
| test_findings.py 全部 5 项 | 后续 | 跨任务发现改成知识条目 |
| test_basis.py 全部 4 项 | 后续 | 实现依据并入证据和知识条目 |
| test_re_audit.py 全部 5 项 | 不适用 | 反编译对账，AAEMU 专用 |
| test_task_sources.py 全部 2 项 | 不适用 | 从 AAEMU 文档读取任务 |
| test_sync_started.py 全部 5 项 | 不适用 | 同步 AAEMU 地图制作进度 |
| test_ledger_http.py 全部 2 项 | 不适用 | 旧网页服务的只读和单机访问限制，由登录和来源检查代替 |
| test_serve.py 全部 7 项 | 不适用 | 旧网页服务的文件接口和增量格式。实时更新由新的端到端测试覆盖 |
| test_pipeline.cjs、test_tasks_page.cjs | 不适用 | 旧页面脚本 |

## 与旧系统不同的地方

- 暂停的任务不能领取。旧系统只是不列入可领队列。
- 交付内容要求更少。旧系统六项全部必填；现在进展要写已完成，交接再加下一步，卡点要写卡在哪里，交付要写已完成并附至少一条证据。
- 解除前置关系时，AI 需要管理权限，防止绕过前置。
- AI 只能补录空缺的验收条件，不能改写已有的。
- 调整优先级、暂停和收回占用需要管理权限。
- 占用有到期时间。旧系统没有。
- 被拒绝的领取不写进记录。旧系统会记。

## 新增的测试

隔离与权限（TestProjectsAreIsolated、TestRowLevelSecurity、TestScopesAndRoles、TestRevocationIsImmediate）、占用到期（TestLeaseExpiry、TestLeaseAutoRelease）、资源类型（TestTypedResources）、数据库兜底（TestDatabaseBackstop）、撤回分配（TestCancelOffer）、退回和重新打开（TestReturnAndReopen）。
