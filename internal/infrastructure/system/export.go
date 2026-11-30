//go:build windows

package system

// Saving an exported file: Windows' list separator and decimal sign (so
// Excel opens a .csv in columns), the Downloads folder, and showing the
// file in Explorer.

import (
	"os"
	"os/exec"
	"path/filepath"
	"unicode/utf8"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"kota/internal/domain"
)

// CSVFormat is the user's regional list separator and decimal sign
// (Control Panel → Region), falling back to "," and ".".
func CSVFormat() domain.CSVFormat {
	f := domain.CSVFormat{Sep: ',', Decimal: "."}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International`, registry.QUERY_VALUE)
	if err != nil {
		return f
	}
	defer k.Close()
	if s, _, err := k.GetStringValue("sList"); err == nil && utf8.RuneCountInString(s) == 1 {
		r, _ := utf8.DecodeRuneInString(s)
		if r != '"' && r != '\r' && r != '\n' {
			f.Sep = r
		}
	}
	if d, _, err := k.GetStringValue("sDecimal"); err == nil && d != "" && d != string(f.Sep) {
		f.Decimal = d
	}
	if f.Decimal == string(f.Sep) { // would make the numbers unreadable
		f.Decimal = "."
		if f.Sep == '.' {
			f.Sep = ','
		}
	}
	return f
}

// DownloadsDir is the user's Downloads folder (wherever it was moved).
func DownloadsDir() string {
	if d, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil && d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads")
}

// RevealFile opens Explorer with the file selected.
func RevealFile(path string) {
	cmd := exec.Command("explorer.exe", "/select,"+path)
	_ = cmd.Start() // explorer's exit code is meaningless
}
