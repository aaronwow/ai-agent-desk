package auth

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/api/auth/v1"
	"gandi.icu/agent-desk/internal/service/middleware"
)

func (c *ControllerV1) ListDevAccounts(ctx context.Context, req *v1.ListDevAccountsReq) (res *v1.ListDevAccountsRes, err error) {
	items, err := c.service.ListDevAccounts(ctx)
	return &v1.ListDevAccountsRes{Items: items}, err
}

func (c *ControllerV1) DevLogin(ctx context.Context, req *v1.DevLoginReq) (res *v1.DevLoginRes, err error) {
	session, err := c.service.SignInDev(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	middleware.SetSessionCookie(g.RequestFromCtx(ctx), session.Token, session.ExpiresAt)
	return &v1.DevLoginRes{User: session.User}, nil
}

func (c *ControllerV1) GetSession(ctx context.Context, req *v1.GetSessionReq) (res *v1.GetSessionRes, err error) {
	account, err := c.service.CurrentAccount(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetSessionRes{User: *account}, nil
}

func (c *ControllerV1) Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error) {
	request := g.RequestFromCtx(ctx)
	if cookie, err := request.Request.Cookie(middleware.SessionCookie); err == nil {
		if err = c.service.SignOut(ctx, cookie.Value); err != nil {
			return nil, err
		}
	}
	middleware.ClearSessionCookie(request)
	return &v1.LogoutRes{}, nil
}
