// Package github reads the latest Kota release from GitHub and, when the
// user asks for it, downloads its Kota.exe and checks the file's SHA-256.
package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"kota/internal/buildinfo"
	"kota/internal/domain"
)

const (
	exeAsset   = "Kota.exe"
	maxExeSize = 100 << 20 // far above the real ~15 MB
)

// Releases reads repo's "latest release".
type Releases struct {
	API     string // e.g. https://api.github.com/repos/owner/name/releases/latest
	Repo    string // owner/name: downloads must come from its releases
	Current string // running version
	Client  *http.Client
	Dir     string // where downloads go (default %TEMP%\Kota)
}

// NewReleases checks buildinfo.Repo against buildinfo.Version.
func NewReleases() *Releases {
	return &Releases{
		API:     "https://api.github.com/repos/" + buildinfo.Repo + "/releases/latest",
		Repo:    buildinfo.Repo,
		Current: buildinfo.Version,
	}
}

func (r *Releases) client() *http.Client {
	if r.Client != nil {
		return r.Client
	}
	return http.DefaultClient
}

// The release notes end with "<sha256>  Kota.exe" lines (written by CI).
var sumLine = regexp.MustCompile(`(?m)^([0-9a-fA-F]{64})\s+` + regexp.QuoteMeta(exeAsset) + `\s*$`)

// Newer returns the latest release if it is newer than Current, else nil.
// Drafts, pre-releases and non-GitHub links are ignored; a non-200 answer
// (no release yet, rate limited, …) is not an error. The release can be
// installed from the panel only when its Kota.exe comes from this repo's
// releases and has a known SHA-256 (the notes and GitHub's digest agree).
func (r *Releases) Newer(ctx context.Context) (*domain.Release, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.API, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", buildinfo.Name+"/"+buildinfo.Version)
	resp, err := r.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil
	}
	var v struct {
		Tag        string `json:"tag_name"`
		URL        string `json:"html_url"`
		Body       string `json:"body"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"` // "sha256:…" on newer GitHub
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&v); err != nil || v.Draft || v.Prerelease {
		return nil, err
	}
	if !domain.NewerVersion(v.Tag, r.Current) || !strings.HasPrefix(v.URL, "https://github.com/") {
		return nil, nil
	}
	rel := &domain.Release{Version: strings.TrimPrefix(v.Tag, "v"), URL: v.URL}
	prefix := "https://github.com/" + r.Repo + "/releases/download/"
	for _, a := range v.Assets {
		if a.Name != exeAsset || r.Repo == "" || !strings.HasPrefix(a.URL, prefix) {
			continue
		}
		fromNotes := ""
		if m := sumLine.FindStringSubmatch(v.Body); m != nil {
			fromNotes = strings.ToLower(m[1])
		}
		fromGitHub := strings.ToLower(strings.TrimPrefix(a.Digest, "sha256:"))
		if !strings.HasPrefix(a.Digest, "sha256:") {
			fromGitHub = ""
		}
		sum := fromNotes
		if sum == "" {
			sum = fromGitHub
		}
		if sum != "" && (fromGitHub == "" || fromNotes == "" || fromGitHub == fromNotes) {
			rel.ExeURL, rel.SHA256, rel.Installable = a.URL, sum, true
		}
	}
	return rel, nil
}

// ErrChecksum means the downloaded file isn't the one the release lists.
var ErrChecksum = errors.New("the download doesn't match the release's checksum")

// Download saves the release's Kota.exe and returns its path. The file is
// kept only if its SHA-256 matches the release.
func (r *Releases) Download(ctx context.Context, rel *domain.Release) (string, error) {
	dir := r.Dir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "Kota")
	}
	if rel == nil || !rel.Installable {
		return "", errors.New("this release can't be installed from Kota")
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, rel.ExeURL, nil)
	req.Header.Set("User-Agent", buildinfo.Name+"/"+buildinfo.Version)
	resp, err := r.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, "Kota-update-"+rel.Version+".exe")
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxExeSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxExeSize {
		err = errors.New("download is too large")
	}
	if err == nil && hex.EncodeToString(h.Sum(nil)) != rel.SHA256 {
		err = ErrChecksum
	}
	if err == nil {
		_ = os.Remove(dst)
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return dst, nil
}
