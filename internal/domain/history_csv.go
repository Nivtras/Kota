package domain

import (
	"encoding/csv"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CSVFormat is how the exported file separates fields and writes decimals.
// Spreadsheets read a .csv with the system's list separator (";" where the
// decimal sign is ","), so the caller passes Windows' regional settings.
type CSVFormat struct {
	Sep     rune   // field separator, e.g. ',' or ';'
	Decimal string // decimal sign, e.g. "." or ","
}

// CSV writes every sample as one row, oldest first per limit:
// header, then "time, provider, group, limit, % used". names maps a
// provider ID to its display name (missing: the ID). Times are local
// (loc), "2006-01-02 15:04".
func (h History) CSV(w io.Writer, header [5]string, names map[string]string, f CSVFormat, loc *time.Location) error {
	if f.Sep == 0 {
		f.Sep = ','
	}
	if f.Decimal == "" {
		f.Decimal = "."
	}
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cw := csv.NewWriter(w)
	cw.Comma = f.Sep
	cw.UseCRLF = true
	if err := cw.Write(header[:]); err != nil {
		return err
	}
	for _, k := range keys {
		parts := strings.SplitN(k, "|", 3)
		if len(parts) != 3 {
			continue
		}
		name := names[parts[0]]
		if name == "" {
			name = parts[0]
		}
		for _, p := range h[k] {
			used := strconv.FormatFloat(p.U, 'f', 1, 64)
			if f.Decimal != "." {
				used = strings.Replace(used, ".", f.Decimal, 1)
			}
			t := time.Unix(p.T, 0).In(loc).Format("2006-01-02 15:04")
			if err := cw.Write([]string{t, name, parts[1], parts[2], used}); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}
