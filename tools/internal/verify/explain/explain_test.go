package explain

import (
	"testing"
	"time"

	"tetra_language/tools/internal/verify/maps"
)

func TestExplainNoMapAndMisses(t *testing.T) {
	misses := []Miss{{Test: "pkg/TestA", ChangedFiles: []string{"x.go"}}}
	got, err := Explain("x.go", nil, misses, map[string]time.Duration{"pkg/TestA": 12 * time.Second})
	if err != nil || got.MapKnown || len(got.Tests) != 1 || got.Tests[0].Seconds != 12 ||
		got.Tests[0].Mapped || got.Tests[0].MissRecords != 1 {
		t.Fatalf("unexpected explanation: %+v, %v", got, err)
	}
	notices, err := UncheckedChanges([]string{"F"}, []string{"pkg/TestA"}, nil, nil, nil)
	if err != nil || len(notices) != 1 || notices[0].Known {
		t.Fatalf("unknown map must not claim no test reached F: %+v, %v", notices, err)
	}
}

func TestRecordedMapAndUncheckedChanges(t *testing.T) {
	source := maps.Sources{Digest: "source", Files: map[string]maps.SourceFile{
		"x.go": {Functions: []maps.Function{{ID: "x.go:F"}, {ID: "x.go:G"}}},
	}}
	reach := func(test string, hit bool) RecordedReach {
		return RecordedReach{Image: "image", Reach: maps.Reachability{
			TestID: test, Image: "image", SourceDigest: "source", Complete: true,
			Reached: map[string]bool{"x.go:F": hit},
		}}
	}
	recorded := RecordedMap{Image: "image", Sources: source, Tests: map[string]RecordedReach{
		"pkg/A": reach("pkg/A", false), "pkg/B": reach("pkg/B", true),
		"pkg/wrong": reach("pkg/B", true),
	}}
	got, err := Explain("x.go:F", recorded, nil, map[string]time.Duration{"pkg/B": 40 * time.Second})
	if err != nil || !got.MapKnown || len(got.Tests) != 1 || got.Tests[0].ID != "pkg/B" ||
		!got.Tests[0].CostKnown || got.Tests[0].Seconds != 40 {
		t.Fatalf("unexpected mapped explanation: %+v, %v", got, err)
	}
	cases := []struct {
		name  string
		ran   []string
		want  int
		known bool
	}{
		{"unreached", []string{"pkg/A"}, 1, true},
		{"reached", []string{"pkg/B"}, 0, false},
		{"partial", []string{"pkg/A", "pkg/unknown"}, 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := UncheckedChanges([]string{"x.go:F"}, tc.ran, recorded, nil, nil)
			if err != nil || len(got) != tc.want || (tc.want != 0 && got[0].Known != tc.known) {
				t.Fatalf("unexpected notice: %+v, %v", got, err)
			}
		})
	}
	bad := recorded
	bad.Image = "different"
	got, _ = Explain("x.go:F", bad, nil, nil)
	if got.MapKnown {
		t.Fatal("map from another image was accepted")
	}
}
