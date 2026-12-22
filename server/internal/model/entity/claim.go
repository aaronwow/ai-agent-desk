// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Claim is the golang structure for table claim.
type Claim struct {
	Id         string      `json:"id"         orm:"id"          ` //
	ProjectId  int64       `json:"projectId"  orm:"project_id"  ` //
	TaskId     int64       `json:"taskId"     orm:"task_id"     ` //
	Batch      int         `json:"batch"      orm:"batch"       ` //
	Holder     string      `json:"holder"     orm:"holder"      ` //
	OfferedBy  string      `json:"offeredBy"  orm:"offered_by"  ` //
	StartedAt  *gtime.Time `json:"startedAt"  orm:"started_at"  ` //
	LeaseUntil *gtime.Time `json:"leaseUntil" orm:"lease_until" ` //
	RemindedAt *gtime.Time `json:"remindedAt" orm:"reminded_at" ` //
	EndedAt    *gtime.Time `json:"endedAt"    orm:"ended_at"    ` //
	EndReason  string      `json:"endReason"  orm:"end_reason"  ` //
	CreatedAt  *gtime.Time `json:"createdAt"  orm:"created_at"  ` //
}
