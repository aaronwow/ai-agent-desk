// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AppUser is the golang structure for table app_user.
type AppUser struct {
	Id        int64       `json:"id"        orm:"id"         ` //
	Email     string      `json:"email"     orm:"email"      ` //
	Name      string      `json:"name"      orm:"name"       ` //
	IsActive  bool        `json:"isActive"  orm:"is_active"  ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
