// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentToken is the golang structure of table agent_token for DAO operations like Where/Data.
type AgentToken struct {
	g.Meta      `orm:"table:agent_token, do:true"`
	Id          any         //
	AgentId     any         //
	TokenDigest any         //
	Hint        any         //
	ExpiresAt   *gtime.Time //
	RevokedAt   *gtime.Time //
	CreatedAt   *gtime.Time //
}
