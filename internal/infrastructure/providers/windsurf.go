package providers

// Windsurf: the plan info the Windsurf app caches in its state database
// (%APPDATA%\Windsurf\User\globalStorage\state.vscdb, key
// windsurf.settings.cachedPlanInfo). Local only: no sign-in is read and
// nothing is sent anywhere. The cache is refreshed while Windsurf runs, so
// it can lag behind when Windsurf is closed. Not officially documented; the
// field names follow what the app writes (see also CodexBar's notes).

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kota/internal/domain"
	"kota/internal/i18n"
)

type Windsurf struct{}

func (w *Windsurf) ID() string   { return "windsurf" }
func (w *Windsurf) Name() string { return "Windsurf" }

const windsurfKey = "windsurf.settings.cachedPlanInfo"

func windsurfDB() string {
	if p := os.Getenv("WINDSURF_STATE_DB"); p != "" {
		return p
	}
	return filepath.Join(os.Getenv("APPDATA"), "Windsurf", "User", "globalStorage", "state.vscdb")
}

// Installed: Windsurf has cached a plan on this machine.
func (w *Windsurf) Installed() bool {
	_, err := windsurfCache()
	return err == nil
}

// windsurfPlan is the cached plan info (all fields optional).
type windsurfPlan struct {
	PlanName       string `json:"planName"`
	StartTimestamp int64  `json:"startTimestamp"` // unix ms
	EndTimestamp   int64  `json:"endTimestamp"`   // unix ms
	Usage          *struct {
		Messages             *int64 `json:"messages"`
		UsedMessages         *int64 `json:"usedMessages"`
		RemainingMessages    *int64 `json:"remainingMessages"`
		FlowActions          *int64 `json:"flowActions"`
		UsedFlowActions      *int64 `json:"usedFlowActions"`
		RemainingFlowActions *int64 `json:"remainingFlowActions"`
		FlexCredits          *int64 `json:"flexCredits"`
		UsedFlexCredits      *int64 `json:"usedFlexCredits"`
		RemainingFlexCredits *int64 `json:"remainingFlexCredits"`
	} `json:"usage"`
	QuotaUsage *struct {
		DailyRemainingPercent  *float64 `json:"dailyRemainingPercent"`
		WeeklyRemainingPercent *float64 `json:"weeklyRemainingPercent"`
		DailyResetAtUnix       int64    `json:"dailyResetAtUnix"`  // unix s
		WeeklyResetAtUnix      int64    `json:"weeklyResetAtUnix"` // unix s
	} `json:"quotaUsage"`
}

// windsurfCache reads the cached plan (read-only).
func windsurfCache() (windsurfPlan, error) {
	var p windsurfPlan
	path := windsurfDB()
	if _, err := os.Stat(path); err != nil {
		return p, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=busy_timeout(2000)")
	if err != nil {
		return p, err
	}
	defer db.Close()
	var raw []byte
	if err := db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, windsurfKey).Scan(&raw); err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(decodeStateValue(raw)), &p); err != nil {
		return p, fmt.Errorf("Windsurf plan cache: %w", err)
	}
	return p, nil
}

func (w *Windsurf) Fetch(ctx context.Context) domain.Usage {
	u := newUsage(w)
	p, err := windsurfCache()
	if err != nil {
		u.Error = "Windsurf plan not found — open Windsurf and sign in."
		return u
	}
	r := windsurfResult(p, time.Now())
	u.Plan, u.Groups, u.Details, u.Note = r.Plan, r.Groups, r.Details, r.Note
	return u
}

// windsurfResult maps the cache: the daily and weekly quota when present
// (newer plans), else the prompt-credit and flow-action counters.
func windsurfResult(p windsurfPlan, now time.Time) remoteResult {
	r := remoteResult{Plan: p.PlanName}
	var bars []domain.Bar
	if q := p.QuotaUsage; q != nil {
		if q.DailyRemainingPercent != nil {
			bars = append(bars, quotaBar("Daily limit", *q.DailyRemainingPercent, q.DailyResetAtUnix, 86400))
		}
		if q.WeeklyRemainingPercent != nil {
			bars = append(bars, quotaBar("Weekly limit", *q.WeeklyRemainingPercent, q.WeeklyResetAtUnix, 7*86400))
		}
	}
	cycleEnd := time.UnixMilli(p.EndTimestamp)
	cycle := func(b domain.Bar) domain.Bar {
		if p.EndTimestamp > 0 && cycleEnd.After(now) {
			b.ResetsAt = cycleEnd.UTC().Format(time.RFC3339)
			if p.StartTimestamp > 0 && p.StartTimestamp < p.EndTimestamp {
				b.WindowSec = (p.EndTimestamp - p.StartTimestamp) / 1000
			}
		}
		return b
	}
	if len(bars) == 0 && p.Usage != nil {
		if b, ok := countBar("Prompt credits", p.Usage.UsedMessages, p.Usage.RemainingMessages, p.Usage.Messages); ok {
			bars = append(bars, cycle(b))
		}
		if b, ok := countBar("Flow actions", p.Usage.UsedFlowActions, p.Usage.RemainingFlowActions, p.Usage.FlowActions); ok {
			bars = append(bars, cycle(b))
		}
	}
	if s := p.Usage; s != nil && s.RemainingFlexCredits != nil && *s.RemainingFlexCredits > 0 {
		r.Details = append(r.Details, domain.Stat{Label: "Flex credits left", Value: fmt.Sprint(*s.RemainingFlexCredits)})
	}
	if p.EndTimestamp > 0 {
		r.Details = append(r.Details, domain.Stat{Label: "Plan renews", Value: i18n.LongDateTime(cycleEnd.Local())})
	}
	if len(bars) > 0 {
		r.Groups = []domain.Group{{Bars: bars}}
	} else {
		r.Note = "No usage limits in Windsurf's plan info."
	}
	return r
}

// quotaBar: a window given as "% remaining" and a unix reset time.
func quotaBar(label string, remaining float64, resetUnix, windowSec int64) domain.Bar {
	b := domain.Bar{Label: label, UsedPct: clamp(100 - remaining), WindowSec: windowSec}
	if resetUnix > 0 {
		b.ResetsAt = time.Unix(resetUnix, 0).UTC().Format(time.RFC3339)
	}
	return b
}

// countBar: "used of total", with used inferred from remaining if missing.
func countBar(label string, used, remaining, total *int64) (domain.Bar, bool) {
	if total == nil || *total <= 0 {
		return domain.Bar{}, false
	}
	var n int64
	switch {
	case used != nil:
		n = *used
	case remaining != nil:
		n = *total - *remaining
	default:
		return domain.Bar{}, false
	}
	n = max(0, min(*total, n))
	return domain.Bar{
		Label:   label,
		UsedPct: clamp(float64(n) / float64(*total) * 100),
		Tooltip: i18n.T("%d of %d used", n, *total),
	}, true
}
