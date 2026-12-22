package task

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/projectdb"
	"gandi.icu/agent-desk/utility/apperror"
)

type InboxItem struct {
	Seq       int64  `json:"seq"`
	TaskKey   string `json:"taskKey"`
	Message   string `json:"message"`
	Detail    string `json:"detail"`
	ActorName string `json:"actorName"`
	CreatedAt string `json:"createdAt"`
}

// ListInbox 返回自己的未读通知。
func (s *Service) ListInbox(ctx context.Context, projectID int64) (out []InboxItem, err error) {
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return nil, err
	}
	out = []InboxItem{}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		rows, err := g.DB().GetAll(ctx, `SELECT n.event_seq seq, coalesce(t.key, '') task_key, n.message, e.detail,
			coalesce(a.name, u.name, '系统') actor_name, to_char(n.created_at AT TIME ZONE 'UTC', `+isoFormat+`) created_at
			FROM notification n JOIN event e ON e.project_id = n.project_id AND e.seq = n.event_seq
			LEFT JOIN task t ON t.project_id = e.project_id AND t.id = e.task_id
			LEFT JOIN agent a ON e.actor = 'agent:' || a.id LEFT JOIN app_user u ON e.actor = 'user:' || u.id
			WHERE n.project_id = ? AND n.recipient = ? AND n.read_at IS NULL ORDER BY n.event_seq LIMIT 100`, projectID, actor.Ref)
		if err != nil {
			return gerror.Wrap(err, "list inbox")
		}
		return gerror.Wrap(rows.Structs(&out), "decode inbox")
	}, projectID)
	return out, err
}

// AckInbox 把自己的通知标为已读。upTo 之前（含）的全部标记，重复调用无害。
func (s *Service) AckInbox(ctx context.Context, projectID, seq int64, upTo bool) (count int, err error) {
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return 0, err
	}
	err = projectdb.Write(ctx, projectID, func(ctx context.Context, _ *entity.Project) error {
		owned, err := g.DB().GetValue(ctx, `SELECT count(*) FROM notification WHERE project_id = ? AND recipient = ? AND event_seq = ?`,
			projectID, actor.Ref, seq)
		if err != nil {
			return gerror.Wrap(err, "check notification")
		}
		if owned.Int() == 0 {
			return apperror.NotFound("你没有这条通知")
		}
		comparison := "="
		if upTo {
			comparison = "<="
		}
		result, err := g.DB().Exec(ctx, `UPDATE notification SET read_at = now() WHERE project_id = ? AND recipient = ?
			AND read_at IS NULL AND event_seq `+comparison+` ?`, projectID, actor.Ref, seq)
		if err != nil {
			return gerror.Wrap(err, "acknowledge notification")
		}
		affected, err := result.RowsAffected()
		count = int(affected)
		return gerror.Wrap(err, "count acknowledged")
	})
	return count, err
}
