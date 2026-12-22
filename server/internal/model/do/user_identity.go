// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// UserIdentity is the golang structure of table user_identity for DAO operations like Where/Data.
type UserIdentity struct {
	g.Meta    `orm:"table:user_identity, do:true"`
	Provider  any         //
	Subject   any         //
	UserId    any         //
	CreatedAt *gtime.Time //
}
