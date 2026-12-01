package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func detail(r remoteResult, label string) string {
	for _, d := range r.Details {
		if d.Label == label {
			return d.Value
		}
	}
	return ""
}

func TestSpendRange(t *testing.T) {
	from, month, today := spendRange(time.Date(2026, 11, 3, 15, 0, 0, 0, time.UTC))
	if month != time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) || today != time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC) ||
		from != time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC) {
		t.Errorf("early month: %v %v %v", from, month, today)
	}
	if from, month, _ := spendRange(time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC)); from != month {
		t.Errorf("late month: from %v, month %v", from, month)
	}
}

func TestAnthropicSpendHTTP(t *testing.T) {
	now := time.Date(2026, 11, 3, 15, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "admin-key" || r.Header.Get("anthropic-beta") != "analytics-usage-cost-2026-08-24" ||
			r.Header.Get("anthropic-version") == "" || r.URL.Path != "/organizations/analytics/cost" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		switch {
		case q.Get("time_bucket_width") == "": // the month so far: one row, $25.00
			w.Write([]byte(`{"data":[{"starting_at":"2026-11-01T00:00:00Z","cost":{"amount":"2500.000000","currency":"USD"}}],
				"has_more":false,"next_page":null,"data_refreshed_at":"2026-11-03T11:00:00Z"}`))
		case q.Get("page") == "": // days, first page: Oct 31 ($4) and Nov 1 ($10)
			if q.Get("starting_at") != "2026-10-28T00:00:00Z" || q.Get("ending_at") != "2026-11-03T00:00:00Z" {
				t.Errorf("days query = %v", q)
			}
			w.Write([]byte(`{"data":[{"starting_at":"2026-10-31T00:00:00Z","cost":{"amount":"400"}},
				{"starting_at":"2026-11-01T00:00:00Z","cost":{"amount":"1000"}}],"has_more":true,"next_page":"p2"}`))
		default: // second page: Nov 2 ($5)
			w.Write([]byte(`{"data":[{"starting_at":"2026-11-02T00:00:00Z","cost":{"amount":"500"}}],"has_more":false}`))
		}
	}))
	defer srv.Close()
	old := anthropicAPI
	anthropicAPI = srv.URL
	defer func() { anthropicAPI = old }()

	r, err := fetchAnthropicSpend(context.Background(), "admin-key", now)
	if err != nil {
		t.Fatal(err)
	}
	if r.MonthSpend == nil || *r.MonthSpend != 25 || detail(r, "Spent this month") != "$25.00" ||
		detail(r, "Spent today") != "$10.00" || detail(r, "Complete up to") == "" {
		t.Errorf("result = %+v", r)
	}
	if len(r.Daily) != dailyDays || r.Daily[3].Day != "2026-10-31" || r.Daily[3].Cost != 4 || r.Daily[6].Cost != 10 {
		t.Errorf("daily = %+v", r.Daily)
	}
	if _, err := fetchAnthropicSpend(context.Background(), "wrong", now); err == nil {
		t.Error("wrong key should fail")
	}
}

func TestOpenAISpendHTTP(t *testing.T) {
	now := time.Date(2026, 11, 3, 15, 0, 0, 0, time.UTC)
	day := func(d int) int64 { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC).Unix() }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-admin-x" || r.URL.Path != "/organization/costs" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("page") == "" {
			w.Write([]byte(`{"object":"page","data":[
				{"object":"bucket","start_time":` + itoa(time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC).Unix()) + `,"results":[{"amount":{"value":7,"currency":"usd"}}]},
				{"object":"bucket","start_time":` + itoa(day(1)) + `,"results":[{"amount":{"value":1.5}},{"amount":{"value":0.5}}]}],
				"has_more":true,"next_page":"n2"}`))
			return
		}
		w.Write([]byte(`{"data":[{"start_time":` + itoa(day(3)) + `,"results":[{"amount":{"value":3}}]}],"has_more":false}`))
	}))
	defer srv.Close()
	old := openAIAPI
	openAIAPI = srv.URL
	defer func() { openAIAPI = old }()

	r, err := fetchOpenAISpend(context.Background(), "sk-admin-x", now)
	if err != nil {
		t.Fatal(err)
	}
	// October isn't this month: $2 (Nov 1) + $3 (Nov 3)
	if r.MonthSpend == nil || *r.MonthSpend != 5 || detail(r, "Spent today") != "$3.00" || r.Plan != "Pay as you go" {
		t.Errorf("result = %+v", r)
	}
	if r.Daily[2].Day != "2026-10-30" || r.Daily[2].Cost != 7 || r.Daily[4].Cost != 2 || r.Daily[5].Cost != 0 {
		t.Errorf("daily = %+v", r.Daily)
	}
	if _, err := fetchOpenAISpend(context.Background(), "wrong", now); err == nil {
		t.Error("wrong key should fail")
	}
}
