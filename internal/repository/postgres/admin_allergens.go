package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

type AllergenRepository struct {
	db sqlx.ExtContext
}

func NewAllergenRepository(db sqlx.ExtContext) *AllergenRepository {
	return &AllergenRepository{db: db}
}

func allergenError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errs.ErrNotFound
	}
	var e *pq.Error
	if errors.As(err, &e) {
		switch {
		case e.Code == "23505" && e.Constraint == "allergens_name_key":
			return errs.ErrAllergenName
		case e.Code == "23503" && e.Constraint == "ingredient_allergens_allergen_id_fkey":
			return errs.ErrAllergenUsed
		case e.Code == "23514" && e.Constraint == "allergens_name_check":
			return errs.ErrInvalid
		}
	}
	return err
}

func (r *AllergenRepository) Allergens(
	ctx context.Context,
	f entity.AllergenFilter,
) ([]entity.Allergen, error) {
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
	items := make([]entity.Allergen, 0)
	err := sqlx.SelectContext(ctx, r.db, &items, query,
		f.Search, f.Limit, (f.Page-1)*f.Limit)
	return items, err
}

func (r *AllergenRepository) Allergen(ctx context.Context, id int64) (entity.Allergen, error) {
	const query = `
		SELECT id, name
		FROM allergens
		WHERE id = $1
	`
	var item entity.Allergen
	err := sqlx.GetContext(ctx, r.db, &item, query, id)
	return item, allergenError(err)
}

func (r *AllergenRepository) CreateAllergen(
	ctx context.Context,
	in entity.AllergenInput,
) (entity.Allergen, error) {
	const query = `
		INSERT INTO allergens (name)
		VALUES ($1)
		RETURNING id, name
	`
	var item entity.Allergen
	err := catalogWrite(ctx, r.db, func(tx sqlx.ExtContext) error {
		return sqlx.GetContext(ctx, tx, &item, query, in.Name)
	})
	return item, allergenError(err)
}

func (r *AllergenRepository) UpdateAllergen(
	ctx context.Context,
	id int64,
	in entity.AllergenInput,
) (entity.Allergen, error) {
	const query = `
		UPDATE allergens
		SET name = $2
		WHERE id = $1
		RETURNING id, name
	`
	var item entity.Allergen
	err := catalogWrite(ctx, r.db, func(tx sqlx.ExtContext) error {
		return sqlx.GetContext(ctx, tx, &item, query, id, in.Name)
	})
	return item, allergenError(err)
}

func (r *AllergenRepository) DeleteAllergen(ctx context.Context, id int64) error {
	const query = `
		DELETE FROM allergens
		WHERE id = $1
	`
	return allergenError(catalogWrite(ctx, r.db, func(tx sqlx.ExtContext) error {
		result, err := tx.ExecContext(ctx, query, id)
		if err != nil {
			return allergenError(err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.ErrNotFound
		}
		return nil
	}))
}
