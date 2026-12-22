package project

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/auth"
	"gandi.icu/agent-desk/utility/apperror"
)

const (
	tokenPrefix  = "adk_"
	maxTokenDays = 365
)

type Agent struct {
	Id         int64    `json:"id"`
	Ref        string   `json:"ref"`
	Name       string   `json:"name"`
	OwnerName  string   `json:"ownerName"`
	Scopes     []string `json:"scopes"`
	IsActive   bool     `json:"isActive"`
	IsMine     bool     `json:"isMine"`
	TokenHint  string   `json:"tokenHint"`
	ExpiresAt  string   `json:"expiresAt"`
	LastSeenAt string   `json:"lastSeenAt"`
}

func (s *Service) ListAgents(ctx context.Context, projectID int64) ([]Agent, error) {
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return nil, err
	}
	rows, err := g.DB().GetAll(ctx, `SELECT a.id, 'agent:' || a.id ref, a.name, u.name owner_name, a.scopes scope_list, a.is_active,
		a.user_id = ? is_mine, coalesce(k.hint, '') token_hint,
		coalesce(to_char(k.expires_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') expires_at,
		coalesce(to_char(a.last_seen_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') last_seen_at
		FROM agent a JOIN app_user u ON u.id = a.user_id
		LEFT JOIN LATERAL (SELECT * FROM agent_token t WHERE t.agent_id = a.id AND t.revoked_at IS NULL ORDER BY t.id DESC LIMIT 1) k ON true
		WHERE a.project_id = ? ORDER BY a.is_active DESC, a.id`, actor.UserID, projectID)
	if err != nil {
		return nil, gerror.Wrap(err, "list agents")
	}
	out := make([]Agent, len(rows))
	for i, row := range rows {
		if err = row.Struct(&out[i]); err != nil {
			return nil, gerror.Wrap(err, "decode agent")
		}
		out[i].Scopes = strings.Split(row["scope_list"].String(), ",")
	}
	return out, nil
}

type CreateAgentInput struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
	Days   int      `json:"days"`
}

// Credential 只在签发时返回一次，数据库里只有摘要。
type Credential struct {
	AgentId   int64  `json:"agentId"`
	Ref       string `json:"ref"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}

// CreateAgent 由真人为自己新建 AI 身份，权限不能超过本人。
func (s *Service) CreateAgent(ctx context.Context, projectID int64, in CreateAgentInput) (out *Credential, err error) {
	if _, err = access.CurrentUser(ctx); err != nil {
		return nil, err
	}
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 40 {
		return nil, apperror.InvalidInput("AI 名称为 1 至 40 字")
	}
	scopes := []string{access.ScopeRead}
	for _, scope := range access.AllScopes[1:] {
		if slices.Contains(in.Scopes, scope) {
			if !actor.Can(scope) {
				return nil, apperror.Forbidden("AI 的权限不能超过你自己，你没有 %s", scope)
			}
			scopes = append(scopes, scope)
		}
	}
	err = change(ctx, actor, "agent_create", func(ctx context.Context, _ *entity.Project) (string, error) {
		count, err := dao.Agent.Ctx(ctx).Where(do.Agent{ProjectId: projectID, IsActive: true}).Where("lower(name) = ?", strings.ToLower(name)).Count()
		if err != nil {
			return "", gerror.Wrap(err, "check agent name")
		}
		if count > 0 {
			return "", apperror.Conflict("已有同名的 AI：%s", name)
		}
		id, err := dao.Agent.Ctx(ctx).Data(do.Agent{
			ProjectId: projectID, UserId: actor.UserID, Name: name, Scopes: strings.Join(scopes, ","),
		}).InsertAndGetId()
		if err != nil {
			return "", gerror.Wrap(err, "create agent")
		}
		if out, err = issueToken(ctx, id, in.Days); err != nil {
			return "", err
		}
		return "连接 AI：" + name + "，权限 " + strings.Join(scopes, "、"), nil
	})
	return out, err
}

func issueToken(ctx context.Context, agentID int64, days int) (*Credential, error) {
	if days == 0 {
		days = 90
	}
	if days < 1 || days > maxTokenDays {
		return nil, apperror.InvalidInput("令牌有效期为 1 至 365 天")
	}
	secret, err := auth.NewSecret()
	if err != nil {
		return nil, err
	}
	token, expires := tokenPrefix+secret, gtime.Now().Add(time.Duration(days)*24*time.Hour)
	if _, err = dao.AgentToken.Ctx(ctx).Data(do.AgentToken{
		AgentId: agentID, TokenDigest: auth.Digest(token), Hint: token[len(token)-4:], ExpiresAt: expires,
	}).Insert(); err != nil {
		return nil, gerror.Wrap(err, "store agent token")
	}
	return &Credential{
		AgentId: agentID, Ref: "agent:" + g.NewVar(agentID).String(), Token: token,
		ExpiresAt: expires.Time.UTC().Format("2006-01-02T15:04:05Z"),
	}, nil
}

// manageAgent 只允许 AI 所代表的人或 project 负责人操作。
func (s *Service) manageAgent(
	ctx context.Context, projectID, agentID int64, action string, fn func(ctx context.Context, agent *entity.Agent) (string, error),
) error {
	if _, err := access.CurrentUser(ctx); err != nil {
		return err
	}
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return err
	}
	return change(ctx, actor, action, func(ctx context.Context, _ *entity.Project) (string, error) {
		var agent *entity.Agent
		if err := dao.Agent.Ctx(ctx).Where(do.Agent{Id: agentID, ProjectId: projectID}).Scan(&agent); err != nil {
			return "", gerror.Wrap(err, "load agent")
		}
		if agent == nil {
			return "", apperror.NotFound("没有这个 AI")
		}
		if agent.UserId != actor.UserID && !actor.Can(access.ScopeManage) {
			return "", apperror.Forbidden("只有 AI 的主人或负责人可以操作")
		}
		return fn(ctx, agent)
	})
}

func revokeTokens(ctx context.Context, agentID int64) error {
	_, err := g.DB().Exec(ctx, `UPDATE agent_token SET revoked_at = now() WHERE agent_id = ? AND revoked_at IS NULL`, agentID)
	return gerror.Wrap(err, "revoke tokens")
}

// RotateToken 换发令牌，旧令牌立即失效。只有 AI 的主人能拿到新令牌。
func (s *Service) RotateToken(ctx context.Context, projectID, agentID int64, days int) (out *Credential, err error) {
	err = s.manageAgent(ctx, projectID, agentID, "agent_rotate", func(ctx context.Context, agent *entity.Agent) (string, error) {
		userID, err := access.CurrentUser(ctx)
		if err != nil {
			return "", err
		}
		if agent.UserId != userID {
			return "", apperror.Forbidden("只有 AI 的主人能换发令牌")
		}
		if !agent.IsActive {
			return "", apperror.RuleViolation("AI 已停用")
		}
		if err = revokeTokens(ctx, agent.Id); err != nil {
			return "", err
		}
		if out, err = issueToken(ctx, agent.Id, days); err != nil {
			return "", err
		}
		return "换发令牌：" + agent.Name, nil
	})
	return out, err
}

// DisableAgent 停用 AI 并吊销令牌。它手上的任务保留占用，由负责人收回，历史记录不变。
func (s *Service) DisableAgent(ctx context.Context, projectID, agentID int64) error {
	return s.manageAgent(ctx, projectID, agentID, "agent_disable", func(ctx context.Context, agent *entity.Agent) (string, error) {
		if !agent.IsActive {
			return "", nil
		}
		if err := revokeTokens(ctx, agent.Id); err != nil {
			return "", err
		}
		if _, err := dao.Agent.Ctx(ctx).Where(dao.Agent.Columns().Id, agent.Id).Data(do.Agent{IsActive: false}).Update(); err != nil {
			return "", gerror.Wrap(err, "disable agent")
		}
		return "停用 AI：" + agent.Name, nil
	})
}

// AuthenticateToken 校验 AI 令牌，并大约每分钟记一次最近活动。
func (s *Service) AuthenticateToken(ctx context.Context, token string) (principal access.Principal, expires time.Time, err error) {
	invalid := apperror.Unauthenticated("令牌无效、已过期或已吊销")
	if !strings.HasPrefix(token, tokenPrefix) {
		return principal, expires, invalid
	}
	row, err := g.DB().GetOne(ctx, `SELECT a.id, a.project_id, t.expires_at, coalesce(a.last_seen_at < now() - interval '1 minute', true) stale
		FROM agent_token t JOIN agent a ON a.id = t.agent_id AND a.is_active JOIN app_user u ON u.id = a.user_id AND u.is_active
		WHERE t.token_digest = ? AND t.revoked_at IS NULL AND t.expires_at > now()`, auth.Digest(token))
	if err != nil {
		return principal, expires, gerror.Wrap(err, "load agent token")
	}
	if row.IsEmpty() {
		return principal, expires, invalid
	}
	if row["stale"].Bool() {
		if _, err = g.DB().Exec(ctx, `UPDATE agent SET last_seen_at = now() WHERE id = ?`, row["id"].Int64()); err != nil {
			return principal, expires, gerror.Wrap(err, "touch agent")
		}
	}
	principal = access.Principal{Kind: access.KindAgent, ID: row["id"].Int64(), ProjectID: row["project_id"].Int64()}
	return principal, row["expires_at"].GTime().Time, nil
}
