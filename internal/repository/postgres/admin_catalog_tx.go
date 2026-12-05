package postgres

import (
	"context"

	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func catalogWrite(ctx context.Context, db sqlx.ExtContext, write func(sqlx.ExtContext) error) error {
	if tx, ok := db.(*sqlx.Tx); ok {
		return write(tx)
	}
	connection, ok := db.(*sqlx.DB)
	if !ok {
		return errs.ErrInvalid
	}
	id, ok := entity.AdminID(ctx)
	if !ok {
		return errs.ErrUnauthorized
	}
	tx, err := beginAdmin(ctx, connection, id)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}
