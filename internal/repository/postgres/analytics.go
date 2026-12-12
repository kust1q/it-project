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
