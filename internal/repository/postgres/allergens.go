package postgres

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (r *PostgresRepository) ListAllergens(ctx context.Context, f entity.AllergenFilter) ([]entity.Allergen, error) {
	order := map[string]string{
		"":      "name ASC, id ASC",
		"name":  "name ASC, id ASC",
		"-name": "name DESC, id ASC",
	}[f.Sort]
	if order == "" {
		return nil, errs.ErrInvalid
	}
	query := `
		SELECT id, name
		FROM allergens
		WHERE $1 = '' OR strpos(lower(name), lower($1)) > 0
		ORDER BY ` + order + `
		LIMIT $2 OFFSET $3
	`
	items := make([]allergenRow, 0)
	err := r.db.SelectContext(ctx, &items, query, f.Search, f.Limit, (f.Page-1)*f.Limit)
	if err != nil {
		return nil, fmt.Errorf("postgres.ListAllergens.select: %w", err)
	}
	return convertSlice(items, allergenRow.toEntity), nil
}

func (r *PostgresRepository) GetAllergen(ctx context.Context, id int64) (entity.Allergen, error) {
	const query = `
		SELECT id, name
		FROM allergens
		WHERE id = $1
	`
	var item allergenRow
	err := r.db.GetContext(ctx, &item, query, id)
	if err != nil {
		return entity.Allergen{}, fmt.Errorf("postgres.GetAllergen.select: %w", notFound(err))
	}
	return item.toEntity(), nil
}

func (r *PostgresRepository) CreateAllergen(ctx context.Context, in entity.AllergenInput) (entity.Allergen, error) {
	const query = `
		INSERT INTO allergens (name)
		VALUES ($1)
		RETURNING id, name
	`
	var item allergenRow
	err := r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		return sqlx.GetContext(ctx, tx, &item, query, in.Name)
	})
	if err != nil {
		return entity.Allergen{}, fmt.Errorf("postgres.CreateAllergen.insert: %w", writeError(err, errs.ErrInvalid))
	}
	return item.toEntity(), nil
}

func (r *PostgresRepository) UpdateAllergen(ctx context.Context, id int64, in entity.AllergenInput) (entity.Allergen, error) {
	const query = `
		UPDATE allergens
		SET name = $2
		WHERE id = $1
		RETURNING id, name
	`
	var item allergenRow
	err := r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		return sqlx.GetContext(ctx, tx, &item, query, id, in.Name)
	})
	if err != nil {
		return entity.Allergen{}, fmt.Errorf("postgres.UpdateAllergen.update: %w", writeError(notFound(err), errs.ErrInvalid))
	}
	return item.toEntity(), nil
}

func (r *PostgresRepository) DeleteAllergen(ctx context.Context, id int64) error {
	const query = `DELETE FROM allergens WHERE id = $1 RETURNING id`
	err := r.writeWithAudit(ctx, func(tx *sqlx.Tx) error {
		return tx.QueryRowxContext(ctx, query, id).Scan(&id)
	})
	if err != nil {
		return fmt.Errorf("postgres.DeleteAllergen.delete: %w", writeError(notFound(err), errs.ErrAllergenInUse))
	}
	return nil
}
