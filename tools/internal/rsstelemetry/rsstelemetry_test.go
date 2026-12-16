package rsstelemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExitRSSPreservesPeakAndSeparatesSharedPages(t *testing.T) {
	s := Sample{Schema: Schema, Method: MethodLinuxExitRSS, TargetOS: "linux", Program: "tiny"}
	status := []byte("VmHWM: 64 kB\nVmRSS: 40 kB\n")
	rollup := []byte("Shared_Clean: 8 kB\nShared_Dirty: 4 kB\nPrivate_Clean: 4 kB\n" +
		"Private_Dirty: 24 kB\nPss: 36 kB\n")
	if err := RecordExit(&s, status, rollup); err != nil {
		t.Fatal(err)
	}
	if err := Validate(s); err != nil {
		t.Fatal(err)
	}
	want := ExitMemory{28 * 1024, 12 * 1024, 36 * 1024}
	if s.RSSPeakBytes != 65536 || s.RSSCurrentBytes != 40960 ||
		s.ExitMemory == nil || *s.ExitMemory != want {
		t.Fatalf("unexpected exit RSS: %+v, snapshot: %+v", s, s.ExitMemory)
	}
	s.RSSPeakSource = PeakSourceWait4RusageMaxRSS
	if Validate(s) == nil {
		t.Fatal("accepted a launcher peak as post-exec evidence")
	}
}

func TestExitRSSRequiresPeakButToleratesMissingRollup(t *testing.T) {
	var s Sample
	for _, status := range []string{
		"VmRSS: 4 kB", "VmHWM: 4 kB", "VmHWM: 1 kB\nVmRSS: 4 kB",
		"VmHWM: 4 MB\nVmRSS: 4 kB", "VmHWM: 18014398509481984 kB\nVmRSS: 4 kB",
	} {
		if RecordExit(&s, []byte(status), nil) == nil {
			t.Fatalf("accepted invalid status %q", status)
		}
	}
	if err := RecordExit(&s, []byte("VmRSS: 4 kB\nVmHWM: 4 kB"), nil); err != nil ||
		s.ExitMemory != nil || len(s.Notes) == 0 {
		t.Fatalf("expected unavailable breakdown, got %+v: %v", s, err)
	}
}

func TestReadFileAcceptsValidLinuxRSSSidecar(t *testing.T) {
	dir := t.TempDir()
	path := writeRSSSidecar(t, dir, "rss.json", validRSSSampleMap())

	sample, err := ReadFile(path, dir)
	if err != nil {
		t.Fatalf("ReadFile valid sidecar: %v", err)
	}
	if sample.Schema != Schema {
		t.Fatalf("schema = %q, want %q", sample.Schema, Schema)
	}
	if sample.Method != MethodLinuxProcfsWait4RSSSamplerV1 {
		t.Fatalf(
			"method = %q, want %q",
			sample.Method,
			MethodLinuxProcfsWait4RSSSamplerV1,
		)
	}
	if sample.RSSCurrentBytes != 4096 || sample.RSSPeakBytes != 8192 ||
		sample.SampleCount != 2 {
		t.Fatalf("unexpected RSS counters: %+v", sample)
	}
}

func TestReadFileAcceptsPeakOnlySidecarWithoutCurrentSample(t *testing.T) {
	dir := t.TempDir()
	raw := validRSSSampleMap()
	raw["sample_count"] = 0
	raw["rss_current_bytes"] = 0
	raw["samples"] = []map[string]any{}
	path := writeRSSSidecar(t, dir, "rss.json", raw)

	sample, err := ReadFile(path, dir)
	if err != nil {
		t.Fatalf("ReadFile peak-only sidecar: %v", err)
	}
	if sample.SampleCount != 0 || sample.RSSPeakBytes == 0 {
		t.Fatalf("sample = %+v, want peak-only sample", sample)
	}
}

func TestReadFileRejectsInvalidMethodSchemaAndOS(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field string
		value any
		want  string
	}{
		{name: "heap schema", field: "schema", value: "tetra.runtime.heap_telemetry.v1", want: "schema"},
		{name: "memstats method", field: "method", value: "MemStats", want: "method"},
		{name: "allocation method", field: "method", value: "allocation_report_summary", want: "method"},
		{
			name:  "heap method",
			field: "method",
			value: "tetra_linux_x64_heap_telemetry_v1",
			want:  "method",
		},
		{name: "target os", field: "target_os", value: "darwin", want: "target_os"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			raw := validRSSSampleMap()
			raw[tc.field] = tc.value
			path := writeRSSSidecar(t, dir, "rss.json", raw)

			_, err := ReadFile(path, dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ReadFile error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestReadFileRejectsImpossibleRSSInvariants(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
		want string
	}{
		{
			name: "peak below current",
			edit: func(raw map[string]any) {
				raw["rss_current_bytes"] = 8192
				raw["rss_peak_bytes"] = 4096
			},
			want: "rss_peak_bytes",
		},
		{
			name: "current without sample",
			edit: func(raw map[string]any) {
				raw["sample_count"] = 0
				raw["rss_current_bytes"] = 4096
				raw["samples"] = []map[string]any{}
			},
			want: "sample_count",
		},
		{
			name: "finished before started",
			edit: func(raw map[string]any) {
				raw["started_unix_nano"] = int64(200)
				raw["finished_unix_nano"] = int64(100)
			},
			want: "finished_unix_nano",
		},
		{
			name: "zero sample rss",
			edit: func(raw map[string]any) {
				raw["samples"] = []map[string]any{{"unix_nano": int64(101), "rss_bytes": uint64(0)}}
			},
			want: "samples",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			raw := validRSSSampleMap()
			tc.edit(raw)
			path := writeRSSSidecar(t, dir, "rss.json", raw)

			_, err := ReadFile(path, dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ReadFile error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestReadFileV2RejectsSteadyStateWithoutRequiredPhaseSequence(t *testing.T) {
	dir := t.TempDir()
	raw := validRSSV2SampleMap()
	raw["samples"] = []map[string]any{
		{
			"phase":         "startup",
			"unix_nano":     int64(110),
			"rss_bytes":     uint64(4096),
			"mapping_count": uint64(30),
		},
		{
			"phase":         "steady_round_1",
			"unix_nano":     int64(120),
			"rss_bytes":     uint64(4096),
			"mapping_count": uint64(31),
		},
		{
			"phase":         "pre_exit",
			"unix_nano":     int64(130),
			"rss_bytes":     uint64(4096),
			"mapping_count": uint64(31),
		},
	}
	path := writeRSSSidecar(t, dir, "rss-v2.json", raw)

	_, err := ReadFile(path, dir)
	if err == nil || !strings.Contains(err.Error(), "post_warmup") {
		t.Fatalf(
			"ReadFile v2 missing phase sequence = %v, want post_warmup rejection",
			err,
		)
	}
}

func TestReadFileV2AcceptsRequiredSteadyStatePhaseSequence(t *testing.T) {
	dir := t.TempDir()
	path := writeRSSSidecar(t, dir, "rss-v2.json", validRSSV2SampleMap())

	sample, err := ReadFile(path, dir)
	if err != nil {
		t.Fatalf("ReadFile v2 phase sidecar: %v", err)
	}
	if sample.Schema != SchemaV2 {
		t.Fatalf("schema = %q, want %q", sample.Schema, SchemaV2)
	}
}

func TestReadFileV2RejectsMissingLinuxMappingCount(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
		want string
	}{
		{
			name: "top level",
			edit: func(raw map[string]any) {
				delete(raw, "mapping_count")
			},
			want: "mapping_count",
		},
		{
			name: "sample",
			edit: func(raw map[string]any) {
				samples := raw["samples"].([]map[string]any)
				delete(samples[0], "mapping_count")
			},
			want: "samples[0] mapping_count",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			raw := validRSSV2SampleMap()
			tc.edit(raw)
			path := writeRSSSidecar(t, dir, "rss-v2.json", raw)

			_, err := ReadFile(path, dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf(
					"ReadFile v2 missing mapping count = %v, want %q",
					err,
					tc.want,
				)
			}
		})
	}
}

func TestLinuxProcessReadersCaptureCurrentProcessMappingData(t *testing.T) {
	if runtime.GOOS != TargetOSLinux {
		t.Skip("linux procfs readers are only available on linux")
	}
	pid := os.Getpid()
	mappingCount, ok := ReadProcessMappingCount(pid)
	if !ok || mappingCount == 0 {
		t.Fatalf(
			"ReadProcessMappingCount(%d) = %d, %v; want non-zero",
			pid,
			mappingCount,
			ok,
		)
	}
	if raw, ok := ReadProcessSmapsRollup(pid); ok &&
		!strings.Contains(string(raw), "Rss:") {
		t.Fatalf("ReadProcessSmapsRollup(%d) missing Rss line", pid)
	}
}

func TestReadFileRejectsArtifactOutsideRoot(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	path := writeRSSSidecar(t, outside, "rss.json", validRSSSampleMap())

	_, err := ReadFile(path, dir)
	if err == nil || !strings.Contains(err.Error(), "artifact root") {
		t.Fatalf("ReadFile outside root = %v, want artifact root rejection", err)
	}
}

func validRSSV2SampleMap() map[string]any {
	return map[string]any{
		"schema":                 SchemaV2,
		"method":                 MethodLinuxProcfsPhaseRSSSamplerV2,
		"program":                "allocation_tetra",
		"pid":                    1234,
		"target_os":              TargetOSLinux,
		"target_arch":            "amd64",
		"workload_kind":          "steady_state",
		"started_unix_nano":      int64(100),
		"finished_unix_nano":     int64(200),
		"exit_status":            0,
		"sample_interval_micros": uint64(500),
		"sample_count":           uint64(5),
		"rss_current_bytes":      uint64(4096),
		"rss_peak_bytes":         uint64(8192),
		"rss_peak_source":        PeakSourceWait4RusageMaxRSS,
		"mapping_count":          uint64(32),
		"ru_maxrss_raw":          uint64(8),
		"ru_maxrss_unit":         UnitKilobytes,
		"samples": []map[string]any{
			{
				"phase":         "startup",
				"unix_nano":     int64(110),
				"rss_bytes":     uint64(4096),
				"mapping_count": uint64(30),
			},
			{
				"phase":         "post_warmup",
				"unix_nano":     int64(120),
				"rss_bytes":     uint64(4096),
				"mapping_count": uint64(31),
			},
			{
				"phase":         "steady_round_1",
				"unix_nano":     int64(130),
				"rss_bytes":     uint64(4096),
				"mapping_count": uint64(31),
			},
			{
				"phase":         "post_drain",
				"unix_nano":     int64(140),
				"rss_bytes":     uint64(4096),
				"mapping_count": uint64(31),
			},
			{
				"phase":         "pre_exit",
				"unix_nano":     int64(150),
				"rss_bytes":     uint64(4096),
				"mapping_count": uint64(32),
			},
		},
		"notes": []string{"test fixture"},
	}
}

func validRSSSampleMap() map[string]any {
	return map[string]any{
		"schema":                 Schema,
		"method":                 MethodLinuxProcfsWait4RSSSamplerV1,
		"program":                "allocation_tetra",
		"pid":                    1234,
		"target_os":              TargetOSLinux,
		"target_arch":            "amd64",
		"started_unix_nano":      int64(100),
		"finished_unix_nano":     int64(200),
		"exit_status":            0,
		"sample_interval_micros": uint64(500),
		"sample_count":           uint64(2),
		"rss_current_bytes":      uint64(4096),
		"rss_peak_bytes":         uint64(8192),
		"rss_peak_source":        PeakSourceWait4RusageMaxRSS,
		"ru_maxrss_raw":          uint64(8),
		"ru_maxrss_unit":         UnitKilobytes,
		"samples": []map[string]any{
			{"unix_nano": int64(110), "rss_bytes": uint64(4096)},
			{"unix_nano": int64(120), "rss_bytes": uint64(4096)},
		},
		"notes": []string{"test fixture"},
	}
}

func writeRSSSidecar(t *testing.T, dir string, name string, raw map[string]any) string {
	t.Helper()
	path := filepath.Join(dir, name)
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal sidecar: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write sidecar: %v", err)
	}
	return path
}
