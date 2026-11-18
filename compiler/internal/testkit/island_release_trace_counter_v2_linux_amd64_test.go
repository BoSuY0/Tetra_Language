//go:build linux && amd64

package testkit

import "testing"

func islandTraceCanDrainByScanV2(births []*islandTraceBirthV2) bool {
	for _, birth := range births {
		if birth.releases != 1 {
			return false
		}
	}
	return true
}

func TestIslandTraceDrainCounterMatchesScanV2(t *testing.T) {
	for _, test := range []struct {
		name         string
		steps        []string
		want         []bool
		reuseAddress bool
	}{
		{name: "no births", steps: []string{"check"}, want: []bool{true}},
		{name: "pending then both drains", steps: []string{
			"birth", "first release", "birth", "first drain", "second release",
			"first drain", "second drain",
		}, want: []bool{false, true, false, false, true, true, true}},
		{name: "address reuse", steps: []string{
			"birth", "first release", "birth", "second release",
		}, want: []bool{false, true, false, true}, reuseAddress: true},
		{name: "duplicate release", steps: []string{
			"birth", "birth", "first release", "first release", "second release",
			"first release", "second drain",
		}, want: []bool{false, false, false, false, false, false, false}},
		{name: "duplicate release after first drain", steps: []string{
			"birth", "birth", "first release", "second release", "first drain",
			"second release", "second drain",
		}, want: []bool{false, false, false, true, true, false, false}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var births islandTraceBirthsV2
			for i, step := range test.steps {
				switch step {
				case "check":
				case "birth":
					base := (uint64(len(births.all)) + 1) * 4096
					if test.reuseAddress {
						base = 4096
					}
					births.add(&islandTraceBirthV2{base: base, generation: uint64(i)})
				case "first release":
					births.release(births.all[0])
				case "second release":
					births.release(births.all[1])
				case "first drain":
					if births.canDrain() {
						births.all[0].drains++
					}
				case "second drain":
					if births.canDrain() {
						births.all[1].drains++
					}
				default:
					t.Fatalf("unknown trace step %q", step)
				}
				if scan := islandTraceCanDrainByScanV2(births.all); scan != test.want[i] ||
					births.canDrain() != scan {
					t.Fatalf("step %d (%s): drain = %t, scan = %t, want %t",
						i, step, births.canDrain(), scan, test.want[i])
				}
			}
		})
	}
}

func BenchmarkIslandTraceDrainV2(b *testing.B) {
	// The largest debug row in TestIslandNativeRowsV14Loops has 4,000
	// authenticated births and the same number of retained drains.
	var births islandTraceBirthsV2
	for range 4000 {
		birth := &islandTraceBirthV2{}
		births.add(birth)
		births.release(birth)
	}
	for _, test := range []struct {
		name     string
		canDrain func() bool
	}{
		{"scan", func() bool { return islandTraceCanDrainByScanV2(births.all) }},
		{"counter", births.canDrain},
	} {
		b.Run(test.name, func(b *testing.B) {
			for b.Loop() {
				for range births.all {
					if !test.canDrain() {
						b.Fatal("drain rejected after every birth was released")
					}
				}
			}
		})
	}
}
