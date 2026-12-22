// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TaskGroupDao is the data access object for the table task_group.
type TaskGroupDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  TaskGroupColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// TaskGroupColumns defines and stores column names for the table task_group.
type TaskGroupColumns struct {
	ProjectId string //
	Key       string //
	Title     string //
	Rank      string //
	Goal      string //
	CreatedAt string //
	UpdatedAt string //
}

// taskGroupColumns holds the columns for the table task_group.
var taskGroupColumns = TaskGroupColumns{
	ProjectId: "project_id",
	Key:       "key",
	Title:     "title",
	Rank:      "rank",
	Goal:      "goal",
	CreatedAt: "created_at",
	UpdatedAt: "updated_at",
}

// NewTaskGroupDao creates and returns a new DAO object for table data access.
func NewTaskGroupDao(handlers ...gdb.ModelHandler) *TaskGroupDao {
	return &TaskGroupDao{
		group:    "default",
		table:    "task_group",
		columns:  taskGroupColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TaskGroupDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TaskGroupDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TaskGroupDao) Columns() TaskGroupColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TaskGroupDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TaskGroupDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TaskGroupDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
