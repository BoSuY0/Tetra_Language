package testkit

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func TestNativeRollupReadsCurrentValuesAndRejectsChangedLayout(t *testing.T) {
	const header = "1000-9000 ---p 00000000 00:00 0             [rollup]\n"
	field := func(label string, value int) string { return fmt.Sprintf("%-16s%8d kB\n", label, value) }
	record := header + field("Rss:", 16) + field("Pss:", 4) +
		field("Private_Hugetlb:", 0) + field("AnonHugePages:", 8)
	var layout nativeRollupLayoutV10c
	// Use the same kind of mutable read buffer as the live observer.
	buf := []byte(record)
	current := unsafe.String(unsafe.SliceData(buf), len(buf))
	if _, err := parseNativeSmapsV10c(current); err != nil {
		t.Fatal(err)
	}
	layout.learn(current)
	clear(buf)
	for _, tc := range []struct {
		name, input string
		fast, bad   bool
	}{
		{"original", record, true, false},
		{"different values", header + field("Rss:", 12345678) + field("Pss:", 1) +
			field("Private_Hugetlb:", 7) + field("AnonHugePages:", 0), true, false},
		{"moved mapping", strings.Replace(record, "9000", "8000", 1), false, false},
		{"mapping overlaps", record + record, false, true},
		{"extra field", record + field("Locked:", 1), false, false},
		{"duplicate resident field", strings.Replace(record, "Pss:", "Rss:", 1), false, true},
		{"different units", strings.Replace(record, "16 kB", "16 MB", 1), false, true},
		{"overflow column", strings.Replace(record, "      16", "123456789", 1), false, false},
		{"negative", strings.Replace(record, "      16", "      -1", 1), false, true},
		{"invalid digit", strings.Replace(record, "      16", "      1x", 1), false, true},
		{
			"embedded newline in an ignored field",
			strings.Replace(record, "       0", "\nRss: 42", 1), false, true,
		},
		{
			"invalid label boundary",
			strings.Replace(record, "Private_Hugetlb:       0", "Private_Hugetlb:bad-rng ", 1), false, true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := parseNativeSmapsV10c(tc.input)
			got, fast := layout.parse(tc.input)
			if (err != nil) != tc.bad || fast != tc.fast || fast && got != want {
				t.Fatalf("layout: %+v, handled=%t; full parser: %+v, err=%v", got, fast, want, err)
			}
		})
	}
}

func TestNativeRollupLayoutOnlyLearnsSingleKernelRecords(t *testing.T) {
	const header = "1000-9000 ---p 00000000 00:00 0 [rollup]\n"
	const rss = "Rss:                   9 kB\n"
	const pss = "Pss:                   5 kB\n"
	for _, text := range []string{
		strings.Replace(header+rss+pss, " [rollup]", "", 1),
		header + rss + pss + rss, header + rss + rss, header + pss + pss, header + rss + "Pss: 5 kB\n",
		header + rss + pss + strings.Repeat("Locked:                0 kB\n", 64),
	} {
		var layout nativeRollupLayoutV10c
		layout.learn(text)
		if _, ok := layout.parse(text); ok {
			t.Fatal("accepted a non-rollup, incomplete, oversized or ambiguous layout")
		}
	}
	var layout nativeRollupLayoutV10c
	layout.learn(header + pss + rss)
	if got, ok := layout.parse(header + pss + rss); !ok ||
		got != (NativeResidentV10c{RSS: 9, PSS: 5}) {
		t.Fatalf("optional huge field, different field order: %+v, %t", got, ok)
	}
}

func TestNativeRSSOnlyUsesCompleteEntryInputs(t *testing.T) {
	ok := nativeRSSStopReportV10c{loaded: true, size: 84, info: nativeRSSSyscallInfoV10c{
		Op: 3, Arch: 0xc000003e, Data: [8]uint64{syscall.SYS_MMAP, 11, 22, 33, 44, 55, 66, 77},
	}}
	want := syscall.PtraceRegs{
		Orig_rax: syscall.SYS_MMAP, Rdi: 11, Rsi: 22, Rdx: 33, R10: 44, R8: 55, R9: 66,
	}
	if got, used := ok.entryInputs(); !used || got != want {
		t.Fatalf("entry fields: %+v, used=%t", got, used)
	}
	for _, alter := range []func(*nativeRSSStopReportV10c){
		func(p *nativeRSSStopReportV10c) { p.loaded = false },
		func(p *nativeRSSStopReportV10c) { p.size-- },
		func(p *nativeRSSStopReportV10c) { p.info.Op = 1 },
		func(p *nativeRSSStopReportV10c) { p.info.Op = 2 },
		func(p *nativeRSSStopReportV10c) { p.info.Arch = 0 },
		func(p *nativeRSSStopReportV10c) { p.errno = syscall.EIO },
	} {
		report := ok
		alter(&report)
		if _, used := report.entryInputs(); used {
			t.Fatalf("used incomplete or non-entry report: %+v", report)
		}
	}
}

func BenchmarkNativeSmapsRollupParsing(b *testing.B) {
	raw, err := os.ReadFile("/proc/self/smaps_rollup")
	if os.IsNotExist(err) {
		b.Skip("this kernel lacks smaps_rollup")
	}
	if err != nil {
		b.Fatal(err)
	}
	text := string(raw)
	want, err := parseNativeSmapsV10c(text)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("general", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := parseNativeSmapsV10c(text)
			if err != nil || got != want {
				b.Fatal(got, err)
			}
		}
	})
	b.Run("validated_labels", func(b *testing.B) {
		var layout nativeRollupLayoutV10c
		layout.learn(text)
		if _, ok := layout.parse(text); !ok {
			b.Skip("this kernel uses a different rollup layout")
		}
		b.ReportAllocs()
		for b.Loop() {
			if got, ok := layout.parse(text); !ok || got != want {
				b.Fatal(got, ok)
			}
		}
	})
}
