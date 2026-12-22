package task

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/utility/apperror"
)

// edge 是一条关联，From 依赖、关联或从属于 To。
type edge struct {
	Kind string `json:"kind"`
	From int64  `json:"from"`
	To   int64  `json:"to"`
}

func (u *unit) insertEdge(ctx context.Context, e edge) error {
	_, err := dao.TaskLink.Ctx(ctx).Data(do.TaskLink{
		ProjectId: u.project.Id, TaskId: e.From, TargetId: e.To, Kind: e.Kind, CreatedAt: u.now,
	}).InsertIgnore()
	return gerror.Wrap(err, "store link")
}

func (u *unit) deleteEdge(ctx context.Context, e edge) (int64, error) {
	columns := dao.TaskLink.Columns()
	result, err := dao.TaskLink.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.TaskId, e.From).
		Where(columns.TargetId, e.To).Where(columns.Kind, e.Kind).Delete()
	if err != nil {
		return 0, gerror.Wrap(err, "delete link")
	}
	count, err := result.RowsAffected()
	return count, gerror.Wrap(err, "count deleted links")
}

// link 增加一条关联并防止循环前置。
func (u *unit) link(ctx context.Context, task *entity.Task, otherKey, kind string) error {
	other, err := u.find(ctx, otherKey)
	if err != nil {
		return err
	}
	if other.Id == task.Id {
		return apperror.InvalidInput("%s 不能关联自己", task.Key)
	}
	if hidden(other) {
		return apperror.RuleViolation("%s 已合并或废止，不能关联", other.Key)
	}
	if err = u.insertEdge(ctx, edge{kind, task.Id, other.Id}); err != nil {
		return err
	}
	if kind == linkRequires {
		return u.ensureAcyclic(ctx)
	}
	return nil
}

func (u *unit) ensureAcyclic(ctx context.Context) error {
	loop, err := g.DB().GetValue(ctx, `WITH RECURSIVE reach(a, b) AS (
		SELECT task_id, target_id FROM task_link WHERE project_id = ? AND kind = 'requires'
		UNION SELECT r.a, l.target_id FROM reach r JOIN task_link l ON l.project_id = ? AND l.kind = 'requires' AND l.task_id = r.b)
		SELECT t.key FROM reach JOIN task t ON t.id = a WHERE a = b LIMIT 1`, u.project.Id, u.project.Id)
	if err != nil {
		return gerror.Wrap(err, "check prerequisite cycle")
	}
	if !loop.IsEmpty() {
		return apperror.RuleViolation("会形成循环前置，涉及 %s", loop.String())
	}
	return nil
}

// edges 读取与这些任务有关的全部关联，顺序固定，可直接比较。
func (u *unit) edges(ctx context.Context, ids []int64) ([]edge, error) {
	var rows []entity.TaskLink
	columns := dao.TaskLink.Columns()
	if err := dao.TaskLink.Ctx(ctx).Where(columns.ProjectId, u.project.Id).
		Where("task_id IN (?) OR target_id IN (?)", ids, ids).
		OrderAsc(columns.Kind).OrderAsc(columns.TaskId).OrderAsc(columns.TargetId).Scan(&rows); err != nil {
		return nil, gerror.Wrap(err, "load links")
	}
	out := make([]edge, len(rows))
	for i, row := range rows {
		out[i] = edge{row.Kind, row.TaskId, row.TargetId}
	}
	return out, nil
}

func (u *unit) replaceEdges(ctx context.Context, before, after []edge) error {
	for _, e := range before {
		if !slices.Contains(after, e) {
			if _, err := u.deleteEdge(ctx, e); err != nil {
				return err
			}
		}
	}
	for _, e := range after {
		if !slices.Contains(before, e) {
			if err := u.insertEdge(ctx, e); err != nil {
				return err
			}
		}
	}
	return u.ensureAcyclic(ctx)
}
