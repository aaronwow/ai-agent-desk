package task

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/google/uuid"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

// 本文件是领取与锁的存取，只在持有 project 行锁的事务里调用。

func (u *unit) lease() *gtime.Time {
	return u.now.Add(time.Duration(u.project.LeaseMinutes) * time.Minute)
}

func (u *unit) activeClaim(ctx context.Context, task *entity.Task) (*entity.Claim, error) {
	var claim *entity.Claim
	columns := dao.Claim.Columns()
	err := dao.Claim.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.TaskId, task.Id).
		WhereNull(columns.EndedAt).Scan(&claim)
	return claim, gerror.Wrap(err, "load active claim")
}

func (u *unit) held(ctx context.Context, claimID string) ([]resource, error) {
	var rows []entity.ResourceLock
	columns := dao.ResourceLock.Columns()
	if err := dao.ResourceLock.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.ClaimId, claimID).
		WhereNull(columns.ReleasedAt).OrderAsc(columns.Kind).OrderAsc(columns.ResKey).Scan(&rows); err != nil {
		return nil, gerror.Wrap(err, "load held resources")
	}
	out := make([]resource, len(rows))
	for i, row := range rows {
		out[i] = resource{kind: row.Kind, key: row.ResKey}
	}
	return out, nil
}

type heldLock struct {
	ClaimId string
	TaskKey string
	Holder  string
	Kind    string
	ResKey  string
}

func activeLocks(ctx context.Context, projectID int64) ([]heldLock, error) {
	rows, err := g.DB().GetAll(ctx, `SELECT c.id::text claim_id, t.key task_key, c.holder, l.kind, l.res_key
		FROM resource_lock l JOIN claim c ON c.project_id = l.project_id AND c.id = l.claim_id AND c.ended_at IS NULL
		JOIN task t ON t.project_id = c.project_id AND t.id = c.task_id
		WHERE l.project_id = ? AND l.released_at IS NULL ORDER BY t.key, l.kind, l.res_key`, projectID)
	if err != nil {
		return nil, gerror.Wrap(err, "load active locks")
	}
	var out []heldLock
	return out, gerror.Wrap(rows.Structs(&out), "decode active locks")
}

// ensureFree 拒绝与别的领取冲突的资源，并说明被谁占着。
func (u *unit) ensureFree(ctx context.Context, wanted []resource, exceptClaim string) error {
	locks, err := activeLocks(ctx, u.project.Id)
	if err != nil {
		return err
	}
	for _, lock := range locks {
		if lock.ClaimId == exceptClaim {
			continue
		}
		other := resource{kind: lock.Kind, key: lock.ResKey}
		for _, want := range wanted {
			if u.rules.conflicts(want, other) {
				names, err := access.Names(ctx, []string{lock.Holder})
				if err != nil {
					return err
				}
				return apperror.Conflict("资源已被占用 %s，占用者 %s（任务 %s）", other.String(), names[lock.Holder], lock.TaskKey)
			}
		}
	}
	return nil
}

func (u *unit) lockResources(ctx context.Context, claimID string, resources []resource, overlaps func(resource) bool) error {
	if len(resources) == 0 {
		return nil
	}
	rows := make([]do.ResourceLock, len(resources))
	for i, r := range resources {
		rows[i] = do.ResourceLock{
			ProjectId: u.project.Id, ClaimId: claimID, Kind: r.kind, ResKey: r.key,
			IsShared: u.rules.isShared(r) || (overlaps != nil && overlaps(r)), CreatedAt: u.now,
		}
	}
	_, err := dao.ResourceLock.Ctx(ctx).Data(rows).Insert()
	return gerror.Wrap(err, "store resource locks")
}

// openClaim 建立新一批领取。offeredBy 不为空时是定向分配，等对方领取。
func (u *unit) openClaim(
	ctx context.Context, task *entity.Task, holder, offeredBy string, resources []resource, overlaps func(resource) bool,
) (string, error) {
	record := do.Claim{
		Id: uuid.NewString(), ProjectId: u.project.Id, TaskId: task.Id, Batch: task.Batch + 1,
		Holder: holder, LeaseUntil: u.lease(), CreatedAt: u.now,
	}
	if offeredBy == "" {
		record.StartedAt = u.now
	} else {
		record.OfferedBy = offeredBy
	}
	if _, err := dao.Claim.Ctx(ctx).Data(record).Insert(); err != nil {
		return "", gerror.Wrap(err, "store claim")
	}
	id := record.Id.(string)
	return id, u.lockResources(ctx, id, resources, overlaps)
}

// closeClaim 结束领取并释放资源，记录保留。领取编号从此作废。
func (u *unit) closeClaim(ctx context.Context, claim *entity.Claim, reason string) error {
	columns := dao.Claim.Columns()
	if _, err := dao.Claim.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.Id, claim.Id).
		Data(do.Claim{EndedAt: u.now, EndReason: reason}).Update(); err != nil {
		return gerror.Wrap(err, "close claim")
	}
	locks := dao.ResourceLock.Columns()
	_, err := dao.ResourceLock.Ctx(ctx).Where(locks.ProjectId, u.project.Id).Where(locks.ClaimId, claim.Id).
		WhereNull(locks.ReleasedAt).Data(do.ResourceLock{ReleasedAt: u.now}).Update()
	return gerror.Wrap(err, "release resources")
}

// own 核对调用方仍持有这次领取，并顺带续期。旧领取编号、别人的编号一律拒绝。
func (u *unit) own(ctx context.Context, target Target, claimID string) (*entity.Task, *entity.Claim, error) {
	task, err := u.find(ctx, target.Key)
	if err != nil {
		return nil, nil, err
	}
	claim, err := u.activeClaim(ctx, task)
	if err != nil {
		return nil, nil, err
	}
	if claim == nil || !strings.EqualFold(claim.Id, strings.TrimSpace(claimID)) || claim.Holder != u.actor.Ref {
		return nil, nil, apperror.Conflict("领取编号已作废，你现在没有 %s 的写入权。请先看最新状态，需要时重新领取", task.Key)
	}
	if task.Stage != stageRunning {
		return nil, nil, apperror.RuleViolation("%s 已分配但还没有领取，请先领取", task.Key)
	}
	if task, err = u.load(ctx, target); err != nil {
		return nil, nil, err
	}
	return task, claim, u.renew(ctx, claim)
}

func (u *unit) renew(ctx context.Context, claim *entity.Claim) error {
	columns := dao.Claim.Columns()
	_, err := dao.Claim.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.Id, claim.Id).
		Data(do.Claim{LeaseUntil: u.lease()}).Update()
	if err == nil {
		// DO 的时间字段不能写空值，单独清掉提醒标记。
		_, err = g.DB().Exec(ctx, `UPDATE claim SET reminded_at = NULL WHERE project_id = ? AND id = ? AND reminded_at IS NOT NULL`,
			u.project.Id, claim.Id)
	}
	return gerror.Wrap(err, "renew lease")
}

func (u *unit) clearDue(ctx context.Context, task *entity.Task) error {
	_, err := g.DB().Exec(ctx, `UPDATE task SET due_on = NULL WHERE project_id = ? AND id = ?`, u.project.Id, task.Id)
	return gerror.Wrap(err, "clear due date")
}
