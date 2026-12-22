// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ArtifactDao is the data access object for the table artifact.
type ArtifactDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ArtifactColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ArtifactColumns defines and stores column names for the table artifact.
type ArtifactColumns struct {
	Id        string //
	ProjectId string //
	TaskId    string //
	NoteId    string //
	Kind      string //
	Ref       string //
	Purpose   string //
	Digest    string //
	CreatedAt string //
}

// artifactColumns holds the columns for the table artifact.
var artifactColumns = ArtifactColumns{
	Id:        "id",
	ProjectId: "project_id",
	TaskId:    "task_id",
	NoteId:    "note_id",
	Kind:      "kind",
	Ref:       "ref",
	Purpose:   "purpose",
	Digest:    "digest",
	CreatedAt: "created_at",
}

// NewArtifactDao creates and returns a new DAO object for table data access.
func NewArtifactDao(handlers ...gdb.ModelHandler) *ArtifactDao {
	return &ArtifactDao{
		group:    "default",
		table:    "artifact",
		columns:  artifactColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ArtifactDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ArtifactDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ArtifactDao) Columns() ArtifactColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ArtifactDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ArtifactDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ArtifactDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
