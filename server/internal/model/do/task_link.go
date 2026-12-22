// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TaskLink is the golang structure of table task_link for DAO operations like Where/Data.
type TaskLink struct {
	g.Meta    `orm:"table:task_link, do:true"`
	ProjectId any         //
	TaskId    any         //
	TargetId  any         //
	Kind      any         //
	CreatedAt *gtime.Time //
}
