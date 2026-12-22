// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TaskGroup is the golang structure of table task_group for DAO operations like Where/Data.
type TaskGroup struct {
	g.Meta    `orm:"table:task_group, do:true"`
	ProjectId any         //
	Key       any         //
	Title     any         //
	Rank      any         //
	Goal      any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
}
