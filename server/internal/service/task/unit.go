package task

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/eventlog"
	"gandi.icu/agent-desk/internal/service/projectdb"
	"gandi.icu/agent-desk/utility/apperror"
)

// Result 是每个写操作的返回，AI 用其中的 revision 和 claimId 继续下一步。
type Result struct {
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Status     string   `json:"status"`
	Stage      string   `json:"stage"`
	Revision   int      `json:"revision"`
	Batch      int      `json:"batch"`
	ClaimID    string   `json:"claimId,omitempty"`
	LeaseUntil string   `json:"leaseUntil,omitempty"`
	Resources  []string `json:"resources,omitempty"`
	Seq        int64    `json:"seq"`
	// Group 是联合领取的其他任务，Created 是拆分出的子任务。
	Group   []*Result `json:"group,omitempty"`
	Created []string  `json:"created,omitempty"`
	// Replayed 表示这是同一请求的重复提交，没有再次执行。
	Replayed bool `json:"replayed,omitempty"`
}

// Target 指明要改的任务和调用方所依据的版本。
type Target struct {
	Key       string `json:"key"`
	Revision  int    `json:"revision"`
	RequestID string `json:"-"`
}

type call struct {
	action    string
	requestID string
	args      any
	// implicit 为真时，没有幂等键也按内容识别重复提交。带修订号的操作内容相同即为重试。
	implicit bool
}

// unit 是一次写入。
type unit struct {
	actor   access.Actor
	project *entity.Project
	rules   lockRules
	now     *gtime.Time
}

var (
	requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,90}$`)
	keyPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,39}$`)
)

func digest(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", gerror.Wrap(err, "encode request")
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) write(
	ctx context.Context, projectID int64, scope string, c call,
	fn func(ctx context.Context, u *unit) (*Result, error),
) (result *Result, err error) {
	actor, err := access.Authorize(ctx, projectID, scope)
	if err != nil {
		return nil, err
	}
	requestDigest, err := digest([]any{c.action, c.args})
	if err != nil {
		return nil, err
	}
	requestKey := c.requestID
	if requestKey == "" && c.implicit {
		requestKey = "auto:" + requestDigest
	} else if requestKey != "" && !requestIDPattern.MatchString(requestKey) {
		return nil, apperror.InvalidInput("幂等键只能用 1 至 90 位英文、数字和 _ . : -")
	}
	err = projectdb.Write(ctx, projectID, func(ctx context.Context, project *entity.Project) error {
		if project.IsArchived {
			return apperror.RuleViolation("project 已归档，不能修改")
		}
		columns := dao.Idempotency.Columns()
		if requestKey != "" {
			var old *entity.Idempotency
			if err := dao.Idempotency.Ctx(ctx).Where(do.Idempotency{
				ProjectId: projectID, Actor: actor.Ref, Key: requestKey,
			}).Scan(&old); err != nil {
				return gerror.Wrap(err, "load idempotency record")
			}
			if old != nil {
				if old.RequestDigest != requestDigest {
					return apperror.Conflict("幂等键 %s 已用于另一个请求", requestKey)
				}
				result = &Result{}
				if err := json.Unmarshal([]byte(old.Response), result); err != nil {
					return gerror.Wrap(err, "decode stored response")
				}
				result.Replayed = true
				return nil
			}
		}
		u := &unit{actor: actor, project: project, now: gtime.Now()}
		if err := json.Unmarshal([]byte(project.Settings), &u.rules); err != nil {
			return gerror.Wrap(err, "decode project settings")
		}
		before := project.EventSeq
		var err error
		if result, err = fn(ctx, u); err != nil {
			return err
		}
		if project.EventSeq != before {
			if err = u.publish(ctx); err != nil {
				return err
			}
		}
		if requestKey == "" {
			return nil
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return gerror.Wrap(err, "encode response")
		}
		_, err = dao.Idempotency.Ctx(ctx).Fields(
			columns.ProjectId, columns.Actor, columns.Key, columns.RequestDigest, columns.Response,
		).Data(do.Idempotency{
			ProjectId: projectID, Actor: actor.Ref, Key: requestKey, RequestDigest: requestDigest, Response: string(raw),
		}).Insert()
		return gerror.Wrap(err, "store idempotency record")
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (u *unit) publish(ctx context.Context) error { return eventlog.Publish(ctx, u.project) }

func (u *unit) find(ctx context.Context, key string) (*entity.Task, error) {
	var task *entity.Task
	if err := dao.Task.Ctx(ctx).Where(dao.Task.Columns().ProjectId, u.project.Id).
		Where("upper(key) = ?", strings.ToUpper(strings.TrimSpace(key))).Scan(&task); err != nil {
		return nil, gerror.Wrap(err, "load task")
	}
	if task == nil {
		return nil, apperror.NotFound("没有任务 %s", key)
	}
	return task, nil
}

func hidden(task *entity.Task) bool { return task.Stage == stageMerged || task.Stage == stageRetired }

// load 读取要修改的任务并核对修订号。不一致时附上最新内容，调用方不用再读一次。
func (u *unit) load(ctx context.Context, target Target) (*entity.Task, error) {
	task, err := u.find(ctx, target.Key)
	if err != nil {
		return nil, err
	}
	if task.Revision != target.Revision {
		latest, err := loadRows(ctx, u.project.Id, "t.id = ?", task.Id)
		if err != nil {
			return nil, err
		}
		return nil, apperror.ConflictWith(latest[0], "%s 已被修改，最新修订是 %d，你依据的是 %d。请按最新内容重试",
			task.Key, task.Revision, target.Revision)
	}
	if hidden(task) {
		return nil, apperror.RuleViolation("%s 已合并或废止，请查历史", task.Key)
	}
	return task, nil
}

func (u *unit) event(ctx context.Context, task *entity.Task, action, detail string, data any) (int64, error) {
	return eventlog.Append(ctx, u.project, u.actor, eventlog.Entry{Task: task, Action: action, Detail: detail, Data: data})
}

// save 更新任务、修订加一并写事件。task 会同步为新值。
func (u *unit) save(ctx context.Context, task *entity.Task, change do.Task, action, detail string, data any) (int64, error) {
	columns := dao.Task.Columns()
	change.Revision = task.Revision + 1
	updated, err := dao.Task.Ctx(ctx).Where(columns.Id, task.Id).Where(columns.Revision, task.Revision).
		Data(change).UpdateAndGetAffected()
	if err != nil {
		return 0, gerror.Wrap(err, "update task")
	}
	if updated != 1 {
		return 0, apperror.Invariant("task %d revision moved under the project lock", task.Id)
	}
	var fresh *entity.Task
	if err = dao.Task.Ctx(ctx).Where(columns.Id, task.Id).Scan(&fresh); err != nil {
		return 0, gerror.Wrap(err, "reload task")
	}
	*task = *fresh
	return u.event(ctx, task, action, detail, data)
}

// notify 给别人留一条收件箱消息，不通知自己。
func (u *unit) notify(ctx context.Context, seq int64, message string, recipients ...string) error {
	slices.Sort(recipients)
	for _, recipient := range slices.Compact(recipients) {
		if recipient == "" || recipient == u.actor.Ref {
			continue
		}
		if _, err := dao.Notification.Ctx(ctx).Data(do.Notification{
			ProjectId: u.project.Id, EventSeq: seq, Recipient: recipient, Message: message, CreatedAt: u.now,
		}).InsertIgnore(); err != nil {
			return gerror.Wrap(err, "store notification")
		}
	}
	return nil
}

// notifyDependents 告诉正在等这个任务的执行者。
func (u *unit) notifyDependents(ctx context.Context, seq int64, task *entity.Task, message string) error {
	rows, err := g.DB().GetAll(ctx, `SELECT t.holder FROM task_link l JOIN task t ON t.project_id = l.project_id AND t.id = l.task_id
		WHERE l.project_id = ? AND l.target_id = ? AND l.kind = 'requires' AND t.holder IS NOT NULL
		AND t.stage IN ('running', 'offered', 'stopped', 'blocked')`, u.project.Id, task.Id)
	if err != nil {
		return gerror.Wrap(err, "load dependents")
	}
	for _, row := range rows {
		if err = u.notify(ctx, seq, message, row["holder"].String()); err != nil {
			return err
		}
	}
	return nil
}

func (u *unit) result(ctx context.Context, task *entity.Task) (*Result, error) {
	out := &Result{
		Key: task.Key, Title: task.Title, Status: task.Status, Stage: task.Stage,
		Revision: task.Revision, Batch: task.Batch, Seq: u.project.EventSeq,
	}
	claim, err := u.activeClaim(ctx, task)
	if err != nil || claim == nil {
		return out, err
	}
	out.LeaseUntil = isoTime(claim.LeaseUntil)
	if claim.Holder == u.actor.Ref {
		out.ClaimID = claim.Id
	}
	held, err := u.held(ctx, claim.Id)
	if err != nil {
		return nil, err
	}
	for _, r := range held {
		out.Resources = append(out.Resources, r.String())
	}
	return out, nil
}

func isoTime(value *gtime.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.Time.UTC().Format("2006-01-02T15:04:05Z")
}

// text 去掉首尾空白并限制长度。
func text(name, value string, limit int) (string, error) {
	value = strings.TrimSpace(value)
	if len([]rune(value)) > limit {
		return "", apperror.InvalidInput("%s最多 %d 字", name, limit)
	}
	return value, nil
}

func requiredText(name, value string, limit int) (string, error) {
	value, err := text(name, value, limit)
	if err == nil && value == "" {
		return "", apperror.InvalidInput("请填写%s", name)
	}
	return value, err
}

var null = gdb.Raw("NULL")
