package analytics

import (
	"fmt"
	"time"

	"project/internal/domain/errs"
	"project/internal/services/dishrules"
)

func reportPeriod(fromRaw, toRaw string, now time.Time) (time.Time, time.Time, error) {
	today := dishrules.MoscowDay(now)
	to := today

	if toRaw != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, toRaw, today.Location())
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("analytics.period.to: %w", errs.ErrInvalid)
		}
		to = parsed
	}

	from := to.AddDate(0, 0, -29)

	if fromRaw != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, fromRaw, today.Location())
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("analytics.period.from: %w", errs.ErrInvalid)
		}
		from = parsed
	}

	if from.After(to) {
		return time.Time{}, time.Time{}, fmt.Errorf("analytics.period.range: %w", errs.ErrInvalid)
	}

	return from, to, nil
}
