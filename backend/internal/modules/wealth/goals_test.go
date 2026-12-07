package wealth

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestEvaluateGoalProgress_EdgeCases(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

	// 1. avgMonthlySavings <= 0 -> never divide by zero, status STALLED, nil months
	stalledZero := EvaluateGoalProgress(
		decimal.RequireFromString("50000"),
		decimal.RequireFromString("300000"),
		decimal.Zero,
		now,
	)
	if stalledZero.Status != "STALLED" || stalledZero.EstimatedMonthsToGoal != nil || stalledZero.EstimatedCompletionMonth != "無法預估達標" {
		t.Fatalf("zero savings unexpected: %+v", stalledZero)
	}

	stalledNeg := EvaluateGoalProgress(
		decimal.RequireFromString("50000"),
		decimal.RequireFromString("300000"),
		decimal.RequireFromString("-5000"),
		now,
	)
	if stalledNeg.Status != "STALLED" || stalledNeg.EstimatedMonthsToGoal != nil {
		t.Fatalf("negative savings unexpected: %+v", stalledNeg)
	}

	// 2. Achieved goal (current >= target) -> 100%, 0 months, ACHIEVED
	achieved := EvaluateGoalProgress(
		decimal.RequireFromString("350000"),
		decimal.RequireFromString("300000"),
		decimal.Zero,
		now,
	)
	if achieved.Status != "ACHIEVED" || !achieved.ProgressPercent.Equal(decimal.NewFromInt(100)) || !achieved.RemainingAmount.IsZero() {
		t.Fatalf("achieved goal unexpected: %+v", achieved)
	}
	if achieved.EstimatedMonthsToGoal == nil || *achieved.EstimatedMonthsToGoal != 0 || achieved.EstimatedCompletionMonth != "已達成" {
		t.Fatalf("achieved projection unexpected: %+v", achieved)
	}

	// 3. Positive monthly savings -> ceil(250000 / 30000) = 9 months -> 2027-09
	onTrack := EvaluateGoalProgress(
		decimal.RequireFromString("50000"),
		decimal.RequireFromString("300000"),
		decimal.RequireFromString("30000"),
		now,
	)
	if onTrack.Status != "ON_TRACK" || onTrack.EstimatedMonthsToGoal == nil || *onTrack.EstimatedMonthsToGoal != 9 || onTrack.EstimatedCompletionMonth != "2027-09" {
		t.Fatalf("on-track projection unexpected: %+v", onTrack)
	}
}
