//go:build linux && amd64

package testkit

import "testing"

func TestGlobalOwnedPeakRSSV8Status(t *testing.T) {
	header := "1000-2000 rw-p 00000000 00:00 0\n"
	for _, row := range []struct {
		name, status string
		want         int64
		bad          bool
	}{
		{"exact", header + "Rss: 2048 kB\nPss: 1024 kB\n", 2048, false},
		{"zero", header + "Rss: 0 kB\nPss: 0 kB", 0, false},
		{"missing", "VmRSS: 2048 kB", 0, true},
		{"negative", header + "Rss: -4 kB\nPss: 0 kB", 0, true},
		{"units", header + "Rss: 2048 MB\nPss: 0 kB", 0, true},
		{"extra", header + "Rss: 2048 kB extra\nPss: 0 kB", 0, true},
		{"invalid", header + "Rss: nope kB\nPss: 0 kB", 0, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := parseGlobalNativePeakRSSV8(row.status)
			if (err != nil) != row.bad || got != row.want {
				t.Fatalf("peak = %d, %v; want %d, error %t", got, err, row.want, row.bad)
			}
		})
	}
}
