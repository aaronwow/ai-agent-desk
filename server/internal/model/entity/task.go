// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Task is the golang structure for table task.
type Task struct {
	Id             int64       `json:"id"             orm:"id"              ` //
	ProjectId      int64       `json:"projectId"      orm:"project_id"      ` //
	Key            string      `json:"key"            orm:"key"             ` //
	Type           string      `json:"type"           orm:"type"            ` //
	Title          string      `json:"title"          orm:"title"           ` //
	Goal           string      `json:"goal"           orm:"goal"            ` //
	Acceptance     string      `json:"acceptance"     orm:"acceptance"      ` //
	NextStep       string      `json:"nextStep"       orm:"next_step"       ` //
	Status         string      `json:"status"         orm:"status"          ` //
	Stage          string      `json:"stage"          orm:"stage"           ` //
	Holder         string      `json:"holder"         orm:"holder"          ` //
	Batch          int         `json:"batch"          orm:"batch"           ` //
	Tier           string      `json:"tier"           orm:"tier"            ` //
	GroupKey       string      `json:"groupKey"       orm:"group_key"       ` //
	Position       int         `json:"position"       orm:"position"        ` //
	PriorityReason string      `json:"priorityReason" orm:"priority_reason" ` //
	Level          string      `json:"level"          orm:"level"           ` //
	LevelNote      string      `json:"levelNote"      orm:"level_note"      ` //
	DueOn          *gtime.Time `json:"dueOn"          orm:"due_on"          ` //
	Fields         string      `json:"fields"         orm:"fields"          ` //
	Revision       int         `json:"revision"       orm:"revision"        ` //
	CreatedBy      string      `json:"createdBy"      orm:"created_by"      ` //
	CreatedAt      *gtime.Time `json:"createdAt"      orm:"created_at"      ` //
	UpdatedAt      *gtime.Time `json:"updatedAt"      orm:"updated_at"      ` //
}
