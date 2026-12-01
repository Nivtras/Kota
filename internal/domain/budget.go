package domain

import (
	"math"
	"time"
)

// MaxBudget is the largest monthly budget accepted, USD.
const MaxBudget = 1_000_000

// NormBudget rounds a budget to cents and keeps it within 0..MaxBudget
// (0 = no budget).
func NormBudget(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	return math.Round(min(v, MaxBudget)*100) / 100
}

// MonthWindow is the calendar month (UTC) that contains now: when it ends
// and how long it is. Pay-as-you-go spend is billed by this month.
func MonthWindow(now time.Time) (end time.Time, length time.Duration) {
	n := now.UTC()
	start := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
	end = start.AddDate(0, 1, 0)
	return end, end.Sub(start)
}

// BudgetLabel is the label of the bar a budget adds.
const BudgetLabel = "Monthly budget"

// BudgetBar turns this month's spend into a bar against a budget; ok is
// false when there is no spend to show or no budget.
func (u Usage) BudgetBar(budget float64, now time.Time) (Bar, bool) {
	if u.MonthSpend == nil || budget <= 0 {
		return Bar{}, false
	}
	end, length := MonthWindow(now)
	return Bar{
		Label:     BudgetLabel,
		UsedPct:   max(0, min(100, 100**u.MonthSpend/budget)),
		ResetsAt:  end.Format(time.RFC3339),
		WindowSec: int64(length / time.Second),
	}, true
}
