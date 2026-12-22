package task_test

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/project"
	"gandi.icu/agent-desk/internal/service/task"
	"gandi.icu/agent-desk/internal/testutil"
)

// 不同 project 的人和 AI，读写都得到同样的“不存在”。
func TestProjectsAreIsolated(t *testing.T) {
	mine, theirs := newDesk(t), newDesk(t)
	mine.add("A-1")
	theirs.add("A-1", "SECRET-1")
	agent, _ := mine.Agent("agent", access.ScopeWork, access.ScopeReview, access.ScopeManage)
	const hidden = "project 不存在或你不是成员"
	for name, who := range map[string]context.Context{"别处的 AI": agent, "别处的负责人": mine.Owner} {
		t.Run(name, func(t *testing.T) {
			svc, projects, target := theirs.svc, project.New(), at("SECRET-1", 1)
			for operation, call := range map[string]func() error{
				"列表": func() error { _, err := svc.ListTasks(who, theirs.Project, task.ListInput{}); return err },
				"详情": func() error { _, err := svc.GetTask(who, theirs.Project, "SECRET-1"); return err },
				"活动": func() error { _, err := svc.ListEvents(who, theirs.Project, 0, 10); return err },
				"实时": func() error { _, err := svc.EventsAfter(who, theirs.Project, 0, 10); return err },
				"占用": func() error { _, err := svc.ListLocks(who, theirs.Project, nil); return err },
				"相关": func() error { _, err := svc.FindRelated(who, theirs.Project, "A-1"); return err },
				"分组": func() error { _, err := svc.ListGroups(who, theirs.Project); return err },
				"收件": func() error { _, err := svc.ListInbox(who, theirs.Project); return err },
				"新建": func() error {
					_, err := svc.CreateTask(who, theirs.Project, task.CreateTaskInput{NewTask: task.NewTask{Title: "x"}})
					return err
				},
				"领取": func() error {
					_, err := svc.ClaimTask(who, theirs.Project, task.ClaimInput{Target: target})
					return err
				},
				"验收": func() error {
					_, err := svc.AcceptTask(who, theirs.Project, task.ReviewInput{Target: target, Reason: "x"})
					return err
				},
				"设置": func() error { _, err := projects.GetProject(who, theirs.Project); return err },
				"成员": func() error { _, err := projects.ListMembers(who, theirs.Project); return err },
				"AI": func() error { _, err := projects.ListAgents(who, theirs.Project); return err },
			} {
				err := call()
				if err == nil {
					t.Fatalf("%s 应当被拒绝", operation)
				}
				refused(t, err, hidden)
			}
		})
	}
	// 编号相同也不会串到别的 project。
	_, err := mine.svc.GetTask(agent, mine.Project, "SECRET-1")
	refused(t, err, "没有任务")
	refused(t, mine.require(agent, "A-1", 1, "SECRET-1"), "没有任务")
	list, err := mine.svc.ListTasks(agent, mine.Project, task.ListInput{Search: "SECRET"})
	ok(t, err)
	same(t, "搜索不到别处的任务", list.Total, 0)
}

// 第二道防线：就算 SQL 漏写 project 条件，数据库也不给别处的行。
func TestRowLevelSecurity(t *testing.T) {
	mine, theirs := newDesk(t), newDesk(t)
	mine.add("A-1")
	theirs.add("A-1", "B-1")
	agent, _ := theirs.Agent("agent")
	_, err := theirs.claim(agent, "A-1", 1, "x/y")
	ok(t, err)
	ok(t, theirs.finish(agent, "A-1", 2))
	for _, table := range []string{"task", "claim", "resource_lock", "event", "work_note", "artifact", "notification", "idempotency", "task_link", "task_group"} {
		count := func(ctx context.Context) int {
			value, err := g.DB().GetValue(ctx, `SELECT count(*) FROM `+table+` WHERE project_id = ?`, theirs.Project)
			ok(t, err)
			return value.Int()
		}
		same(t, table+" 未声明范围时可见行数", count(context.Background()), 0)
		mine.scoped(func(ctx context.Context) error {
			same(t, table+" 在别的 project 范围内可见行数", count(ctx), 0)
			return nil
		})
	}
	err = mine.inScope(mine.Project, func(ctx context.Context) error {
		_, err := g.DB().Exec(ctx, `INSERT INTO task (project_id, key, title, created_by) VALUES (?, 'EVIL', 'x', 'user:1')`, theirs.Project)
		return err
	})
	refused(t, err, "row-level security")
}

func TestScopesAndRoles(t *testing.T) {
	d := newDesk(t)
	d.add("A-1")
	reader, _ := d.Agent("reader", access.ScopeRead)
	_, err := d.claim(reader, "A-1", 1, "a/b")
	refused(t, err, "没有权限")
	worker, _ := d.Agent("worker", access.ScopeWork)
	reviewer, _ := d.Agent("reviewer", access.ScopeReview)
	_, err = d.claim(reviewer, "A-1", 1, "a/b")
	refused(t, err, "没有权限")
	_, err = d.claim(worker, "A-1", 1, "a/b")
	ok(t, err)
	ok(t, d.finish(worker, "A-1", 2))
	other, _ := d.Agent("other", access.ScopeWork)
	refused(t, d.accept(other, "A-1", 3), "没有权限")
	ok(t, d.accept(reviewer, "A-1", 3))

	projects := project.New()
	viewer, viewerRef := d.Member("只读", access.RoleViewer)
	_ = viewerRef
	_, err = d.svc.ListTasks(viewer, d.Project, task.ListInput{})
	ok(t, err)
	_, err = d.svc.CreateTask(viewer, d.Project, task.CreateTaskInput{NewTask: task.NewTask{Title: "x"}})
	refused(t, err, "没有权限")
	_, err = projects.CreateAgent(viewer, d.Project, project.CreateAgentInput{Name: "越权", Scopes: []string{access.ScopeWork}})
	refused(t, err, "不能超过你自己")
	// AI 不能改规则、成员，也不能给自己造身份。
	lead, _ := d.Agent("lead", access.ScopeWork, access.ScopeReview, access.ScopeManage)
	name := "改名"
	refused(t, projects.UpdateProject(lead, d.Project, project.UpdateInput{Revision: 1, Name: &name}), "只能由真人")
	refused(t, projects.SetMember(lead, d.Project, project.SetMemberInput{Email: "x", Role: "owner"}), "只能由真人")
	_, err = projects.CreateAgent(lead, d.Project, project.CreateAgentInput{Name: "分身"})
	refused(t, err, "只能由真人")
}

// 移出成员、停用 AI、换发令牌都立即生效。
func TestRevocationIsImmediate(t *testing.T) {
	d := newDesk(t)
	d.add("A-1")
	projects := project.New()
	id, email, member := newMember(t, d)
	credential, err := projects.CreateAgent(member, d.Project, project.CreateAgentInput{Name: "他的 AI", Scopes: []string{access.ScopeWork}})
	ok(t, err)
	principal, _, err := projects.AuthenticateToken(context.Background(), credential.Token)
	ok(t, err)
	agent := access.WithPrincipal(context.Background(), principal)
	_, err = d.svc.ListTasks(agent, d.Project, task.ListInput{})
	ok(t, err)
	ok(t, projects.SetMember(d.Owner, d.Project, project.SetMemberInput{Email: email}))
	_, err = d.svc.ListTasks(agent, d.Project, task.ListInput{})
	refused(t, err, "不是成员")
	ok(t, projects.SetMember(d.Owner, d.Project, project.SetMemberInput{Email: email, Role: access.RoleViewer}))
	_, err = d.claim(agent, "A-1", 1, "a/b")
	refused(t, err, "没有权限")
	fresh, err := projects.RotateToken(member, d.Project, credential.AgentId, 1)
	ok(t, err)
	_, _, err = projects.AuthenticateToken(context.Background(), credential.Token)
	refused(t, err, "已吊销")
	_, _, err = projects.AuthenticateToken(context.Background(), fresh.Token)
	ok(t, err)
	ok(t, projects.DisableAgent(d.Owner, d.Project, credential.AgentId))
	_, _, err = projects.AuthenticateToken(context.Background(), fresh.Token)
	refused(t, err, "已吊销")
	stored, err := g.DB().GetValue(context.Background(), `SELECT count(*) FROM agent_token WHERE token_digest = ? OR hint = ?`, fresh.Token, fresh.Token)
	ok(t, err)
	same(t, "数据库不存明文", stored.Int(), 0)
	_ = id
}

func newMember(t *testing.T, d *desk) (int64, string, context.Context) {
	t.Helper()
	id, email, ctx := testutil.NewUser(t, "同事")
	ok(t, project.New().SetMember(d.Owner, d.Project, project.SetMemberInput{Email: email, Role: access.RoleMember}))
	return id, email, ctx
}
