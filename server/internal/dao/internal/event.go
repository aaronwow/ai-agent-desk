// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// EventDao is the data access object for the table event.
type EventDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  EventColumns       // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// EventColumns defines and stores column names for the table event.
type EventColumns struct {
	ProjectId  string //
	Seq        string //
	TaskId     string //
	Action     string //
	Actor      string //
	OnBehalfOf string //
	Batch      string //
	Revision   string //
	Detail     string //
	Data       string //
	CreatedAt  string //
}

// eventColumns holds the columns for the table event.
var eventColumns = EventColumns{
	ProjectId:  "project_id",
	Seq:        "seq",
	TaskId:     "task_id",
	Action:     "action",
	Actor:      "actor",
	OnBehalfOf: "on_behalf_of",
	Batch:      "batch",
	Revision:   "revision",
	Detail:     "detail",
	Data:       "data",
	CreatedAt:  "created_at",
}

// NewEventDao creates and returns a new DAO object for table data access.
func NewEventDao(handlers ...gdb.ModelHandler) *EventDao {
	return &EventDao{
		group:    "default",
		table:    "event",
		columns:  eventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *EventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *EventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *EventDao) Columns() EventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *EventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *EventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *EventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
