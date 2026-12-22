// Package v1 是登录接口。
package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/service/auth"
)

type ListDevAccountsReq struct {
	g.Meta `path:"/api/v1/auth/dev-accounts" method:"post" tags:"Auth" summary:"列出本机测试账号"`
}
type ListDevAccountsRes struct {
	Items []auth.Account `json:"items"`
}

type DevLoginReq struct {
	g.Meta `path:"/api/v1/auth/dev-login" method:"post" tags:"Auth" summary:"用测试账号登录"`
	UserId int64 `json:"userId" v:"required"`
}
type DevLoginRes struct {
	User auth.Account `json:"user"`
}

type GetSessionReq struct {
	g.Meta `path:"/api/v1/auth/session" method:"post" tags:"Auth" summary:"当前登录的人"`
}
type GetSessionRes struct {
	User auth.Account `json:"user"`
}

type LogoutReq struct {
	g.Meta `path:"/api/v1/auth/logout" method:"post" tags:"Auth" summary:"退出登录"`
}
type LogoutRes struct{}
