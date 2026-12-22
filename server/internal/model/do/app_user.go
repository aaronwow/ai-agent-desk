// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AppUser is the golang structure of table app_user for DAO operations like Where/Data.
type AppUser struct {
	g.Meta    `orm:"table:app_user, do:true"`
	Id        any         //
	Email     any         //
	Name      any         //
	IsActive  any         //
	CreatedAt *gtime.Time //
}
