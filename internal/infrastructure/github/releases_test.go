package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kota/internal/domain"
)

func TestNewer(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer srv.Close()
	r := &Releases{API: srv.URL, Current: "1.1.0"}

	body = `{"tag_name":"v9.0.0","html_url":"https://github.com/o/kota/releases/tag/v9.0.0"}`
	if u, err := r.Newer(context.Background()); err != nil || u == nil || u.Version != "9.0.0" {
		t.Fatalf("newer: %+v %v", u, err)
	}
	body = `{"tag_name":"v1.1.0","html_url":"https://github.com/o/kota/releases/tag/x"}`
	if u, _ := r.Newer(context.Background()); u != nil {
		t.Fatalf("same version: %+v", u)
	}
	body = `{"tag_name":"v9.0.0","html_url":"https://evil.example/x"}`
	if u, _ := r.Newer(context.Background()); u != nil {
		t.Fatalf("non-GitHub URL accepted: %+v", u)
	}
	body = `{"tag_name":"v9.0.0","html_url":"https://github.com/o/kota/releases/tag/v9.0.0","prerelease":true}`
	if u, _ := r.Newer(context.Background()); u != nil {
		t.Fatalf("prerelease: %+v", u)
	}
}

func TestInstallableAndDownload(t *testing.T) {
	exe := []byte("pretend this is Kota.exe")
	sum := sha256.Sum256(exe)
	hexSum := hex.EncodeToString(sum[:])
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(exe) }))
	defer files.Close()

	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer srv.Close()
	r := &Releases{API: srv.URL, Repo: "o/kota", Current: "1.1.0", Dir: t.TempDir()}
	release := func(notes, url, digest string) string {
		b, _ := json.Marshal(map[string]any{
			"tag_name": "v9.0.0", "html_url": "https://github.com/o/kota/releases/tag/v9.0.0", "body": notes,
			"assets": []map[string]string{{"name": "Kota.exe", "browser_download_url": url, "digest": digest}},
		})
		return string(b)
	}
	good := "https://github.com/o/kota/releases/download/v9.0.0/Kota.exe"
	notes := "### SHA-256\n```\n" + strings.Repeat("a", 64) + "  Kota-win64.zip\n" + hexSum + "  Kota.exe\n```\n"

	for _, c := range []struct {
		name, body string
		want       bool
	}{
		{"notes and digest agree", release(notes, good, "sha256:"+hexSum), true},
		{"notes only", release(notes, good, ""), true},
		{"digest only", release("", good, "sha256:"+hexSum), true},
		{"they disagree", release(notes, good, "sha256:"+strings.Repeat("b", 64)), false},
		{"no checksum", release("", good, ""), false},
		{"other repo", release(notes, "https://github.com/evil/kota/releases/download/v9.0.0/Kota.exe", ""), false},
		{"not GitHub", release(notes, "https://evil.example/Kota.exe", ""), false},
	} {
		body = c.body
		u, err := r.Newer(context.Background())
		if err != nil || u == nil || u.Installable != c.want {
			t.Errorf("%s: %+v %v", c.name, u, err)
		}
	}

	// Download: kept when the checksum matches, refused otherwise.
	rel := &domain.Release{Version: "9.0.0", Installable: true, ExeURL: files.URL, SHA256: hexSum}
	p, err := r.Download(context.Background(), rel)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != string(exe) {
		t.Fatalf("downloaded %q", b)
	}
	rel.SHA256 = strings.Repeat("c", 64)
	if _, err := r.Download(context.Background(), rel); err != ErrChecksum {
		t.Fatalf("bad checksum: %v", err)
	}
	if m, _ := filepath.Glob(filepath.Join(r.Dir, "*.part")); len(m) != 0 {
		t.Fatalf("partial file left: %v", m)
	}
}

// The real latest release must be installable from an older version.
// Network: only with KOTA_LIVE=1.
func TestLiveLatestIsInstallable(t *testing.T) {
	if os.Getenv("KOTA_LIVE") == "" {
		t.Skip("set KOTA_LIVE=1")
	}
	r := NewReleases()
	r.Current = "1.0.0"
	u, err := r.Newer(context.Background())
	if err != nil || u == nil || !u.Installable {
		t.Fatalf("%+v %v", u, err)
	}
	t.Logf("latest %s installable, sha256 %s…", u.Version, u.SHA256[:12])
}
