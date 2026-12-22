// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Project is the golang structure for table project.
type Project struct {
	Id                  int64       `json:"id"                  orm:"id"                    ` //
	WorkspaceId         int64       `json:"workspaceId"         orm:"workspace_id"          ` //
	Key                 string      `json:"key"                 orm:"key"                   ` //
	Name                string      `json:"name"                orm:"name"                  ` //
	Brief               string      `json:"brief"               orm:"brief"                 ` //
	IsArchived          bool        `json:"isArchived"          orm:"is_archived"           ` //
	LeaseMinutes        int         `json:"leaseMinutes"        orm:"lease_minutes"         ` //
	ReleaseAfterMinutes int         `json:"releaseAfterMinutes" orm:"release_after_minutes" ` //
	Settings            string      `json:"settings"            orm:"settings"              ` //
	Revision            int         `json:"revision"            orm:"revision"              ` //
	TaskSeq             int64       `json:"taskSeq"             orm:"task_seq"              ` //
	EventSeq            int64       `json:"eventSeq"            orm:"event_seq"             ` //
	CreatedAt           *gtime.Time `json:"createdAt"           orm:"created_at"            ` //
	UpdatedAt           *gtime.Time `json:"updatedAt"           orm:"updated_at"            ` //
}
