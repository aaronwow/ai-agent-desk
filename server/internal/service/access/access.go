// Package access 判断一个人或一个 AI 在某个 project 里能做什么。
package access

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/utility/apperror"
)

const (
	KindUser  = "user"
	KindAgent = "agent"

	ScopeRead   = "read"
	ScopeWork   = "work"
	ScopeReview = "review"
	ScopeManage = "manage"

	RoleOwner    = "owner"
	RoleApprover = "approver"
	RoleMember   = "member"
	RoleViewer   = "viewer"
)

// AllScopes 按权限从小到大排列。
var AllScopes = []string{ScopeRead, ScopeWork, ScopeReview, ScopeManage}

// roleScopes 是人的角色上限。approver 目前与 member 相同，正式审批在第三阶段使用这个角色。
var roleScopes = map[string][]string{
	RoleOwner:    AllScopes,
	RoleApprover: {ScopeRead, ScopeWork, ScopeReview},
	RoleMember:   {ScopeRead, ScopeWork, ScopeReview},
	RoleViewer:   {ScopeRead},
}

// Principal 是已通过登录或令牌校验的身份，还没有对应到某个 project。
type Principal struct {
	Kind      string
	ID        int64
	ProjectID int64 // 仅 AI，令牌只对这一个 project 有效
}

// Actor 是在某个 project 内行动的身份。
type Actor struct {
	Ref       string
	Kind      string
	Name      string
	UserID    int64 // 本人，或 AI 所代表的人
	ProjectID int64
	Role      string
	Scopes    []string
}

func (a Actor) Can(scope string) bool { return slices.Contains(a.Scopes, scope) }
func (a Actor) IsAgent() bool         { return a.Kind == KindAgent }

type contextKey struct{}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, principal)
}

func FromContext(ctx context.Context) (Principal, error) {
	principal, ok := ctx.Value(contextKey{}).(Principal)
	if !ok {
		return Principal{}, apperror.Unauthenticated("请先登录")
	}
	return principal, nil
}

// CurrentUser 用于只允许真人执行的操作。
func CurrentUser(ctx context.Context) (int64, error) {
	principal, err := FromContext(ctx)
	if err != nil {
		return 0, err
	}
	if principal.Kind != KindUser {
		return 0, apperror.Forbidden("此操作只能由真人完成")
	}
	return principal.ID, nil
}

// Authorize 每次都重新读取成员关系，移出成员、停用 AI 或停用账号立即生效。
// 不是成员时一律答“不存在”，不透露 project 是否存在。
func Authorize(ctx context.Context, projectID int64, scope string) (Actor, error) {
	principal, err := FromContext(ctx)
	if err != nil {
		return Actor{}, err
	}
	var (
		missing = apperror.NotFound("project 不存在或你不是成员")
		row     struct {
			UserId int64
			Name   string
			Role   string
			Scopes string
		}
		query string
	)
	switch principal.Kind {
	case KindUser:
		query = `SELECT u.id user_id, u.name, m.role, '' scopes FROM app_user u
			JOIN member m ON m.user_id = u.id WHERE u.id = ? AND m.project_id = ? AND u.is_active`
	case KindAgent:
		if principal.ProjectID != projectID {
			return Actor{}, missing
		}
		query = `SELECT u.id user_id, a.name, m.role, a.scopes FROM agent a
			JOIN app_user u ON u.id = a.user_id AND u.is_active
			JOIN member m ON m.user_id = u.id AND m.project_id = a.project_id
			WHERE a.id = ? AND a.project_id = ? AND a.is_active`
	default:
		return Actor{}, missing
	}
	record, err := g.DB().GetOne(ctx, query, principal.ID, projectID)
	if err != nil {
		return Actor{}, gerror.Wrap(err, "load membership")
	}
	if record.IsEmpty() {
		return Actor{}, missing
	}
	if err = record.Struct(&row); err != nil {
		return Actor{}, gerror.Wrap(err, "decode membership")
	}
	scopes := roleScopes[row.Role]
	if principal.Kind == KindAgent {
		granted := strings.Split(row.Scopes, ",")
		scopes = slices.DeleteFunc(slices.Clone(scopes), func(s string) bool { return !slices.Contains(granted, s) })
	}
	actor := Actor{
		Ref: fmt.Sprintf("%s:%d", principal.Kind, principal.ID), Kind: principal.Kind, Name: row.Name,
		UserID: row.UserId, ProjectID: projectID, Role: row.Role, Scopes: scopes,
	}
	if !actor.Can(scope) {
		return Actor{}, apperror.Forbidden("没有权限，需要 %s", scope)
	}
	return actor, nil
}

// Names 把 user:1、agent:2 这类引用换成显示名。
func Names(ctx context.Context, refs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(refs) == 0 {
		return out, nil
	}
	rows, err := g.DB().GetAll(ctx, `SELECT 'user:' || id ref, name FROM app_user WHERE 'user:' || id IN (?)
		UNION ALL SELECT 'agent:' || id, name FROM agent WHERE 'agent:' || id IN (?)`, refs, refs)
	if err != nil {
		return nil, gerror.Wrap(err, "load actor names")
	}
	for _, row := range rows {
		out[row["ref"].String()] = row["name"].String()
	}
	return out, nil
}
