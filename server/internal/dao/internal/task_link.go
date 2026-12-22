// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TaskLinkDao is the data access object for the table task_link.
type TaskLinkDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  TaskLinkColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// TaskLinkColumns defines and stores column names for the table task_link.
type TaskLinkColumns struct {
	ProjectId string //
	TaskId    string //
	TargetId  string //
	Kind      string //
	CreatedAt string //
}

// taskLinkColumns holds the columns for the table task_link.
var taskLinkColumns = TaskLinkColumns{
	ProjectId: "project_id",
	TaskId:    "task_id",
	TargetId:  "target_id",
	Kind:      "kind",
	CreatedAt: "created_at",
}

// NewTaskLinkDao creates and returns a new DAO object for table data access.
func NewTaskLinkDao(handlers ...gdb.ModelHandler) *TaskLinkDao {
	return &TaskLinkDao{
		group:    "default",
		table:    "task_link",
		columns:  taskLinkColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TaskLinkDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TaskLinkDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TaskLinkDao) Columns() TaskLinkColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TaskLinkDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TaskLinkDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TaskLinkDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
