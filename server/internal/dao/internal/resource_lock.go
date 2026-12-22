// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ResourceLockDao is the data access object for the table resource_lock.
type ResourceLockDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  ResourceLockColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// ResourceLockColumns defines and stores column names for the table resource_lock.
type ResourceLockColumns struct {
	Id         string //
	ProjectId  string //
	ClaimId    string //
	Kind       string //
	ResKey     string //
	IsShared   string //
	ReleasedAt string //
	CreatedAt  string //
}

// resourceLockColumns holds the columns for the table resource_lock.
var resourceLockColumns = ResourceLockColumns{
	Id:         "id",
	ProjectId:  "project_id",
	ClaimId:    "claim_id",
	Kind:       "kind",
	ResKey:     "res_key",
	IsShared:   "is_shared",
	ReleasedAt: "released_at",
	CreatedAt:  "created_at",
}

// NewResourceLockDao creates and returns a new DAO object for table data access.
func NewResourceLockDao(handlers ...gdb.ModelHandler) *ResourceLockDao {
	return &ResourceLockDao{
		group:    "default",
		table:    "resource_lock",
		columns:  resourceLockColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ResourceLockDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ResourceLockDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ResourceLockDao) Columns() ResourceLockColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ResourceLockDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ResourceLockDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ResourceLockDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
