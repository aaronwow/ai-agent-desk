// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Workspace is the golang structure for table workspace.
type Workspace struct {
	Id        int64       `json:"id"        orm:"id"         ` //
	Name      string      `json:"name"      orm:"name"       ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
