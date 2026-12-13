package postgres

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (r *PostgresRepository) writeWithAudit(ctx context.Context, write func(*sqlx.Tx) error) error {
	id, ok := entity.AdminID(ctx)
	if !ok {
		return errs.ErrUnauthorized
	}
	tx, err := beginAuditTx(ctx, r.db, id)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func beginAuditTx(ctx context.Context, db *sqlx.DB, adminID int64) (*sqlx.Tx, error) {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT set_config('app.current_admin_id',$1,true)`, fmt.Sprint(adminID)); err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}
