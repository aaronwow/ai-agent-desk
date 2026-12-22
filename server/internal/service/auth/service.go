// Package auth 负责真人登录与会话。AI 用令牌，见 project 包。
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

const DevProvider = "dev"

type Config struct {
	// DevLogin 允许点名字登录，只能在服务仅监听本机时开启，由启动代码检查。
	DevLogin    bool
	SessionLife time.Duration
}

type Service struct {
	config    Config
	providers map[string]RedirectProvider
}

func New(config Config, providers ...RedirectProvider) *Service {
	s := &Service{config: config, providers: map[string]RedirectProvider{}}
	for _, provider := range providers {
		s.providers[provider.Name()] = provider
	}
	return s
}

type Account struct {
	Id    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Session struct {
	Token     string
	ExpiresAt time.Time
	User      Account
}

// NewSecret 生成 256 位随机串，Digest 是存进数据库的摘要。随机串强度足够，不需要慢哈希。
func NewSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", gerror.Wrap(err, "read random bytes")
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func Digest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// ListDevAccounts 列出可直接登录的测试账号。
func (s *Service) ListDevAccounts(ctx context.Context) ([]Account, error) {
	out := []Account{}
	if !s.config.DevLogin {
		return out, nil
	}
	rows, err := g.DB().GetAll(ctx, `SELECT u.id, u.name, u.email FROM app_user u
		JOIN user_identity i ON i.user_id = u.id AND i.provider = ? WHERE u.is_active ORDER BY u.id`, DevProvider)
	if err != nil {
		return nil, gerror.Wrap(err, "list dev accounts")
	}
	return out, gerror.Wrap(rows.Structs(&out), "decode dev accounts")
}

// SignInDev 用测试账号登录。
func (s *Service) SignInDev(ctx context.Context, userID int64) (*Session, error) {
	accounts, err := s.ListDevAccounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		if account.Id == userID {
			return s.open(ctx, account)
		}
	}
	return nil, apperror.Unauthenticated("测试账号不可用")
}

// SignIn 用外部来源确认过的身份登录，首次登录时建立账号。不按邮箱合并已有账号，避免被冒领。
func (s *Service) SignIn(ctx context.Context, identity ExternalIdentity) (*Session, error) {
	account, err := s.EnsureAccount(ctx, identity)
	if err != nil {
		return nil, err
	}
	return s.open(ctx, *account)
}

func (s *Service) EnsureAccount(ctx context.Context, identity ExternalIdentity) (*Account, error) {
	var link *entity.UserIdentity
	if err := dao.UserIdentity.Ctx(ctx).Where(do.UserIdentity{Provider: identity.Provider, Subject: identity.Subject}).Scan(&link); err != nil {
		return nil, gerror.Wrap(err, "load identity")
	}
	var id int64
	if link != nil {
		id = link.UserId
	} else {
		err := dao.AppUser.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
			var err error
			if id, err = dao.AppUser.Ctx(ctx).Data(do.AppUser{Email: identity.Email, Name: identity.Name}).InsertAndGetId(); err != nil {
				return gerror.Wrap(err, "create user")
			}
			_, err = dao.UserIdentity.Ctx(ctx).Data(do.UserIdentity{
				Provider: identity.Provider, Subject: identity.Subject, UserId: id, CreatedAt: gtime.Now(),
			}).Insert()
			return gerror.Wrap(err, "link identity")
		})
		if err != nil {
			return nil, err
		}
	}
	var user *entity.AppUser
	if err := dao.AppUser.Ctx(ctx).Where(dao.AppUser.Columns().Id, id).Scan(&user); err != nil {
		return nil, gerror.Wrap(err, "load user")
	}
	if user == nil || !user.IsActive {
		return nil, apperror.Unauthenticated("账号已停用")
	}
	return &Account{Id: user.Id, Name: user.Name, Email: user.Email}, nil
}

func (s *Service) open(ctx context.Context, account Account) (*Session, error) {
	token, err := NewSecret()
	if err != nil {
		return nil, err
	}
	expires := time.Now().Add(s.config.SessionLife)
	if _, err = dao.UserSession.Ctx(ctx).Data(do.UserSession{
		TokenDigest: Digest(token), UserId: account.Id, ExpiresAt: gtime.New(expires),
	}).Insert(); err != nil {
		return nil, gerror.Wrap(err, "store session")
	}
	return &Session{Token: token, ExpiresAt: expires, User: account}, nil
}

// Authenticate 校验会话。
func (s *Service) Authenticate(ctx context.Context, token string) (access.Principal, error) {
	if token == "" {
		return access.Principal{}, apperror.Unauthenticated("请先登录")
	}
	id, err := g.DB().GetValue(ctx, `SELECT u.id FROM user_session s JOIN app_user u ON u.id = s.user_id AND u.is_active
		WHERE s.token_digest = ? AND s.expires_at > now()`, Digest(token))
	if err != nil {
		return access.Principal{}, gerror.Wrap(err, "load session")
	}
	if id.IsEmpty() {
		return access.Principal{}, apperror.Unauthenticated("登录已过期，请重新登录")
	}
	return access.Principal{Kind: access.KindUser, ID: id.Int64()}, nil
}

func (s *Service) SignOut(ctx context.Context, token string) error {
	_, err := dao.UserSession.Ctx(ctx).Where(dao.UserSession.Columns().TokenDigest, Digest(token)).Delete()
	return gerror.Wrap(err, "delete session")
}

// CurrentAccount 返回当前登录的人。
func (s *Service) CurrentAccount(ctx context.Context) (*Account, error) {
	id, err := access.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	var user *entity.AppUser
	if err = dao.AppUser.Ctx(ctx).Where(dao.AppUser.Columns().Id, id).Scan(&user); err != nil || user == nil {
		return nil, gerror.Wrap(err, "load current user")
	}
	return &Account{Id: user.Id, Name: user.Name, Email: user.Email}, nil
}

// CleanSessions 删除过期会话。
func (s *Service) CleanSessions(ctx context.Context) error {
	_, err := g.DB().Exec(ctx, `DELETE FROM user_session WHERE expires_at < now()`)
	return gerror.Wrap(err, "clean sessions")
}
