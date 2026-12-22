// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Artifact is the golang structure of table artifact for DAO operations like Where/Data.
type Artifact struct {
	g.Meta    `orm:"table:artifact, do:true"`
	Id        any         //
	ProjectId any         //
	TaskId    any         //
	NoteId    any         //
	Kind      any         //
	Ref       any         //
	Purpose   any         //
	Digest    any         //
	CreatedAt *gtime.Time //
}
