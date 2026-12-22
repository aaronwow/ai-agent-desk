// Package projectdb 是读写 project 数据的唯一入口：声明行级安全范围，并让同一 project 的写入排队。
package projectdb

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/utility/apperror"
)

// EventChannel 是 PostgreSQL 通知频道，内容为 project 编号。
const EventChannel = "agentdesk_event"

func scope(ctx context.Context, projectIDs []int64) error {
	ids := make([]string, len(projectIDs))
	for i, id := range projectIDs {
		ids[i] = strconv.FormatInt(id, 10)
	}
	_, err := g.DB().Exec(ctx, `SELECT set_config('app.project_ids', ?, true)`, strings.Join(ids, ","))
	return gerror.Wrap(err, "set project scope")
}

// Read 在一个只读快照里执行，返回的任务与事件序号彼此一致。
func Read(ctx context.Context, fn func(ctx context.Context) error, projectIDs ...int64) error {
	options := gdb.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	return g.DB().TransactionWithOptions(ctx, options, func(ctx context.Context, _ gdb.TX) error {
		if err := scope(ctx, projectIDs); err != nil {
			return err
		}
		return fn(ctx)
	})
}

// Write 先锁 project 行，再执行。领取判断、资源冲突和事件序号因此都按提交顺序进行，
// 锁序固定为 project 在前，其余行在后。
func Write(ctx context.Context, projectID int64, fn func(ctx context.Context, project *entity.Project) error) error {
	return g.DB().Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		if err := scope(ctx, []int64{projectID}); err != nil {
			return err
		}
		var project *entity.Project
		if err := dao.Project.Ctx(ctx).Where(dao.Project.Columns().Id, projectID).LockUpdate().Scan(&project); err != nil {
			return gerror.Wrap(err, "lock project")
		}
		if project == nil {
			return apperror.NotFound("project 不存在或你不是成员")
		}
		return fn(ctx, project)
	})
}
