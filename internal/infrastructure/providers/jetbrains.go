package providers

// JetBrains AI: the quota JetBrains IDEs save in
// %APPDATA%\JetBrains\<IDE><version>\options\AIAssistantQuotaManager2.xml
// (Android Studio: %APPDATA%\Google\AndroidStudio<version>). Local only:
// nothing is sent anywhere. Of several IDEs, the most recently saved file
// wins. The IDE saves this file now and then, not on every request, so it
// can lag behind the "credits left" the IDE shows. Not officially
// documented; the format follows what the IDEs write (see also CodexBar's
// notes).

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kota/internal/domain"
	"kota/internal/i18n"
)

type JetBrains struct{}

func (j *JetBrains) ID() string   { return "jetbrains" }
func (j *JetBrains) Name() string { return "JetBrains AI" }

const jbQuotaFile = "AIAssistantQuotaManager2.xml"

// jbCreditUnits: quota units per AI credit (1,000,000 = 10 credits).
const jbCreditUnits = 100_000

// jbFile is one IDE's quota file.
type jbFile struct {
	IDE   string // "IntelliJ IDEA 2026.2"
	Path  string
	Saved time.Time
}

var jbDirName = regexp.MustCompile(`^([A-Za-z]+?)(\d{4}\.\d+)?$`)

var jbIDENames = map[string]string{
	"IntelliJIdea": "IntelliJ IDEA", "IdeaIC": "IntelliJ IDEA CE", "AndroidStudio": "Android Studio",
}

// jbFiles lists the quota files of the installed IDEs, newest first.
func jbFiles() []jbFile {
	var roots []string
	if p := os.Getenv("JETBRAINS_CONFIG_DIR"); p != "" {
		roots = []string{p}
	} else {
		app := os.Getenv("APPDATA")
		roots = []string{filepath.Join(app, "JetBrains"), filepath.Join(app, "Google")}
	}
	var out []jbFile
	for _, root := range roots {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			path := filepath.Join(root, e.Name(), "options", jbQuotaFile)
			st, err := os.Stat(path)
			if err != nil {
				continue
			}
			out = append(out, jbFile{IDE: jbIDEName(e.Name()), Path: path, Saved: st.ModTime()})
		}
	}
	for i := 1; i < len(out); i++ { // newest first (few entries)
		for k := i; k > 0 && out[k].Saved.After(out[k-1].Saved); k-- {
			out[k], out[k-1] = out[k-1], out[k]
		}
	}
	return out
}

// jbIDEName turns a config folder name into the IDE name, e.g. IntelliJIdea2026.2 → IntelliJ IDEA 2026.2.
func jbIDEName(dir string) string {
	m := jbDirName.FindStringSubmatch(dir)
	if m == nil {
		return dir
	}
	name := m[1]
	if n, ok := jbIDENames[name]; ok {
		name = n
	}
	if m[2] != "" {
		name += " " + m[2]
	}
	return name
}

// Installed: some IDE has saved an AI quota.
func (j *JetBrains) Installed() bool { return len(jbFiles()) > 0 }

// jbNum is a number the IDE writes either as a JSON number or as a string.
type jbNum struct {
	V  float64
	OK bool
}

func (n *jbNum) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v != v || v < 0 { // not a number, NaN or negative: ignore
		return nil
	}
	n.V, n.OK = v, true
	return nil
}

type jbAmount struct {
	Current   jbNum `json:"current"`
	Maximum   jbNum `json:"maximum"`
	Available jbNum `json:"available"`
}

type jbQuota struct {
	Type    string    `json:"type"`
	Current jbNum     `json:"current"`
	Maximum jbNum     `json:"maximum"`
	Tariff  *jbAmount `json:"tariffQuota"`
	TopUp   *jbAmount `json:"topUpQuota"`
}

type jbRefill struct {
	Type   string `json:"type"`
	Next   string `json:"next"` // RFC 3339
	Tariff *struct {
		Duration string `json:"duration"` // ISO 8601, e.g. "PT720H"
	} `json:"tariff"`
}

// jbParse reads the quotaInfo and nextRefill options of the file.
func jbParse(data []byte) (jbQuota, *jbRefill, error) {
	var doc struct {
		Components []struct {
			Name    string `xml:"name,attr"`
			Options []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:"value,attr"`
			} `xml:"option"`
		} `xml:"component"`
	}
	var q jbQuota
	if err := xml.Unmarshal(data, &doc); err != nil {
		return q, nil, err
	}
	var quota, refill string
	for _, c := range doc.Components {
		if c.Name != "AIAssistantQuotaManager2" {
			continue
		}
		for _, o := range c.Options {
			switch o.Name {
			case "quotaInfo":
				quota = o.Value
			case "nextRefill":
				refill = o.Value
			}
		}
	}
	if quota == "" {
		return q, nil, fmt.Errorf("no quota in the file")
	}
	if err := json.Unmarshal([]byte(quota), &q); err != nil {
		return q, nil, err
	}
	var r *jbRefill
	if refill != "" {
		r = &jbRefill{}
		if json.Unmarshal([]byte(refill), r) != nil {
			r = nil
		}
	}
	return q, r, nil
}

func (j *JetBrains) Fetch(ctx context.Context) domain.Usage {
	u := newUsage(j)
	files := jbFiles()
	if len(files) == 0 {
		u.Error = "No JetBrains AI quota found — open a JetBrains IDE with AI Assistant."
		return u
	}
	f := files[0]
	data, err := os.ReadFile(f.Path)
	if err != nil {
		u.Error = err.Error()
		return u
	}
	q, refill, err := jbParse(data)
	if err != nil {
		u.Error = "Unreadable JetBrains AI quota."
		return u
	}
	r := jbResult(q, refill, f, time.Now())
	u.Groups, u.Details, u.Note = r.Groups, r.Details, r.Note
	return u
}

// jbResult: the monthly credits as the bar (top-up credits are spent only
// after them, so they are a detail, not part of the percentage).
func jbResult(q jbQuota, refill *jbRefill, f jbFile, now time.Time) remoteResult {
	var r remoteResult
	used, limit, ok := 0.0, 0.0, false
	if t := q.Tariff; t != nil && t.Current.OK && t.Maximum.OK && t.Maximum.V > 0 {
		used, limit, ok = t.Current.V, t.Maximum.V, true
	} else if q.Current.OK && q.Maximum.OK && q.Maximum.V > 0 {
		used, limit, ok = q.Current.V, q.Maximum.V, true
	}
	if ok {
		b := domain.Bar{
			Label:   "Monthly credits",
			UsedPct: clamp(used / limit * 100),
			Tooltip: i18n.T("%s of %s credits used", credits(used), credits(limit)),
		}
		if refill != nil {
			if t, err := time.Parse(time.RFC3339, refill.Next); err == nil && t.After(now) {
				b.ResetsAt = t.UTC().Format(time.RFC3339)
				if refill.Tariff != nil {
					b.WindowSec = isoDurationSec(refill.Tariff.Duration)
				}
			}
		}
		r.Groups = []domain.Group{{Bars: []domain.Bar{b}}}
	} else {
		r.Note = "No usage limits in the saved JetBrains AI quota."
	}
	if t := q.TopUp; t != nil && t.Available.OK && t.Available.V > 0 {
		r.Details = append(r.Details, domain.Stat{Label: "Top-up credits left", Value: credits(t.Available.V)})
	}
	r.Details = append(r.Details,
		domain.Stat{Label: "IDE", Value: f.IDE},
		domain.Stat{Label: "Saved by the IDE", Value: i18n.LongDateTime(f.Saved.Local())})
	return r
}

// credits formats quota units as AI credits ("7.48").
func credits(units float64) string { return strconv.FormatFloat(units/jbCreditUnits, 'f', 2, 64) }

var isoDur = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// isoDurationSec: "PT720H" → 2592000, "P30D" → 2592000; 0 if unknown.
func isoDurationSec(s string) int64 {
	m := isoDur.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	var total int64
	for i, unit := range []int64{86400, 3600, 60, 1} {
		if m[i+1] != "" {
			n, _ := strconv.ParseInt(m[i+1], 10, 64)
			total += n * unit
		}
	}
	return total
}
