package providers

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindsurfResult(t *testing.T) {
	now := time.Unix(1_774_000_000, 0)
	var p windsurfPlan
	_ = json.Unmarshal([]byte(`{"planName":"Pro","startTimestamp":1772000000000,"endTimestamp":1774029950000,
		"usage":{"messages":500,"usedMessages":120,"flexCredits":100,"remainingFlexCredits":40},
		"quotaUsage":{"dailyRemainingPercent":9,"weeklyRemainingPercent":54,
			"dailyResetAtUnix":1774050000,"weeklyResetAtUnix":1774400000}}`), &p)
	r := windsurfResult(p, now)
	bars := r.Groups[0].Bars
	if r.Plan != "Pro" || len(bars) != 2 || bars[0].Label != "Daily limit" || bars[0].UsedPct != 91 ||
		bars[1].Label != "Weekly limit" || bars[1].UsedPct != 46 || bars[1].WindowSec != 7*86400 {
		t.Fatalf("quota: %+v", r)
	}
	if bars[0].ResetsAt != time.Unix(1774050000, 0).UTC().Format(time.RFC3339) {
		t.Errorf("reset = %s", bars[0].ResetsAt)
	}
	if len(r.Details) != 2 || r.Details[0].Value != "40" {
		t.Errorf("details = %+v", r.Details)
	}

	// older cache: counters only; used inferred from remaining
	p = windsurfPlan{}
	_ = json.Unmarshal([]byte(`{"planName":"Free","startTimestamp":1772000000000,"endTimestamp":1774029950000,
		"usage":{"messages":50,"remainingMessages":10,"flowActions":0}}`), &p)
	r = windsurfResult(p, now)
	bars = r.Groups[0].Bars
	if len(bars) != 1 || bars[0].Label != "Prompt credits" || bars[0].UsedPct != 80 ||
		bars[0].WindowSec != 2029950 || bars[0].Tooltip != "40 of 50 used" {
		t.Fatalf("counters: %+v", bars)
	}
	if r := windsurfResult(windsurfPlan{PlanName: "Free"}, now); len(r.Groups) != 0 || r.Note == "" {
		t.Errorf("empty: %+v", r)
	}
}

func TestWindsurfFromDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.vscdb")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)`)
	db.Exec(`INSERT INTO ItemTable VALUES (?, ?)`, windsurfKey,
		[]byte(`{"planName":"Pro","quotaUsage":{"dailyRemainingPercent":75}}`))
	db.Close()
	t.Setenv("WINDSURF_STATE_DB", path)
	w := &Windsurf{}
	if !w.Installed() {
		t.Fatal("not installed")
	}
	u := w.Fetch(context.Background())
	if u.Error != "" || u.Plan != "Pro" || u.Groups[0].Bars[0].UsedPct != 25 {
		t.Fatalf("fetch = %+v", u)
	}
	t.Setenv("WINDSURF_STATE_DB", filepath.Join(t.TempDir(), "none.vscdb"))
	if w.Installed() {
		t.Error("installed without a database")
	}
}

const jbXML = `<application>
  <component name="AIAssistantQuotaManager2">
    <option name="nextRefill" value="{&#10;  &quot;type&quot;: &quot;Known&quot;,&#10;  &quot;next&quot;: &quot;2026-12-09T21:00:00Z&quot;,&#10;  &quot;tariff&quot;: {&#10;    &quot;amount&quot;: &quot;1000000&quot;,&#10;    &quot;duration&quot;: &quot;PT720H&quot;&#10;  }&#10;}" />
    <option name="quotaInfo" value="{&#10;  &quot;type&quot;: &quot;Available&quot;,&#10;  &quot;current&quot;: &quot;257478.3&quot;,&#10;  &quot;maximum&quot;: &quot;1500000&quot;,&#10;  &quot;tariffQuota&quot;: {&#10;    &quot;current&quot;: &quot;250000&quot;,&#10;    &quot;maximum&quot;: &quot;1000000&quot;,&#10;    &quot;available&quot;: &quot;750000&quot;&#10;  },&#10;  &quot;topUpQuota&quot;: {&#10;    &quot;current&quot;: 7478.3,&#10;    &quot;maximum&quot;: 500000,&#10;    &quot;available&quot;: 492521.7&#10;  }&#10;}" />
  </component>
</application>`

func TestJetBrains(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "PyCharm2025.3", "options")
	cur := filepath.Join(root, "IntelliJIdea2026.2", "options")
	for _, d := range []string{old, cur} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(old, jbQuotaFile), []byte(`<application><component name="AIAssistantQuotaManager2"><option name="quotaInfo" value="{&quot;current&quot;:1,&quot;maximum&quot;:2}"/></component></application>`), 0o644)
	os.WriteFile(filepath.Join(cur, jbQuotaFile), []byte(jbXML), 0o644)
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(filepath.Join(old, jbQuotaFile), past, past)
	t.Setenv("JETBRAINS_CONFIG_DIR", root)

	files := jbFiles()
	if len(files) != 2 || files[0].IDE != "IntelliJ IDEA 2026.2" || files[1].IDE != "PyCharm 2025.3" {
		t.Fatalf("files = %+v", files)
	}
	j := &JetBrains{}
	if !j.Installed() {
		t.Fatal("not installed")
	}
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	data, _ := os.ReadFile(files[0].Path)
	q, refill, err := jbParse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := jbResult(q, refill, files[0], now)
	b := r.Groups[0].Bars[0]
	if b.Label != "Monthly credits" || b.UsedPct != 25 || b.Tooltip != "2.50 of 10.00 credits used" ||
		b.ResetsAt != "2026-12-09T21:00:00Z" || b.WindowSec != 720*3600 {
		t.Fatalf("bar = %+v", b)
	}
	if r.Details[0].Label != "Top-up credits left" || r.Details[0].Value != "4.93" || r.Details[1].Value != "IntelliJ IDEA 2026.2" {
		t.Errorf("details = %+v", r.Details)
	}
	// totals only (older files)
	q, _, _ = jbParse([]byte(`<application><component name="AIAssistantQuotaManager2"><option name="quotaInfo" value="{&quot;current&quot;:1,&quot;maximum&quot;:4}"/></component></application>`))
	if r := jbResult(q, nil, files[1], now); r.Groups[0].Bars[0].UsedPct != 25 || r.Groups[0].Bars[0].ResetsAt != "" {
		t.Errorf("totals: %+v", r)
	}
	if _, _, err := jbParse([]byte(`<application/>`)); err == nil {
		t.Error("no component: no error")
	}
	for in, want := range map[string]int64{"PT720H": 2592000, "P30D": 2592000, "P1DT2H": 93600, "x": 0, "": 0} {
		if got := isoDurationSec(in); got != want {
			t.Errorf("isoDurationSec(%q) = %d", in, got)
		}
	}
}
