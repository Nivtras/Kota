package application

import (
	"context"
	"errors"
	"testing"

	"kota/internal/domain"
)

type fakeReleases struct {
	rel  *domain.Release
	path string
	err  error
}

func (f *fakeReleases) Newer(context.Context) (*domain.Release, error) { return f.rel, nil }
func (f *fakeReleases) Download(context.Context, *domain.Release) (string, error) {
	return f.path, f.err
}

type fakeUpdater struct{ got string }

func (f *fakeUpdater) Apply(exe string) error { f.got = exe; return nil }

func TestUpdateInstall(t *testing.T) {
	src := &fakeReleases{path: `C:\tmp\Kota-update-9.0.0.exe`}
	up := &fakeUpdater{}
	s := NewUpdateService(src, nil, up)

	if err := s.Install(context.Background()); !errors.Is(err, ErrNoUpdate) {
		t.Fatalf("no release: %v", err)
	}
	s.set(&domain.Release{Version: "9.0.0"}) // found, but can't be installed from Kota
	if err := s.Install(context.Background()); !errors.Is(err, ErrNoUpdate) {
		t.Fatalf("not installable: %v", err)
	}
	s.set(&domain.Release{Version: "9.0.0", Installable: true})
	src.err = errors.New("offline")
	if err := s.Install(context.Background()); err == nil || up.got != "" {
		t.Fatalf("download error must stop it: %v %q", err, up.got)
	}
	src.err = nil
	if err := s.Install(context.Background()); err != nil || up.got != src.path {
		t.Fatalf("install: %v %q", err, up.got)
	}
}
