package providers

// Pay-as-you-go API spend from the providers' own cost reports, read with an
// admin key the user enters (stored encrypted, see storage.Secret):
//
//   - Anthropic: the Usage and Cost Analytics API,
//     GET /v1/organizations/analytics/cost (amounts in cents, as strings).
//   - OpenAI: GET /v1/organization/costs (daily buckets, amounts in USD).
//
// Both report this calendar month's spend (UTC) and the last days; a budget
// set in Settings turns the month's spend into a bar (domain.BudgetBar).

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"kota/internal/buildinfo"
	"kota/internal/domain"
	"kota/internal/i18n"
	"kota/internal/infrastructure/storage"
)

// Names the admin keys are stored under.
const (
	AnthropicAPISecret = "anthropic-admin"
	OpenAIAPISecret    = "openai-admin"
)

var (
	anthropicAPI = "https://api.anthropic.com/v1"
	openAIAPI    = "https://api.openai.com/v1"
)

// Cost reports lag behind (Anthropic: hours), so there is no point in asking
// often.
const spendInterval = 30 * time.Minute

// spendRange is the first day asked for: the start of the month or of the
// daily chart, whichever is earlier (at most 31 days back), UTC midnight.
func spendRange(now time.Time) (from, month, today time.Time) {
	n := now.UTC()
	today = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	month = time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
	from = today.AddDate(0, 0, -(dailyDays - 1))
	if month.Before(from) {
		from = month
	}
	return from, month, today
}

// spendDaily is the last dailyDays UTC days, oldest first, zeros included.
func spendDaily(days map[string]float64, today time.Time) []domain.DayAmount {
	out := make([]domain.DayAmount, 0, dailyDays)
	for i := dailyDays - 1; i >= 0; i-- {
		k := today.AddDate(0, 0, -i).Format("2006-01-02")
		out = append(out, domain.DayAmount{Day: k, Cost: days[k]})
	}
	return out
}

// spendResult is the card for a month's spend and per-day amounts.
func spendResult(month float64, days map[string]float64, today time.Time) remoteResult {
	r := remoteResult{Plan: "Pay as you go", MonthSpend: &month}
	r.Details = []domain.Stat{
		{Label: "Spent this month", Value: usd(month)},
		{Label: "Spent today", Value: usd(days[today.Format("2006-01-02")])},
	}
	r.Daily, r.DailyUnit = spendDaily(days, today), domain.DailyUSD
	return r
}

/* ---------- Anthropic ---------- */

type AnthropicAPI struct{}

func (a *AnthropicAPI) ID() string      { return "anthropic-api" }
func (a *AnthropicAPI) Name() string    { return "Anthropic API" }
func (a *AnthropicAPI) Installed() bool { return storage.Secret(AnthropicAPISecret) != "" }

func (a *AnthropicAPI) Fetch(ctx context.Context) domain.Usage {
	return fetchRemote(ctx, newUsage(a), remoteSpec{
		cacheFile:   "anthropic-api-cache.json",
		minInterval: spendInterval,
		service:     "Anthropic",
		authHint:    "Anthropic rejected the key: it must be an Admin API key (sk-ant-admin…). Check it in Settings → API keys",
		fetch: func(ctx context.Context) (remoteResult, error) {
			key := storage.Secret(AnthropicAPISecret)
			if key == "" {
				return remoteResult{}, errNotConfigured{"Add an Anthropic Admin API key in Settings → API keys."}
			}
			return fetchAnthropicSpend(ctx, key, time.Now())
		},
	})
}

type anthropicCostPage struct {
	Data []struct {
		StartingAt string `json:"starting_at"`
		Cost       struct {
			Amount string `json:"amount"` // cents, e.g. "41280.000000"
		} `json:"cost"`
	} `json:"data"`
	HasMore         bool    `json:"has_more"`
	NextPage        *string `json:"next_page"`
	DataRefreshedAt *string `json:"data_refreshed_at"`
}

// anthropicCost reads every page of one cost query.
func anthropicCost(ctx context.Context, key string, q url.Values) ([]anthropicCostPage, error) {
	var pages []anthropicCostPage
	for i := 0; i < 5; i++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, anthropicAPI+"/organizations/analytics/cost?"+q.Encode(), nil)
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", "2026-10-21")
		req.Header.Set("anthropic-beta", "analytics-usage-cost-2026-08-24")
		req.Header.Set("User-Agent", buildinfo.Name+"/"+buildinfo.Version)
		body, err := doJSON(req)
		if err != nil {
			return nil, err
		}
		var p anthropicCostPage
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, err
		}
		pages = append(pages, p)
		if !p.HasMore || p.NextPage == nil || *p.NextPage == "" {
			break
		}
		q.Set("page", *p.NextPage)
	}
	return pages, nil
}

func cents(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v / 100
}

func fetchAnthropicSpend(ctx context.Context, key string, now time.Time) (remoteResult, error) {
	from, month, today := spendRange(now)
	// The month so far, as one row (the range ends at the current hour).
	total, err := anthropicCost(ctx, key, url.Values{"starting_at": {month.Format(time.RFC3339)}})
	if err != nil {
		return remoteResult{}, err
	}
	// Whole days before today; today is the month's total minus those.
	var days []anthropicCostPage
	if from.Before(today) {
		days, err = anthropicCost(ctx, key, url.Values{
			"starting_at":       {from.Format(time.RFC3339)},
			"ending_at":         {today.Format(time.RFC3339)},
			"time_bucket_width": {"1d"},
			"limit":             {"31"},
		})
		if err != nil {
			return remoteResult{}, err
		}
	}
	return anthropicSpendResult(total, days, month, today), nil
}

func anthropicSpendResult(total, days []anthropicCostPage, month, today time.Time) remoteResult {
	var spent float64
	var refreshed *string
	for _, p := range total {
		for _, row := range p.Data {
			spent += cents(row.Cost.Amount)
		}
		if p.DataRefreshedAt != nil {
			refreshed = p.DataRefreshedAt
		}
	}
	perDay := map[string]float64{}
	var before float64 // this month, before today
	for _, p := range days {
		for _, row := range p.Data {
			t, err := time.Parse(time.RFC3339, row.StartingAt)
			if err != nil {
				continue
			}
			v := cents(row.Cost.Amount)
			perDay[t.UTC().Format("2006-01-02")] += v
			if !t.Before(month) {
				before += v
			}
		}
	}
	perDay[today.Format("2006-01-02")] = max(0, spent-before)
	r := spendResult(spent, perDay, today)
	if refreshed != nil {
		if t, err := time.Parse(time.RFC3339, *refreshed); err == nil {
			r.Details = append(r.Details, domain.Stat{Label: "Complete up to", Value: i18n.DateTime(t)})
		}
	}
	return r
}

/* ---------- OpenAI ---------- */

type OpenAIAPI struct{}

func (o *OpenAIAPI) ID() string      { return "openai-api" }
func (o *OpenAIAPI) Name() string    { return "OpenAI API" }
func (o *OpenAIAPI) Installed() bool { return storage.Secret(OpenAIAPISecret) != "" }

func (o *OpenAIAPI) Fetch(ctx context.Context) domain.Usage {
	return fetchRemote(ctx, newUsage(o), remoteSpec{
		cacheFile:   "openai-api-cache.json",
		minInterval: spendInterval,
		service:     "OpenAI",
		authHint:    "OpenAI rejected the key: it must be an Admin key (sk-admin-…). Check it in Settings → API keys",
		fetch: func(ctx context.Context) (remoteResult, error) {
			key := storage.Secret(OpenAIAPISecret)
			if key == "" {
				return remoteResult{}, errNotConfigured{"Add an OpenAI Admin key in Settings → API keys."}
			}
			return fetchOpenAISpend(ctx, key, time.Now())
		},
	})
}

type openAICostPage struct {
	Data []struct {
		StartTime int64 `json:"start_time"`
		Results   []struct {
			Amount struct {
				Value float64 `json:"value"`
			} `json:"amount"`
		} `json:"results"`
	} `json:"data"`
	HasMore  bool    `json:"has_more"`
	NextPage *string `json:"next_page"`
}

func fetchOpenAISpend(ctx context.Context, key string, now time.Time) (remoteResult, error) {
	from, _, _ := spendRange(now)
	q := url.Values{
		"start_time":   {strconv.FormatInt(from.Unix(), 10)},
		"bucket_width": {"1d"},
		"limit":        {"31"},
	}
	var pages []openAICostPage
	for i := 0; i < 5; i++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, openAIAPI+"/organization/costs?"+q.Encode(), nil)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Accept", "application/json")
		body, err := doJSON(req)
		if err != nil {
			return remoteResult{}, err
		}
		var p openAICostPage
		if err := json.Unmarshal(body, &p); err != nil {
			return remoteResult{}, err
		}
		pages = append(pages, p)
		if !p.HasMore || p.NextPage == nil || *p.NextPage == "" {
			break
		}
		q.Set("page", *p.NextPage)
	}
	return openAISpendResult(pages, now), nil
}

func openAISpendResult(pages []openAICostPage, now time.Time) remoteResult {
	_, month, today := spendRange(now)
	perDay := map[string]float64{}
	var spent float64
	for _, p := range pages {
		for _, b := range p.Data {
			t := time.Unix(b.StartTime, 0).UTC()
			var v float64
			for _, r := range b.Results {
				v += r.Amount.Value
			}
			perDay[t.Format("2006-01-02")] += v
			if !t.Before(month) {
				spent += v
			}
		}
	}
	return spendResult(spent, perDay, today)
}
