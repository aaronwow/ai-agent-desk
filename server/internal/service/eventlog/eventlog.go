// Package eventlog 追加 project 事件。调用方必须处于 projectdb.Write 内，序号才连续且与提交顺序一致。
package eventlog

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/projectdb"
)

type Entry struct {
	Task   *entity.Task
	Action string
	Detail string
	Data   any
}

// Append 写入一条事件并返回序号。project.EventSeq 随之前进，提交前须调用 Publish。
func Append(ctx context.Context, project *entity.Project, actor access.Actor, entry Entry) (int64, error) {
	if entry.Data == nil {
		entry.Data = struct{}{}
	}
	raw, err := json.Marshal(entry.Data)
	if err != nil {
		return 0, gerror.Wrap(err, "encode event")
	}
	project.EventSeq++
	record := do.Event{
		ProjectId: project.Id, Seq: project.EventSeq, Action: entry.Action, Actor: actor.Ref,
		Detail: entry.Detail, Data: string(raw), CreatedAt: gtime.Now(),
	}
	if actor.IsAgent() {
		record.OnBehalfOf = actor.UserID
	}
	if entry.Task != nil {
		record.TaskId, record.Batch, record.Revision = entry.Task.Id, entry.Task.Batch, entry.Task.Revision
	}
	_, err = dao.Event.Ctx(ctx).Data(record).Insert()
	return project.EventSeq, gerror.Wrap(err, "append event")
}

// Publish 保存事件序号并通知页面。通知随事务提交才发出，回滚时不会发。
func Publish(ctx context.Context, project *entity.Project) error {
	if _, err := dao.Project.Ctx(ctx).Where(dao.Project.Columns().Id, project.Id).
		Data(do.Project{EventSeq: project.EventSeq, TaskSeq: project.TaskSeq}).Update(); err != nil {
		return gerror.Wrap(err, "save event sequence")
	}
	_, err := g.DB().Exec(ctx, `SELECT pg_notify(?, ?)`, projectdb.EventChannel, fmt.Sprint(project.Id))
	return gerror.Wrap(err, "notify event")
}
