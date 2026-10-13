//go:build linux && amd64

package testkit

import "testing"

func TestGlobalOwnedPeakRSSV8Status(t *testing.T) {
	for _, row := range []struct {
		name, status string
		want         int64
		bad          bool
	}{
		{"exact", "Name:\tprogram\nVmHWM:\t  2048 kB\nVmRSS:\t64 kB\n", 2048, false},
		{"zero", "VmHWM: 0 kB", 0, false},
		{"missing", "VmRSS: 2048 kB", 0, true},
		{"negative", "VmHWM: -4 kB", 0, true},
		{"units", "VmHWM: 2048 MB", 0, true},
		{"extra", "VmHWM: 2048 kB extra", 0, true},
		{"invalid", "VmHWM: nope kB", 0, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := parseGlobalNativePeakRSSV8(row.status)
			if (err != nil) != row.bad || got != row.want {
				t.Fatalf("peak = %d, %v; want %d, error %t", got, err, row.want, row.bad)
			}
		})
	}
}
