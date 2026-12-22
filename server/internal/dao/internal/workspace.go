// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// WorkspaceDao is the data access object for the table workspace.
type WorkspaceDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  WorkspaceColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// WorkspaceColumns defines and stores column names for the table workspace.
type WorkspaceColumns struct {
	Id        string //
	Name      string //
	CreatedAt string //
}

// workspaceColumns holds the columns for the table workspace.
var workspaceColumns = WorkspaceColumns{
	Id:        "id",
	Name:      "name",
	CreatedAt: "created_at",
}

// NewWorkspaceDao creates and returns a new DAO object for table data access.
func NewWorkspaceDao(handlers ...gdb.ModelHandler) *WorkspaceDao {
	return &WorkspaceDao{
		group:    "default",
		table:    "workspace",
		columns:  workspaceColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *WorkspaceDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *WorkspaceDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *WorkspaceDao) Columns() WorkspaceColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *WorkspaceDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *WorkspaceDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *WorkspaceDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
