package task

import (
	"context"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

type ClaimInput struct {
	Target
	Resources []string `json:"resources"`
}

// free 判断任务可以开始新一批：没人在做、没完成、没暂停，硬前置都已完成。
func (u *unit) free(ctx context.Context, task *entity.Task) error {
	if !slices.Contains([]string{stageIdle, stageStopped, stageBlocked}, task.Stage) || task.Status == statusDone {
		return apperror.Conflict("%s 不可领取，当前%s", task.Key, stageLabel(task.Stage))
	}
	if task.Status == statusPaused {
		return apperror.RuleViolation("%s 已暂停，需先恢复", task.Key)
	}
	return u.prerequisitesDone(ctx, task)
}

func (u *unit) prerequisitesDone(ctx context.Context, task *entity.Task) error {
	rows, err := g.DB().GetAll(ctx, `SELECT t.key FROM task_link l JOIN task t ON t.project_id = l.project_id AND t.id = l.target_id
		WHERE l.project_id = ? AND l.task_id = ? AND l.kind = 'requires' AND t.status <> 'done' ORDER BY t.key`, u.project.Id, task.Id)
	if err != nil {
		return gerror.Wrap(err, "load prerequisites")
	}
	if len(rows) == 0 {
		return nil
	}
	keys := make([]string, len(rows))
	for i, row := range rows {
		keys[i] = row["key"].String()
	}
	return apperror.RuleViolation("%s 的前置任务未完成：%s", task.Key, strings.Join(keys, "、"))
}

// resources 解析要占用的资源。AI 必须写明，真人可以不写。
func (u *unit) resources(raw []string) ([]resource, error) {
	parsed, err := u.rules.parse(raw)
	if err != nil {
		return nil, err
	}
	if len(parsed) == 0 && u.actor.IsAgent() {
		return nil, apperror.InvalidInput("请写明要占用的资源，例如 file:src/a.go。只查资料、不改东西时写 task:任务编号")
	}
	return parsed, nil
}

func describe(resources []resource) string {
	names := make([]string, 0, len(resources))
	for i, r := range resources {
		if i == 8 {
			names = append(names, "等")
			break
		}
		names = append(names, r.String())
	}
	return strings.Join(names, " ")
}

// ClaimTask 领取任务并占用资源。别人定向分配给自己的任务沿用已分配的资源。
func (s *Service) ClaimTask(ctx context.Context, projectID int64, in ClaimInput) (*Result, error) {
	c := call{action: "claim", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		if task.Stage == stageOffered {
			return u.acceptOffer(ctx, task, in.Resources)
		}
		if err = u.free(ctx, task); err != nil {
			return nil, err
		}
		wanted, err := u.resources(in.Resources)
		if err != nil {
			return nil, err
		}
		if err = u.ensureFree(ctx, wanted, ""); err != nil {
			return nil, err
		}
		if _, err = u.openClaim(ctx, task, u.actor.Ref, "", wanted, nil); err != nil {
			return nil, err
		}
		if _, err = u.save(ctx, task, do.Task{
			Stage: stageRunning, Status: statusDoing, Holder: u.actor.Ref, Batch: task.Batch + 1,
		}, "claim", describe(wanted), nil); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

func (u *unit) acceptOffer(ctx context.Context, task *entity.Task, extra []string) (*Result, error) {
	claim, err := u.activeClaim(ctx, task)
	if err != nil {
		return nil, err
	}
	if claim == nil || claim.Holder != u.actor.Ref {
		return nil, apperror.Conflict("%s 已分配给别人", task.Key)
	}
	if len(extra) > 0 {
		return nil, apperror.InvalidInput("分配时已定好占用范围，领取时不要再填。领取后可以调整")
	}
	if err = u.prerequisitesDone(ctx, task); err != nil {
		return nil, err
	}
	columns := dao.Claim.Columns()
	if _, err = dao.Claim.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.Id, claim.Id).
		Data(do.Claim{StartedAt: u.now, LeaseUntil: u.lease()}).Update(); err != nil {
		return nil, gerror.Wrap(err, "start offered claim")
	}
	// 领取即视为已读这条分配通知。
	if _, err = g.DB().Exec(ctx, `UPDATE notification n SET read_at = ? FROM event e WHERE n.project_id = ? AND n.recipient = ?
		AND n.read_at IS NULL AND e.project_id = n.project_id AND e.seq = n.event_seq AND e.action = 'offer' AND e.task_id = ?`,
		u.now, u.project.Id, u.actor.Ref, task.Id); err != nil {
		return nil, gerror.Wrap(err, "read offer notification")
	}
	seq, err := u.save(ctx, task, do.Task{Stage: stageRunning, Status: statusDoing}, "claim", "领取分配给自己的任务", nil)
	if err != nil {
		return nil, err
	}
	if err = u.notify(ctx, seq, task.Key+" 已被领取", claim.OfferedBy); err != nil {
		return nil, err
	}
	return u.result(ctx, task)
}

type OfferInput struct {
	Target
	To        string   `json:"to"`
	Resources []string `json:"resources"`
}

// OfferTask 把任务定向分配给另一个执行者，资源立即保留。
func (s *Service) OfferTask(ctx context.Context, projectID int64, in OfferInput) (*Result, error) {
	c := call{action: "offer", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		if err = u.free(ctx, task); err != nil {
			return nil, err
		}
		name, err := u.worker(ctx, in.To)
		if err != nil {
			return nil, err
		}
		wanted, err := u.resources(in.Resources)
		if err != nil {
			return nil, err
		}
		if err = u.ensureFree(ctx, wanted, ""); err != nil {
			return nil, err
		}
		if _, err = u.openClaim(ctx, task, in.To, u.actor.Ref, wanted, nil); err != nil {
			return nil, err
		}
		seq, err := u.save(ctx, task, do.Task{Stage: stageOffered, Holder: in.To, Batch: task.Batch + 1},
			"offer", "分配给 "+name, nil)
		if err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, "分配给你："+task.Title, in.To); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

// worker 确认对方是本 project 里能干活的人或 AI。
func (u *unit) worker(ctx context.Context, ref string) (string, error) {
	if ref == u.actor.Ref {
		return "", apperror.InvalidInput("分配给自己请直接领取")
	}
	row, err := g.DB().GetOne(ctx, `SELECT name FROM (
		SELECT 'user:' || u.id ref, u.name, m.role, 'work' scopes FROM member m JOIN app_user u ON u.id = m.user_id AND u.is_active
			WHERE m.project_id = ?
		UNION ALL
		SELECT 'agent:' || a.id, a.name, m.role, a.scopes FROM agent a JOIN app_user u ON u.id = a.user_id AND u.is_active
			JOIN member m ON m.project_id = a.project_id AND m.user_id = a.user_id
			WHERE a.project_id = ? AND a.is_active) w
		WHERE ref = ? AND role <> 'viewer' AND 'work' = ANY (string_to_array(scopes, ','))`, u.project.Id, u.project.Id, ref)
	if err != nil {
		return "", gerror.Wrap(err, "load assignee")
	}
	if row.IsEmpty() {
		return "", apperror.InvalidInput("%s 不是本 project 里可以接任务的成员", ref)
	}
	return row["name"].String(), nil
}

type CancelOfferInput struct {
	Target
	Reason string `json:"reason"`
}

// CancelOffer 撤回还没被领取的分配，只有分配人或管理者可以。
func (s *Service) CancelOffer(ctx context.Context, projectID int64, in CancelOfferInput) (*Result, error) {
	c := call{action: "cancel_offer", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		claim, err := u.activeClaim(ctx, task)
		if err != nil {
			return nil, err
		}
		if task.Stage != stageOffered || claim == nil {
			return nil, apperror.RuleViolation("%s 没有等待领取的分配", task.Key)
		}
		if claim.OfferedBy != u.actor.Ref && !u.actor.Can(access.ScopeManage) {
			return nil, apperror.Forbidden("只有分配人或管理者能撤回")
		}
		if err = u.closeClaim(ctx, claim, "cancelled"); err != nil {
			return nil, err
		}
		seq, err := u.save(ctx, task, do.Task{Stage: stageStopped}, "cancel_offer", strings.TrimSpace(in.Reason), nil)
		if err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, "已撤回分配："+task.Title, claim.Holder); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

type GroupMember struct {
	Revision  int      `json:"revision"`
	Resources []string `json:"resources"`
}

type ClaimGroupInput struct {
	Target
	Resources []string               `json:"resources"`
	Others    map[string]GroupMember `json:"others"`
	Reason    string                 `json:"reason"`
}

// ClaimGroup 一次领取几个要一起改的任务，要么全部成功，要么全部不动。组内资源可以重叠，各任务分别交付。
func (s *Service) ClaimGroup(ctx context.Context, projectID int64, in ClaimGroupInput) (*Result, error) {
	c := call{action: "claim_group", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("联合领取的理由", in.Reason, 500)
		if err != nil {
			return nil, err
		}
		if len(in.Others) == 0 || len(in.Others) > 20 {
			return nil, apperror.InvalidInput("请填写 1 至 20 个一起领取的任务")
		}
		type member struct {
			task   *entity.Task
			wanted []resource
		}
		var (
			members []member
			keys    []string
			seen    = map[int64]bool{}
		)
		add := func(target Target, raw []string) error {
			task, err := u.load(ctx, target)
			if err != nil {
				return err
			}
			if seen[task.Id] {
				return apperror.InvalidInput("任务重复 %s", task.Key)
			}
			seen[task.Id] = true
			if err = u.free(ctx, task); err != nil {
				return err
			}
			wanted, err := u.resources(raw)
			if err != nil {
				return err
			}
			members, keys = append(members, member{task, wanted}), append(keys, task.Key)
			// 先全部对照组外的占用，再写入任何一项。
			return u.ensureFree(ctx, wanted, "")
		}
		if err = add(in.Target, in.Resources); err != nil {
			return nil, err
		}
		others := make([]string, 0, len(in.Others))
		for key := range in.Others {
			others = append(others, key)
		}
		slices.Sort(others)
		for _, key := range others {
			if err = add(Target{Key: key, Revision: in.Others[key].Revision}, in.Others[key].Resources); err != nil {
				return nil, err
			}
		}
		var (
			taken   []resource
			detail  = "联合领取 " + strings.Join(keys, "、") + "：" + reason
			results []*Result
		)
		for _, m := range members {
			overlaps := func(r resource) bool { return slices.Contains(taken, r) }
			if _, err = u.openClaim(ctx, m.task, u.actor.Ref, "", m.wanted, overlaps); err != nil {
				return nil, err
			}
			taken = append(taken, m.wanted...)
			if _, err = u.save(ctx, m.task, do.Task{
				Stage: stageRunning, Status: statusDoing, Holder: u.actor.Ref, Batch: m.task.Batch + 1,
			}, "claim", detail, nil); err != nil {
				return nil, err
			}
			result, err := u.result(ctx, m.task)
			if err != nil {
				return nil, err
			}
			results = append(results, result)
		}
		results[0].Group = results[1:]
		return results[0], nil
	})
}
