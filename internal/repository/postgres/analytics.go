package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"project/internal/domain/entity"
)

func (r *PostgresRepository) RefreshDailyDishViews(ctx context.Context, day time.Time) error {
	var due bool
	if err := r.db.GetContext(ctx, &due, "SELECT refreshed_at < $1 FROM daily_dish_views_refresh WHERE singleton", day); err != nil {
		return fmt.Errorf("postgres.RefreshDailyDishViews.check: %w", err)
	}
	if !due {
		return nil
	}
	if _, err := r.db.ExecContext(ctx, "CALL refresh_daily_dish_views()"); err != nil {
		return fmt.Errorf("postgres.RefreshDailyDishViews.refresh: %w", err)
	}
	return nil
}

func (r *PostgresRepository) GetDishViewsReport(
	ctx context.Context,
	filter entity.DishViewsFilter,
) (entity.DishViewsReport, error) {
	const query = `
		SELECT d.period_start, d.period_end,
		       d.views, d.unique_dishes,
		       d.views_change, d.views_change_percent,
		       m.refreshed_at
		FROM report_dish_views_dynamics(
		    $1::date, $2::date, $3::text, $4::bigint
		) AS d
		CROSS JOIN daily_dish_views_refresh AS m
		WHERE m.singleton
		ORDER BY d.period_start`

	rows, err := r.db.QueryContext(ctx, query,
		filter.From.Format(time.DateOnly),
		filter.To.Format(time.DateOnly),
		filter.Grain,
		filter.DishID,
	)
	if err != nil {
		return entity.DishViewsReport{}, fmt.Errorf("postgres.GetDishViewsReport.query: %w", err)
	}
	defer rows.Close()

	report := entity.DishViewsReport{}
	for rows.Next() {
		var period entity.DishViewsPeriod
		if err := rows.Scan(
			&period.Start,
			&period.End,
			&period.Views,
			&period.UniqueDishes,
			&period.Change,
			&period.ChangePercent,
			&report.RefreshedAt,
		); err != nil {
			return entity.DishViewsReport{}, fmt.Errorf("postgres.GetDishViewsReport.scan: %w", err)
		}
		report.Periods = append(report.Periods, period)
	}
	if err := rows.Err(); err != nil {
		return entity.DishViewsReport{}, fmt.Errorf("postgres.GetDishViewsReport.rows: %w", err)
	}
	if len(report.Periods) == 0 {
		return entity.DishViewsReport{}, fmt.Errorf("postgres.GetDishViewsReport: no periods or refresh metadata")
	}

	return report, nil
}

func (r *PostgresRepository) GetDishPopularityReport(
	ctx context.Context,
	filter entity.DishPopularityFilter,
) ([]entity.DishPopularityItem, error) {
	const overallQuery = `
		SELECT dish_id, dish_name,
		       category_id, category_name,
		       dish_status, views,
		       view_share_percent, rank_position,
		       NULL::bigint AS category_views
		FROM report_dish_popularity(
		    $1::timestamptz, $2::timestamptz,
		    $3::bigint, $4::text
		)
		ORDER BY rank_position, dish_id`

	const categoryQuery = `
		SELECT dish_id, dish_name,
		       category_id, category_name,
		       dish_status, views,
		       category_share_percent, rank_in_category,
		       category_views::bigint
		FROM report_category_popularity(
		    $1::timestamptz, $2::timestamptz,
		    $5::bigint, $3::bigint, $4::text
		)
		ORDER BY category_name, category_id,
		         rank_in_category, dish_id`

	query := overallQuery
	args := []any{
		filter.From,
		filter.ToExclusive,
		filter.CategoryID,
		filter.Status,
	}

	if filter.MinCategoryViews != nil {
		query = categoryQuery
		args = append(args, *filter.MinCategoryViews)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres.GetDishPopularityReport.query: %w", err)
	}
	defer rows.Close()

	items := make([]entity.DishPopularityItem, 0)
	for rows.Next() {
		var item entity.DishPopularityItem
		if err := rows.Scan(
			&item.DishID,
			&item.DishName,
			&item.CategoryID,
			&item.CategoryName,
			&item.DishStatus,
			&item.Views,
			&item.ViewSharePercent,
			&item.RankPosition,
			&item.CategoryViews,
		); err != nil {
			return nil, fmt.Errorf("postgres.GetDishPopularityReport.scan: %w", err)
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres.GetDishPopularityReport.rows: %w", err)
	}

	return items, nil
}

func (r *PostgresRepository) GetMenuCompositionReport(
	ctx context.Context,
	filter entity.MenuCompositionFilter,
) ([]entity.MenuCompositionItem, error) {
	const query = `
		SELECT dish_id, dish_name,
		       category_id, category_name,
		       portion_weight, calories,
		       protein, fat, carbohydrates,
		       is_manual, dish_status, allergens
		FROM report_menu_composition(
		    $1::bigint,
		    $2::numeric,
		    $3::numeric,
		    $4::bigint,
		    $5::text
		)
		ORDER BY category_name, dish_name, dish_id`

	rows, err := r.db.QueryContext(ctx, query,
		filter.CategoryID,
		filter.MinCalories,
		filter.MaxCalories,
		filter.AllergenID,
		filter.Status,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres.GetMenuCompositionReport.query: %w", err)
	}
	defer rows.Close()

	items := make([]entity.MenuCompositionItem, 0)

	for rows.Next() {
		var item entity.MenuCompositionItem
		var allergensJSON []byte

		if err := rows.Scan(
			&item.DishID,
			&item.DishName,
			&item.CategoryID,
			&item.CategoryName,
			&item.PortionWeight,
			&item.Calories,
			&item.Protein,
			&item.Fat,
			&item.Carbohydrates,
			&item.IsManual,
			&item.DishStatus,
			&allergensJSON,
		); err != nil {
			return nil, fmt.Errorf("postgres.GetMenuCompositionReport.scan: %w", err)
		}

		var allergens []allergenRow
		if err := json.Unmarshal(allergensJSON, &allergens); err != nil {
			return nil, fmt.Errorf("postgres.GetMenuCompositionReport.allergens: %w", err)
		}

		item.Allergens = convertSlice(allergens, allergenRow.toEntity)
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres.GetMenuCompositionReport.rows: %w", err)
	}

	return items, nil
}

func (r *PostgresRepository) GetAllergenPrevalenceReport(
	ctx context.Context,
	filter entity.AllergenPrevalenceFilter,
) ([]entity.AllergenPrevalenceItem, error) {
	const query = `
		SELECT allergen_id, allergen_name,
		       ingredient_count, dish_count,
		       menu_dish_count, dish_share_percent
		FROM report_allergen_prevalence(
		    $1::bigint, $2::text, $3::bigint
		)
		ORDER BY allergen_name, allergen_id`

	rows, err := r.db.QueryContext(ctx, query,
		filter.CategoryID,
		filter.Status,
		filter.AllergenID,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres.GetAllergenPrevalenceReport.query: %w", err)
	}
	defer rows.Close()

	items := make([]entity.AllergenPrevalenceItem, 0)

	for rows.Next() {
		var item entity.AllergenPrevalenceItem

		if err := rows.Scan(
			&item.AllergenID,
			&item.AllergenName,
			&item.IngredientCount,
			&item.DishCount,
			&item.MenuDishCount,
			&item.DishSharePercent,
		); err != nil {
			return nil, fmt.Errorf("postgres.GetAllergenPrevalenceReport.scan: %w", err)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres.GetAllergenPrevalenceReport.rows: %w", err)
	}

	return items, nil
}

func (r *PostgresRepository) GetIngredientUsageReport(
	ctx context.Context,
	filter entity.IngredientUsageFilter,
) ([]entity.IngredientUsageItem, error) {
	const query = `
		SELECT ingredient_id, ingredient_name,
		       dish_count, dishes
		FROM report_ingredient_usage(
		    $1::bigint, $2::bigint, $3::boolean
		)
		ORDER BY ingredient_name, ingredient_id`

	rows, err := r.db.QueryContext(ctx, query,
		filter.CategoryID,
		filter.IngredientID,
		filter.OnlyUnused,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres.GetIngredientUsageReport.query: %w", err)
	}
	defer rows.Close()

	items := make([]entity.IngredientUsageItem, 0)

	for rows.Next() {
		var item entity.IngredientUsageItem
		var dishesJSON []byte

		if err := rows.Scan(
			&item.IngredientID,
			&item.IngredientName,
			&item.DishCount,
			&dishesJSON,
		); err != nil {
			return nil, fmt.Errorf("postgres.GetIngredientUsageReport.scan: %w", err)
		}

		var dishes []ingredientUsageDishRow
		if err := json.Unmarshal(dishesJSON, &dishes); err != nil {
			return nil, fmt.Errorf("postgres.GetIngredientUsageReport.dishes: %w", err)
		}

		item.Dishes = convertSlice(dishes, ingredientUsageDishRow.toEntity)
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres.GetIngredientUsageReport.rows: %w", err)
	}

	return items, nil
}

func (r *PostgresRepository) GetChangeHistoryReport(
	ctx context.Context,
	filter entity.ChangeHistoryFilter,
) ([]entity.ChangeHistoryItem, error) {
	const query = `
		SELECT audit_id, changed_at,
		       admin_id, admin_login,
		       entity_type, entity_id,
		       operation, old_data, new_data
		FROM report_change_history(
		    $1::timestamptz,
		    $2::timestamptz,
		    $3::bigint,
		    NULLIF($4::text, ''),
		    $5::bigint,
		    NULLIF($6::text, '')
		)
		ORDER BY changed_at DESC, audit_id DESC
		LIMIT $7 OFFSET $8`

	offset := (filter.Page - 1) * filter.Limit

	rows, err := r.db.QueryContext(ctx, query,
		filter.From,
		filter.ToExclusive,
		filter.AdminID,
		filter.EntityType,
		filter.EntityID,
		filter.Operation,
		filter.Limit,
		offset,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres.GetChangeHistoryReport.query: %w", err)
	}
	defer rows.Close()

	items := make([]entity.ChangeHistoryItem, 0)

	for rows.Next() {
		var item entity.ChangeHistoryItem

		if err := rows.Scan(
			&item.AuditID,
			&item.ChangedAt,
			&item.AdminID,
			&item.AdminLogin,
			&item.EntityType,
			&item.EntityID,
			&item.Operation,
			&item.OldData,
			&item.NewData,
		); err != nil {
			return nil, fmt.Errorf("postgres.GetChangeHistoryReport.scan: %w", err)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres.GetChangeHistoryReport.rows: %w", err)
	}

	return items, nil
}
