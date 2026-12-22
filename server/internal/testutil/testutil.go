// Package testutil 连接独立的测试库并造出互不影响的 project。只供测试使用。
package testutil

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/grand"

	"gandi.icu/agent-desk/internal/bootstrap"
	"gandi.icu/agent-desk/internal/migration"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/auth"
	"gandi.icu/agent-desk/internal/service/project"
)

var (
	once  sync.Once
	ready error
)

// Setup 只连 TEST_DB_NAME 指定的库，缺少配置时直接失败，不会落到开发库。
func Setup(t *testing.T) context.Context {
	t.Helper()
	once.Do(func() {
		ctx := context.Background()
		bootstrap.LoadEnvFile()
		name := os.Getenv("TEST_DB_NAME")
		if !strings.HasSuffix(name, "_test") {
			ready = fmt.Errorf("TEST_DB_NAME 未设置或不以 _test 结尾，请先运行 scripts/db.ps1")
			return
		}
		_ = os.Setenv("DB_NAME", name)
		if ready = bootstrap.UseEmbeddedConfig(ctx); ready != nil {
			return
		}
		if ready = bootstrap.ConfigureDatabase(ctx); ready != nil {
			return
		}
		if ready = migration.Up(ctx); ready != nil {
			return
		}
		_, ready = g.DB().Exec(ctx, `INSERT INTO workspace (name) SELECT '测试' WHERE NOT EXISTS (SELECT 1 FROM workspace)`)
	})
	if ready != nil {
		t.Fatal(ready)
	}
	return context.Background()
}

// World 是一个带负责人的独立 project。
type World struct {
	T       *testing.T
	Project int64
	Key     string
	Owner   context.Context
	OwnerID int64
}

func NewUser(t *testing.T, name string) (int64, string, context.Context) {
	t.Helper()
	ctx, unique := Setup(t), strings.ToLower(grand.Letters(14))
	account, err := auth.New(auth.Config{}).EnsureAccount(ctx, auth.ExternalIdentity{
		Provider: "test", Subject: unique, Email: unique + "@example.test", Name: name,
	})
	if err != nil {
		t.Fatal(err)
	}
	return account.Id, account.Email, access.WithPrincipal(ctx, access.Principal{Kind: access.KindUser, ID: account.Id})
}

func NewWorld(t *testing.T) *World {
	t.Helper()
	id, _, owner := NewUser(t, "负责人")
	key := "T" + strings.ToUpper(grand.Letters(8))
	projectID, err := project.New().CreateProject(owner, project.CreateInput{Key: key, Name: "测试 " + key})
	if err != nil {
		t.Fatal(err)
	}
	return &World{T: t, Project: projectID, Key: key, Owner: owner, OwnerID: id}
}

// Agent 新建一个代表负责人的 AI，默认可以做和验收，不能管理。
func (w *World) Agent(name string, scopes ...string) (context.Context, string) {
	w.T.Helper()
	ctx, ref, _ := w.AgentToken(name, scopes...)
	return ctx, ref
}

func (w *World) AgentToken(name string, scopes ...string) (context.Context, string, string) {
	w.T.Helper()
	if len(scopes) == 0 {
		scopes = []string{access.ScopeWork, access.ScopeReview}
	}
	credential, err := project.New().CreateAgent(w.Owner, w.Project, project.CreateAgentInput{Name: name, Scopes: scopes})
	if err != nil {
		w.T.Fatal(err)
	}
	principal := access.Principal{Kind: access.KindAgent, ID: credential.AgentId, ProjectID: w.Project}
	return access.WithPrincipal(context.Background(), principal), credential.Ref, credential.Token
}

// Member 加入一位真人成员。
func (w *World) Member(name, role string) (context.Context, string) {
	w.T.Helper()
	id, email, ctx := NewUser(w.T, name)
	if err := project.New().SetMember(w.Owner, w.Project, project.SetMemberInput{Email: email, Role: role}); err != nil {
		w.T.Fatal(err)
	}
	return ctx, fmt.Sprintf("user:%d", id)
}
