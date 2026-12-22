// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package auth

import (
	"context"

	"gandi.icu/agent-desk/api/auth/v1"
)

type IAuthV1 interface {
	ListDevAccounts(ctx context.Context, req *v1.ListDevAccountsReq) (res *v1.ListDevAccountsRes, err error)
	DevLogin(ctx context.Context, req *v1.DevLoginReq) (res *v1.DevLoginRes, err error)
	GetSession(ctx context.Context, req *v1.GetSessionReq) (res *v1.GetSessionRes, err error)
	Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error)
}
