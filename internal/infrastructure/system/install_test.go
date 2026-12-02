//go:build windows

package system

import "testing"

func TestIsWingetPath(t *testing.T) {
	for p, want := range map[string]bool{
		`C:\Users\a\AppData\Local\Microsoft\WinGet\Packages\Nivtras.Kota_Microsoft.Winget.Source_8wekyb3d8bbwe\Kota.exe`: true,
		`C:\Users\a\AppData\Local\Microsoft\WinGet\Links\kota.exe`:                                                       true,
		`C:\Program Files\WinGet\Packages\Nivtras.Kota_Microsoft.Winget.Source_8wekyb3d8bbwe\Kota.exe`:                   true, // --scope machine
		`C:\Program Files\WinGet\Links\kota.exe`:                                                                         true,
		`C:\Users\a\AppData\Local\Programs\Kota\Kota.exe`:                                                                false,
		`C:\Users\a\Downloads\Kota.exe`:                                                                                  false,
		`D:\tools\winget-stuff\Kota.exe`:                                                                                 false,
	} {
		if got := isWingetPath(p); got != want {
			t.Errorf("%s: %v, want %v", p, got, want)
		}
	}
}
