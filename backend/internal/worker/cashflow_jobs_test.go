package worker

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
)

func TestIsRuleDueOnDate(t *testing.T) {
	tests := []struct {
		name       string
		frequency  string
		billingDay int16
		startDate  time.Time
		targetDate time.Time
		want       bool
	}{
		{
			name:       "monthly billing_day 31 triggers on non-leap Feb 28",
			frequency:  "MONTHLY",
			billingDay: 31,
			startDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
			want:       true,
		},
		{
			name:       "monthly billing_day 31 does not trigger on non-leap Feb 27",
			frequency:  "MONTHLY",
			billingDay: 31,
			startDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2026, 2, 27, 0, 0, 0, 0, time.UTC),
			want:       false,
		},
		{
			name:       "monthly billing_day 31 does not trigger on leap Feb 28",
			frequency:  "MONTHLY",
			billingDay: 31,
			startDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2028, 2, 28, 0, 0, 0, 0, time.UTC),
			want:       false,
		},
		{
			name:       "monthly billing_day 31 triggers on leap Feb 29",
			frequency:  "MONTHLY",
			billingDay: 31,
			startDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC),
			want:       true,
		},
		{
			name:       "monthly billing_day 31 triggers on April 30",
			frequency:  "MONTHLY",
			billingDay: 31,
			startDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC),
			want:       true,
		},
		{
			name:       "monthly billing_day 31 does not trigger on May 30",
			frequency:  "MONTHLY",
			billingDay: 31,
			startDate:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2026, 5, 30, 0, 0, 0, 0, time.UTC),
			want:       false,
		},
		{
			name:       "quarterly triggers every 3 months from start_date",
			frequency:  "QUARTERLY",
			billingDay: 15,
			startDate:  time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC),
			want:       true,
		},
		{
			name:       "quarterly skips off-quarter month",
			frequency:  "QUARTERLY",
			billingDay: 15,
			startDate:  time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC),
			want:       false,
		},
		{
			name:       "yearly triggers on matching start month",
			frequency:  "YEARLY",
			billingDay: 31,
			startDate:  time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2027, 3, 31, 0, 0, 0, 0, time.UTC),
			want:       true,
		},
		{
			name:       "yearly skips non-matching month",
			frequency:  "YEARLY",
			billingDay: 31,
			startDate:  time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC),
			targetDate: time.Date(2027, 5, 31, 0, 0, 0, 0, time.UTC),
			want:       false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule := sqlc.RecurringRule{
				Frequency:  tc.frequency,
				BillingDay: tc.billingDay,
				StartDate:  pgtype.Date{Time: tc.startDate, Valid: true},
			}
			got := isRuleDueOnDate(rule, tc.targetDate)
			if got != tc.want {
				t.Fatalf("isRuleDueOnDate() = %v, want %v", got, tc.want)
			}
		})
	}
}
