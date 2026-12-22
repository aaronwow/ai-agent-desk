// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Workspace is the golang structure of table workspace for DAO operations like Where/Data.
type Workspace struct {
	g.Meta    `orm:"table:workspace, do:true"`
	Id        any         //
	Name      any         //
	CreatedAt *gtime.Time //
}
