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

type CategoryRepository struct {
	db *sqlx.DB
}

func NewCategoryRepository(db *sqlx.DB) *CategoryRepository {
	return &CategoryRepository{db: db}
}

func categoryError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errs.ErrNotFound
	}

	var e *pq.Error

	if errors.As(err, &e) {
		switch {
		case e.Code == "23505" && e.Constraint == "categories_name_key":
			return errs.ErrCategoryName
		case e.Code == "23503" && e.Constraint == "dishes_category_id_fkey":
			return errs.ErrCategoryUsed
		case e.Code == "23514" || e.Code == "22003":
			return errs.ErrInvalid
		}
	}

	return err
}

func (r *CategoryRepository) Categories(
	ctx context.Context,
	f entity.CategoryFilter,
) ([]entity.Category, error) {
	order := map[string]string{
		"":          "position ASC, id ASC",
		"position":  "position ASC, id ASC",
		"-position": "position DESC, id ASC",
		"name":      "name ASC, id ASC",
		"-name":     "name DESC, id ASC",
	}[f.Sort]

	if order == "" {
		return nil, errs.ErrInvalid
	}

	query := `
		SELECT id, name, position
		FROM categories
		WHERE strpos(lower(name), lower($1)) > 0
		   OR $1 = ''
		ORDER BY ` + order + `
		LIMIT $2 OFFSET $3
	`

	items := make([]entity.Category, 0)
	offset := (f.Page - 1) * f.Limit

	err := r.db.SelectContext(
		ctx,
		&items,
		query,
		f.Search,
		f.Limit,
		offset,
	)

	return items, err
}

func (r *CategoryRepository) Category(
	ctx context.Context,
	id int64,
) (entity.Category, error) {
	const query = `
		SELECT id, name, position
		FROM categories
		WHERE id = $1
	`

	var c entity.Category

	err := r.db.GetContext(ctx, &c, query, id)

	return c, categoryError(err)
}

func (r *CategoryRepository) CreateCategory(
	ctx context.Context,
	in entity.CategoryInput,
) (entity.Category, error) {
	const query = `
		INSERT INTO categories (name, position)
		VALUES ($1, COALESCE($2, 0))
		RETURNING id, name, position
	`

	var c entity.Category

	err := r.db.GetContext(
		ctx,
		&c,
		query,
		in.Name,
		in.Position,
	)

	return c, categoryError(err)
}

func (r *CategoryRepository) UpdateCategory(
	ctx context.Context,
	id int64,
	in entity.CategoryInput,
) (entity.Category, error) {
	const query = `
		UPDATE categories
		SET name = COALESCE($2, name),
		    position = COALESCE($3, position)
		WHERE id = $1
		RETURNING id, name, position
	`

	var c entity.Category

	err := r.db.GetContext(
		ctx,
		&c,
		query,
		id,
		in.Name,
		in.Position,
	)

	return c, categoryError(err)
}

func (r *CategoryRepository) DeleteCategory(
	ctx context.Context,
	id int64,
) error {
	const query = `
		DELETE FROM categories
		WHERE id = $1
	`

	res, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return categoryError(err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return errs.ErrNotFound
	}

	return nil
}
