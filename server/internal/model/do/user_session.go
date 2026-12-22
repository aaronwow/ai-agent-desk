// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// UserSession is the golang structure of table user_session for DAO operations like Where/Data.
type UserSession struct {
	g.Meta      `orm:"table:user_session, do:true"`
	TokenDigest any         //
	UserId      any         //
	ExpiresAt   *gtime.Time //
	CreatedAt   *gtime.Time //
}
