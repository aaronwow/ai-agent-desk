// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ClaimDao is the data access object for the table claim.
type ClaimDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ClaimColumns       // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ClaimColumns defines and stores column names for the table claim.
type ClaimColumns struct {
	Id         string //
	ProjectId  string //
	TaskId     string //
	Batch      string //
	Holder     string //
	OfferedBy  string //
	StartedAt  string //
	LeaseUntil string //
	RemindedAt string //
	EndedAt    string //
	EndReason  string //
	CreatedAt  string //
}

// claimColumns holds the columns for the table claim.
var claimColumns = ClaimColumns{
	Id:         "id",
	ProjectId:  "project_id",
	TaskId:     "task_id",
	Batch:      "batch",
	Holder:     "holder",
	OfferedBy:  "offered_by",
	StartedAt:  "started_at",
	LeaseUntil: "lease_until",
	RemindedAt: "reminded_at",
	EndedAt:    "ended_at",
	EndReason:  "end_reason",
	CreatedAt:  "created_at",
}

// NewClaimDao creates and returns a new DAO object for table data access.
func NewClaimDao(handlers ...gdb.ModelHandler) *ClaimDao {
	return &ClaimDao{
		group:    "default",
		table:    "claim",
		columns:  claimColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ClaimDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ClaimDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ClaimDao) Columns() ClaimColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ClaimDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ClaimDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *ClaimDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
