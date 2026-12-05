package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func NewDishRepository(db *sqlx.DB) *DishRepository { return &DishRepository{db: db} }

func dbError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errs.ErrNotFound
	}
	var e *pq.Error
	if errors.As(err, &e) {
		switch e.Code {
		case "23503":
			if e.Constraint == "dish_ingredients_ingredient_id_fkey" {
				return errs.ErrUnknownIngredient
			}
			return fmt.Errorf("%w: %s", errs.ErrInvalid, e.Message)
		case "23514", "22003", "23502":
			return fmt.Errorf("%w: %s", errs.ErrInvalid, e.Message)
		case "23505":
			return fmt.Errorf("%w: %s", errs.ErrConflict, e.Message)
		}
	}
	return err
}

func managedDishJSON() string {
	return `(` + dishJSON + `) || jsonb_build_object('is_archived',d.is_archived,'stopped_until',d.stopped_until,'created_at',d.created_at,'signature_since',d.signature_since)`
}

func (r *DishRepository) ListDishes(ctx context.Context, f entity.DishFilter) (entity.Page, error) {
	order := map[string]string{"name": "d.name ASC,d.id", "-name": "d.name DESC,d.id", "price": "d.price ASC,d.id", "-price": "d.price DESC,d.id", "newest": "d.created_at DESC,d.id"}[f.Sort]
	if order == "" {
		order = "d.id"
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+managedDishJSON()+` FROM dishes d `+discountJoin+` WHERE ($1::bigint=0 OR d.category_id=$1) AND ($2='' OR d.name ILIKE '%' || $2 || '%') AND ($3='' OR ($3='stopped' AND d.stopped_until>now()) OR ($3='archived' AND d.is_archived) OR ($3='active' AND NOT d.is_archived AND (d.stopped_until IS NULL OR d.stopped_until<=now()))) ORDER BY `+order+` LIMIT $4 OFFSET $5`, f.CategoryID, strings.TrimSpace(f.Search), f.Status, f.Limit, (f.Page-1)*f.Limit)
	if err != nil {
		return entity.Page{}, fmt.Errorf("postgres.ListDishes.query: %w", err)
	}
	defer rows.Close()
	page := entity.Page{Items: []entity.Dish{}, Page: f.Page, Limit: f.Limit}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return page, fmt.Errorf("postgres.ListDishes.scan: %w", err)
		}
		dish, err := decodeDish(raw)
		if err != nil {
			return page, fmt.Errorf("postgres.ListDishes.decode: %w", err)
		}
		page.Items = append(page.Items, dish)
	}
	if err := rows.Err(); err != nil {
		return page, fmt.Errorf("postgres.ListDishes.rows: %w", err)
	}
	return page, nil
}

func (r *DishRepository) GetDish(ctx context.Context, id int64) (entity.Dish, error) {
	var raw []byte
	err := r.db.QueryRowContext(ctx, `SELECT `+managedDishJSON()+` FROM dishes d `+discountJoin+` WHERE d.id=$1`, id).Scan(&raw)
	if err != nil {
		return entity.Dish{}, fmt.Errorf("postgres.GetDish.select: %w", dbError(err))
	}
	dish, err := decodeDish(raw)
	if err != nil {
		return entity.Dish{}, fmt.Errorf("postgres.GetDish.decode: %w", err)
	}
	return dish, nil
}

func beginAdmin(ctx context.Context, db *sqlx.DB, adminID int64) (*sqlx.Tx, error) {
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

func (r *DishRepository) SaveDish(ctx context.Context, adminID, id int64, d entity.Dish) (int64, error) {
	tx, err := beginAdmin(ctx, r.db, adminID)
	if err != nil {
		return 0, fmt.Errorf("postgres.SaveDish.begin: %w", err)
	}
	defer tx.Rollback()
	if id == 0 {
		desc := ""
		if d.Description != nil {
			desc = *d.Description
		}
		sig := false
		if d.IsSignature != nil {
			sig = *d.IsSignature
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO dishes(category_id,name,description,portion_weight,price,signature_since) VALUES($1,$2,$3,$4,$5,CASE WHEN $6 THEN now() ELSE NULL END) RETURNING id`, *d.CategoryID, strings.TrimSpace(*d.Name), desc, *d.PortionWeight, *d.Price, sig).Scan(&id)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE dishes SET category_id=COALESCE($2,category_id),name=COALESCE($3,name),description=COALESCE($4,description),portion_weight=COALESCE($5,portion_weight),price=COALESCE($6,price),signature_since=CASE WHEN $7::boolean IS NULL THEN signature_since WHEN $7 THEN COALESCE(signature_since,now()) ELSE NULL END WHERE id=$1 RETURNING id`, id, d.CategoryID, d.Name, d.Description, d.PortionWeight, d.Price, d.IsSignature).Scan(&id)
	}
	if err != nil {
		return 0, fmt.Errorf("postgres.SaveDish.save: %w", dbError(err))
	}
	if d.Ingredients != nil {
		if _, err = tx.ExecContext(ctx, `DELETE FROM dish_ingredients WHERE dish_id=$1`, id); err != nil {
			return 0, fmt.Errorf("postgres.SaveDish.clearIngredients: %w", dbError(err))
		}
		for _, i := range *d.Ingredients {
			if _, err = tx.ExecContext(ctx, `INSERT INTO dish_ingredients(dish_id,ingredient_id,weight) VALUES($1,$2,$3)`, id, i.ID, i.Weight); err != nil {
				return 0, fmt.Errorf("postgres.SaveDish.insertIngredient: %w", dbError(err))
			}
		}
	}
	if d.Nutrition != nil {
		n := d.Nutrition
		if n.IsManual {
			_, err = tx.ExecContext(ctx, `UPDATE dish_nutrition SET is_manual=true,calories=$2,protein=$3,fat=$4,carbohydrates=$5 WHERE dish_id=$1`, id, n.Calories, n.Protein, n.Fat, n.Carbohydrates)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE dish_nutrition SET is_manual=false WHERE dish_id=$1`, id)
		}
		if err != nil {
			return 0, fmt.Errorf("postgres.SaveDish.nutrition: %w", dbError(err))
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("postgres.SaveDish.commit: %w", dbError(err))
	}
	return id, nil
}

func (r *DishRepository) SetDishState(ctx context.Context, adminID, id int64, state string, value bool) error {
	tx, err := beginAdmin(ctx, r.db, adminID)
	if err != nil {
		return fmt.Errorf("postgres.SetDishState.begin: %w", err)
	}
	defer tx.Rollback()
	var q string
	switch state {
	case "stop":
		q = `UPDATE dishes SET stopped_until=CASE WHEN $2 THEN (date_trunc('day',now() AT TIME ZONE 'Europe/Moscow')+interval '1 day') AT TIME ZONE 'Europe/Moscow' ELSE NULL END WHERE id=$1`
	case "archive":
		q = `UPDATE dishes SET is_archived=$2 WHERE id=$1`
	default:
		return fmt.Errorf("postgres.SetDishState.state: %w", errs.ErrInvalid)
	}
	res, err := tx.ExecContext(ctx, q, id, value)
	if err != nil {
		return fmt.Errorf("postgres.SetDishState.update: %w", dbError(err))
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("postgres.SetDishState.rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("postgres.SetDishState.update: %w", errs.ErrNotFound)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("postgres.SetDishState.commit: %w", err)
	}
	return nil
}

func (r *DishRepository) DeleteDish(ctx context.Context, adminID, id int64) ([]string, error) {
	tx, err := beginAdmin(ctx, r.db, adminID)
	if err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.begin: %w", err)
	}
	defer tx.Rollback()
	var found int64
	if err = tx.GetContext(ctx, &found, `SELECT id FROM dishes WHERE id=$1 FOR UPDATE`, id); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.lock: %w", dbError(err))
	}
	keys := []string{}
	if err = tx.SelectContext(ctx, &keys, `SELECT object_key FROM dish_photos WHERE dish_id=$1`, id); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.photos: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM dishes WHERE id=$1`, id); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.delete: %w", dbError(err))
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("postgres.DeleteDish.commit: %w", err)
	}
	return keys, nil
}
