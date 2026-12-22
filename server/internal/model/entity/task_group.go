// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TaskGroup is the golang structure for table task_group.
type TaskGroup struct {
	ProjectId int64       `json:"projectId" orm:"project_id" ` //
	Key       string      `json:"key"       orm:"key"        ` //
	Title     string      `json:"title"     orm:"title"      ` //
	Rank      int         `json:"rank"      orm:"rank"       ` //
	Goal      string      `json:"goal"      orm:"goal"       ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
	UpdatedAt *gtime.Time `json:"updatedAt" orm:"updated_at" ` //
}
