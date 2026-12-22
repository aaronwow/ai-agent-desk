package cmd

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"

	"gandi.icu/agent-desk/internal/bootstrap"
	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/migration"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/auth"
	"gandi.icu/agent-desk/internal/service/project"
	"gandi.icu/agent-desk/internal/service/task"
)

const demoKey = "DEMO"

var seedCommand = gcmd.Command{
	Name:   "seed-dev",
	Usage:  "seed-dev",
	Brief:  "准备本机测试账号和一个演示 project，可重复执行",
	Strict: true,
	Func:   seedDev,
}

func init() {
	if err := Main.AddCommand(&seedCommand); err != nil {
		panic(err)
	}
}

func seedDev(ctx context.Context, _ *gcmd.Parser) error {
	if !g.Cfg().MustGet(ctx, "auth.devLogin").Bool() {
		return gerror.New("没有开启测试账号登录，不写入测试数据")
	}
	if err := bootstrap.ConfigureDatabase(ctx); err != nil {
		return err
	}
	if err := migration.CheckRequiredVersion(ctx); err != nil {
		return err
	}
	spaces, err := dao.Workspace.Ctx(ctx).Count()
	if err != nil {
		return gerror.Wrap(err, "count workspaces")
	}
	if spaces == 0 {
		if _, err = dao.Workspace.Ctx(ctx).Data(do.Workspace{Name: "默认"}).Insert(); err != nil {
			return gerror.Wrap(err, "create workspace")
		}
	}
	var (
		accounts = auth.New(auth.Config{DevLogin: true})
		people   = []struct{ subject, name string }{{"owner", "负责人"}, {"market", "市场同事"}, {"it", "IT 同事"}}
		ids      []int64
	)
	for _, person := range people {
		account, err := accounts.EnsureAccount(ctx, auth.ExternalIdentity{
			Provider: auth.DevProvider, Subject: person.subject, Email: person.subject + "@agentdesk.test", Name: person.name,
		})
		if err != nil {
			return err
		}
		ids = append(ids, account.Id)
	}
	existing, err := dao.Project.Ctx(ctx).Where(do.Project{Key: demoKey}).Count()
	if err != nil {
		return gerror.Wrap(err, "find demo project")
	}
	if existing == 0 {
		if err = seedDemo(ctx, ids); err != nil {
			return err
		}
	}
	fmt.Println("seed-dev: ok")
	return nil
}

// seedDemo 用正常接口造数据，演示内容因此也遵守全部规则。
func seedDemo(ctx context.Context, ids []int64) error {
	var (
		projects = project.New()
		tasks    = task.New()
		as       = func(i int) context.Context {
			return access.WithPrincipal(ctx, access.Principal{Kind: access.KindUser, ID: ids[i]})
		}
		owner, market, it = as(0), as(1), as(2)
	)
	id, err := projects.CreateProject(owner, project.CreateInput{Key: demoKey, Name: "演示：秋季活动页",
		Brief: "这是演示数据，可以随意试用。\n先完成首页改动，再做商品页。改主题前先领取对应文件。"})
	if err != nil {
		return err
	}
	for email, role := range map[string]string{"market@agentdesk.test": "approver", "it@agentdesk.test": "member"} {
		if err = projects.SetMember(owner, id, project.SetMemberInput{Email: email, Role: role}); err != nil {
			return err
		}
	}
	revision := map[string]int{}
	for _, item := range []task.NewTask{
		{Key: "DEMO-HERO", Title: "首页首屏换成秋季主视觉", Goal: "用市场部给的图替换首屏，手机和电脑各一张。", Acceptance: []string{"手机宽度 375 时文字不被遮住", "图片小于 300 KB"}},
		{Key: "DEMO-COUNTDOWN", Title: "活动倒计时", Goal: "首页顶部显示活动剩余时间，结束后自动隐藏。", Acceptance: []string{"结束后不再显示", "按店铺时区计算"}},
		{Key: "DEMO-BADGE", Title: "商品卡片加折扣角标", Goal: "显示折扣百分比。", Acceptance: []string{"没有折扣的商品不显示"}},
		{Key: "DEMO-COPY", Title: "整理活动文案", Goal: "中英文各一份。", Acceptance: []string{"文案由市场确认"}},
		{Key: "DEMO-CHECK", Title: "上线前整体检查", Goal: "逐页核对手机和电脑显示。", Acceptance: []string{"首页和商品页都截图留档"}, Requires: []string{"DEMO-HERO", "DEMO-COUNTDOWN"}},
	} {
		created, err := tasks.CreateTask(owner, id, task.CreateTaskInput{NewTask: item})
		if err != nil {
			return err
		}
		revision[created.Key] = created.Revision
	}
	if _, err = tasks.PlanTasks(owner, id, task.PlanInput{
		Groups: []task.PlanGroup{
			{Key: "home", Title: "首页", Rank: 1, Goal: "首页先完成并可以预览"},
			{Key: "product", Title: "商品页", Rank: 2, Goal: "商品卡片和详情"},
		},
		Tasks: []task.PlanItem{
			{Key: "DEMO-HERO", Tier: "P0", Group: "home", Reason: "活动入口，最先看到", Level: "easy"},
			{Key: "DEMO-COUNTDOWN", Tier: "P1", Group: "home", Reason: "配合首屏一起上线", Level: "easy"},
			{Key: "DEMO-BADGE", Tier: "P2", Group: "product", Reason: "首页完成后再做", Level: "split"},
			{Key: "DEMO-CHECK", Tier: "P2", Group: "home", Reason: "最后一步", Level: "hard"},
		},
	}); err != nil {
		return err
	}
	at := func(key string) task.Target { return task.Target{Key: key, Revision: revision[key]} }
	if _, err = tasks.ClaimTask(it, id, task.ClaimInput{Target: at("DEMO-HERO"), Resources: []string{"file:sections/hero.liquid", "theme:preview"}}); err != nil {
		return err
	}
	claimed, err := tasks.ClaimTask(market, id, task.ClaimInput{Target: at("DEMO-COPY"), Resources: []string{"file:docs/copy.md"}})
	if err != nil {
		return err
	}
	_, err = tasks.FinishTask(market, id, task.NoteInput{Target: task.Target{Key: claimed.Key, Revision: claimed.Revision}, ClaimID: claimed.ClaimID,
		Done: "中英文文案写好了", Evidence: []task.Evidence{{Kind: "file", Ref: "docs/copy.md", Purpose: "活动文案"}}})
	return err
}
