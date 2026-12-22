// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Project is the golang structure of table project for DAO operations like Where/Data.
type Project struct {
	g.Meta              `orm:"table:project, do:true"`
	Id                  any         //
	WorkspaceId         any         //
	Key                 any         //
	Name                any         //
	Brief               any         //
	IsArchived          any         //
	LeaseMinutes        any         //
	ReleaseAfterMinutes any         //
	Settings            any         //
	Revision            any         //
	TaskSeq             any         //
	EventSeq            any         //
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
}
