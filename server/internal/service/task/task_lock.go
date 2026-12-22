package task

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/projectdb"
	"gandi.icu/agent-desk/utility/apperror"
)

type AdjustLocksInput struct {
	Target
	ClaimID string   `json:"claimId"`
	Add     []string `json:"add"`
	Drop    []string `json:"drop"`
}

// AdjustLocks 在手任务增加或提前释放资源，不用交接。
func (s *Service) AdjustLocks(ctx context.Context, projectID int64, in AdjustLocksInput) (*Result, error) {
	c := call{action: "adjust_locks", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		task, claim, err := u.own(ctx, in.Target, in.ClaimID)
		if err != nil {
			return nil, err
		}
		add, err := u.rules.parse(in.Add)
		if err != nil {
			return nil, err
		}
		// 释放时不需要再声明是整个目录。
		drop := make([]resource, 0, len(in.Drop))
		for _, raw := range in.Drop {
			r, err := lockRules{}.parseResource("!" + strings.TrimPrefix(strings.TrimSpace(raw), "!"))
			if err != nil {
				return nil, err
			}
			drop = append(drop, r)
		}
		if len(add)+len(drop) == 0 {
			return nil, apperror.InvalidInput("请填写要增加或释放的资源")
		}
		held, err := u.held(ctx, claim.Id)
		if err != nil {
			return nil, err
		}
		for _, r := range drop {
			if !slices.Contains(held, r) {
				return nil, apperror.InvalidInput("%s 不在当前占用范围", r.String())
			}
		}
		add = slices.DeleteFunc(add, func(r resource) bool { return slices.Contains(held, r) && !slices.Contains(drop, r) })
		if u.actor.IsAgent() && len(held)-len(drop)+len(add) < 1 {
			return nil, apperror.RuleViolation("至少保留一项资源，整项停手请用交接")
		}
		if err = u.ensureFree(ctx, add, claim.Id); err != nil {
			return nil, err
		}
		locks := dao.ResourceLock.Columns()
		for _, r := range drop {
			if _, err = dao.ResourceLock.Ctx(ctx).Where(locks.ProjectId, u.project.Id).Where(locks.ClaimId, claim.Id).
				Where(locks.Kind, r.kind).Where(locks.ResKey, r.key).WhereNull(locks.ReleasedAt).
				Data(do.ResourceLock{ReleasedAt: u.now}).Update(); err != nil {
				return nil, gerror.Wrap(err, "release resource")
			}
		}
		if err = u.lockResources(ctx, claim.Id, add, nil); err != nil {
			return nil, err
		}
		var parts []string
		if len(add) > 0 {
			parts = append(parts, "增加 "+describe(add))
		}
		if len(drop) > 0 {
			parts = append(parts, "释放 "+describe(drop))
		}
		if _, err = u.save(ctx, task, do.Task{}, "adjust_locks", strings.Join(parts, "，"), nil); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

type ForceReleaseInput struct {
	Target
	Reason string `json:"reason"`
}

// ForceRelease 由管理者收回失联执行者的领取，原领取编号作废。
func (s *Service) ForceRelease(ctx context.Context, projectID int64, in ForceReleaseInput) (*Result, error) {
	c := call{action: "force_release", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeManage, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("收回的原因", in.Reason, 1000)
		if err != nil {
			return nil, err
		}
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		claim, err := u.activeClaim(ctx, task)
		if err != nil {
			return nil, err
		}
		if claim == nil {
			return nil, apperror.RuleViolation("%s 现在没有人占用", task.Key)
		}
		if err = u.releaseClaim(ctx, task, claim, "force_release", reason); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

func (u *unit) releaseClaim(ctx context.Context, task *entity.Task, claim *entity.Claim, action, reason string) error {
	if err := u.closeClaim(ctx, claim, action); err != nil {
		return err
	}
	seq, err := u.save(ctx, task, do.Task{Stage: stageStopped}, action, reason, nil)
	if err != nil {
		return err
	}
	return u.notify(ctx, seq, "领取已被收回："+task.Title, claim.Holder, claim.OfferedBy)
}

// RenewLease 让持有者续期，不改修订号也不写事件。不是持有者时什么也不做。
func (s *Service) RenewLease(ctx context.Context, projectID int64, key string) error {
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil || !actor.Can(access.ScopeWork) {
		return err
	}
	return projectdb.Write(ctx, projectID, func(ctx context.Context, project *entity.Project) error {
		u := &unit{actor: actor, project: project, now: nowTime()}
		task, err := u.find(ctx, key)
		if err != nil {
			return err
		}
		claim, err := u.activeClaim(ctx, task)
		if err != nil || claim == nil || claim.Holder != actor.Ref {
			return err
		}
		return u.renew(ctx, claim)
	})
}

// SweepLeases 处理到期的领取：先提醒一次；project 设置了自动释放时，再过设定时间后收回。
func (s *Service) SweepLeases(ctx context.Context) error {
	rows, err := g.DB().GetAll(ctx, `SELECT id FROM project WHERE NOT is_archived ORDER BY id`)
	if err != nil {
		return gerror.Wrap(err, "list projects")
	}
	for _, row := range rows {
		if err = s.sweepProject(ctx, row["id"].Int64()); err != nil {
			g.Log().Errorf(ctx, "sweep project %d: %+v", row["id"].Int64(), err)
		}
	}
	return nil
}

func (s *Service) sweepProject(ctx context.Context, projectID int64) error {
	due := false
	// 先只读判断，没有到期的就不去排队等写锁。
	if err := projectdb.Read(ctx, func(ctx context.Context) error {
		count, err := g.DB().GetValue(ctx, `SELECT count(*) FROM claim WHERE project_id = ? AND ended_at IS NULL AND lease_until < now()`, projectID)
		due = count.Int() > 0
		return gerror.Wrap(err, "count expired leases")
	}, projectID); err != nil || !due {
		return err
	}
	return projectdb.Write(ctx, projectID, func(ctx context.Context, project *entity.Project) error {
		var (
			claims  []entity.Claim
			columns = dao.Claim.Columns()
			u       = &unit{actor: access.Actor{Ref: systemRef, Kind: "system", Name: "系统"}, project: project, now: nowTime()}
			before  = project.EventSeq
		)
		if err := dao.Claim.Ctx(ctx).Where(columns.ProjectId, projectID).WhereNull(columns.EndedAt).
			WhereLT(columns.LeaseUntil, u.now).OrderAsc(columns.CreatedAt).Scan(&claims); err != nil {
			return gerror.Wrap(err, "load expired claims")
		}
		for i := range claims {
			if err := u.expire(ctx, &claims[i]); err != nil {
				return err
			}
		}
		if project.EventSeq == before {
			return nil
		}
		return u.publish(ctx)
	})
}

func (u *unit) expire(ctx context.Context, claim *entity.Claim) error {
	var task *entity.Task
	if err := dao.Task.Ctx(ctx).Where(dao.Task.Columns().Id, claim.TaskId).Scan(&task); err != nil {
		return gerror.Wrap(err, "load task of expired claim")
	}
	if grace := u.project.ReleaseAfterMinutes; grace > 0 && claim.RemindedAt != nil &&
		claim.LeaseUntil.Add(time.Duration(grace)*time.Minute).Before(u.now) {
		return u.releaseClaim(ctx, task, claim, "lease_released", "到期后一直没有更新，按 project 设置自动收回")
	}
	if claim.RemindedAt != nil {
		return nil
	}
	if _, err := dao.Claim.Ctx(ctx).Where(dao.Claim.Columns().Id, claim.Id).Data(do.Claim{RemindedAt: u.now}).Update(); err != nil {
		return gerror.Wrap(err, "mark reminder")
	}
	seq, err := u.event(ctx, task, "lease_expired", "占用已到期，等待续期、交接或由管理者收回", nil)
	if err != nil {
		return err
	}
	owners, err := g.DB().GetAll(ctx, `SELECT 'user:' || user_id ref FROM member WHERE project_id = ? AND role = 'owner'`, u.project.Id)
	if err != nil {
		return gerror.Wrap(err, "load owners")
	}
	recipients := []string{claim.Holder}
	for _, owner := range owners {
		recipients = append(recipients, owner["ref"].String())
	}
	return u.notify(ctx, seq, "占用已到期："+task.Title, recipients...)
}

// CleanReplays 删除 30 天前的幂等记录。更晚的重试会因修订号过期而被拒绝。
func (s *Service) CleanReplays(ctx context.Context) error {
	rows, err := g.DB().GetAll(ctx, `SELECT id FROM project ORDER BY id`)
	if err != nil {
		return gerror.Wrap(err, "list projects")
	}
	for _, row := range rows {
		id := row["id"].Int64()
		if err = projectdb.Write(ctx, id, func(ctx context.Context, _ *entity.Project) error {
			_, err := g.DB().Exec(ctx, `DELETE FROM idempotency WHERE project_id = ? AND created_at < now() - interval '30 days'`, id)
			return gerror.Wrap(err, "clean idempotency records")
		}); err != nil {
			return err
		}
	}
	return nil
}
