// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// WorkNoteDao is the data access object for the table work_note.
type WorkNoteDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  WorkNoteColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// WorkNoteColumns defines and stores column names for the table work_note.
type WorkNoteColumns struct {
	Id        string //
	ProjectId string //
	TaskId    string //
	EventSeq  string //
	Author    string //
	Done      string //
	Why       string //
	Version   string //
	Blocked   string //
	NextStep  string //
	CreatedAt string //
}

// workNoteColumns holds the columns for the table work_note.
var workNoteColumns = WorkNoteColumns{
	Id:        "id",
	ProjectId: "project_id",
	TaskId:    "task_id",
	EventSeq:  "event_seq",
	Author:    "author",
	Done:      "done",
	Why:       "why",
	Version:   "version",
	Blocked:   "blocked",
	NextStep:  "next_step",
	CreatedAt: "created_at",
}

// NewWorkNoteDao creates and returns a new DAO object for table data access.
func NewWorkNoteDao(handlers ...gdb.ModelHandler) *WorkNoteDao {
	return &WorkNoteDao{
		group:    "default",
		table:    "work_note",
		columns:  workNoteColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *WorkNoteDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *WorkNoteDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *WorkNoteDao) Columns() WorkNoteColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *WorkNoteDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *WorkNoteDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *WorkNoteDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
