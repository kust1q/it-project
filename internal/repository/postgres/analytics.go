package postgres

import (
	"context"
	"fmt"
	"time"

	"project/internal/domain/entity"
)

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
