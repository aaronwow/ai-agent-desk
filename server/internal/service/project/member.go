package project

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

type Member struct {
	UserId int64  `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

func (s *Service) ListMembers(ctx context.Context, projectID int64) ([]Member, error) {
	if _, err := access.Authorize(ctx, projectID, access.ScopeRead); err != nil {
		return nil, err
	}
	rows, err := g.DB().GetAll(ctx, `SELECT u.id user_id, u.name, u.email, m.role FROM member m JOIN app_user u ON u.id = m.user_id
		WHERE m.project_id = ? ORDER BY m.created_at, u.id`, projectID)
	if err != nil {
		return nil, gerror.Wrap(err, "list members")
	}
	out := []Member{}
	return out, gerror.Wrap(rows.Structs(&out), "decode members")
}

type SetMemberInput struct {
	Email string `json:"email"`
	Role  string `json:"role"` // 空表示移出
}

// SetMember 按邮箱增加、改角色或移出成员。对方须登录过一次。移出后其 AI 立即失效。
func (s *Service) SetMember(ctx context.Context, projectID int64, in SetMemberInput) error {
	if _, err := access.CurrentUser(ctx); err != nil {
		return err
	}
	actor, err := access.Authorize(ctx, projectID, access.ScopeManage)
	if err != nil {
		return err
	}
	roles := []string{"", access.RoleOwner, access.RoleApprover, access.RoleMember, access.RoleViewer}
	if !slices.Contains(roles, in.Role) {
		return apperror.InvalidInput("角色须为 owner、approver、member 或 viewer")
	}
	return change(ctx, actor, "member", func(ctx context.Context, _ *entity.Project) (string, error) {
		var user *entity.AppUser
		if err := dao.AppUser.Ctx(ctx).Where("lower(email) = ?", strings.ToLower(strings.TrimSpace(in.Email))).Scan(&user); err != nil {
			return "", gerror.Wrap(err, "load user")
		}
		if user == nil {
			return "", apperror.NotFound("没有这个账号，请对方先登录一次")
		}
		where := do.Member{ProjectId: projectID, UserId: user.Id}
		if in.Role == "" {
			if _, err := dao.Member.Ctx(ctx).Where(where).Delete(); err != nil {
				return "", gerror.Wrap(err, "remove member")
			}
		} else if _, err := g.DB().Exec(ctx, `INSERT INTO member (project_id, user_id, role) VALUES (?, ?, ?)
			ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role`, projectID, user.Id, in.Role); err != nil {
			return "", gerror.Wrap(err, "save member")
		}
		owners, err := dao.Member.Ctx(ctx).Where(do.Member{ProjectId: projectID, Role: access.RoleOwner}).Count()
		if err != nil {
			return "", gerror.Wrap(err, "count owners")
		}
		if owners == 0 {
			return "", apperror.RuleViolation("至少要有一位负责人")
		}
		if in.Role == "" {
			return "移出成员 " + user.Name, nil
		}
		return "成员 " + user.Name + " 的角色为 " + in.Role, nil
	})
}
