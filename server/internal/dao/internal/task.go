// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TaskDao is the data access object for the table task.
type TaskDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  TaskColumns        // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// TaskColumns defines and stores column names for the table task.
type TaskColumns struct {
	Id             string //
	ProjectId      string //
	Key            string //
	Type           string //
	Title          string //
	Goal           string //
	Acceptance     string //
	NextStep       string //
	Status         string //
	Stage          string //
	Holder         string //
	Batch          string //
	Tier           string //
	GroupKey       string //
	Position       string //
	PriorityReason string //
	Level          string //
	LevelNote      string //
	DueOn          string //
	Fields         string //
	Revision       string //
	CreatedBy      string //
	CreatedAt      string //
	UpdatedAt      string //
}

// taskColumns holds the columns for the table task.
var taskColumns = TaskColumns{
	Id:             "id",
	ProjectId:      "project_id",
	Key:            "key",
	Type:           "type",
	Title:          "title",
	Goal:           "goal",
	Acceptance:     "acceptance",
	NextStep:       "next_step",
	Status:         "status",
	Stage:          "stage",
	Holder:         "holder",
	Batch:          "batch",
	Tier:           "tier",
	GroupKey:       "group_key",
	Position:       "position",
	PriorityReason: "priority_reason",
	Level:          "level",
	LevelNote:      "level_note",
	DueOn:          "due_on",
	Fields:         "fields",
	Revision:       "revision",
	CreatedBy:      "created_by",
	CreatedAt:      "created_at",
	UpdatedAt:      "updated_at",
}

// NewTaskDao creates and returns a new DAO object for table data access.
func NewTaskDao(handlers ...gdb.ModelHandler) *TaskDao {
	return &TaskDao{
		group:    "default",
		table:    "task",
		columns:  taskColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TaskDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TaskDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TaskDao) Columns() TaskColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TaskDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TaskDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TaskDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
