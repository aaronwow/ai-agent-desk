// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// UserSessionDao is the data access object for the table user_session.
type UserSessionDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  UserSessionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// UserSessionColumns defines and stores column names for the table user_session.
type UserSessionColumns struct {
	TokenDigest string //
	UserId      string //
	ExpiresAt   string //
	CreatedAt   string //
}

// userSessionColumns holds the columns for the table user_session.
var userSessionColumns = UserSessionColumns{
	TokenDigest: "token_digest",
	UserId:      "user_id",
	ExpiresAt:   "expires_at",
	CreatedAt:   "created_at",
}

// NewUserSessionDao creates and returns a new DAO object for table data access.
func NewUserSessionDao(handlers ...gdb.ModelHandler) *UserSessionDao {
	return &UserSessionDao{
		group:    "default",
		table:    "user_session",
		columns:  userSessionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *UserSessionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *UserSessionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *UserSessionDao) Columns() UserSessionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *UserSessionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *UserSessionDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *UserSessionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
