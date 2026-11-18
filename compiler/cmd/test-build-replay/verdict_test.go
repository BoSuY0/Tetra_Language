package main

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func TestPerTestVerdictsFailClosed(t *testing.T) {
	for _, test := range []struct {
		name     string
		entries  []entryledger.Entry
		results  []result
		expected []string
		want     string
	}{
		{"missing manifest", []entryledger.Entry{{Test: "TestA"}},
			[]result{{Status: "shadow_equal"}}, nil, "manifest missing"},
		{"missing entry", nil, nil, []string{"TestA"}, "missing entry"},
		{"unknown", []entryledger.Entry{{Test: "unknown"}},
			[]result{{Unrecordable: true}}, []string{"TestA"}, "unknown attribution"},
		{"unrecordable", []entryledger.Entry{{Test: "TestA"}},
			[]result{{Unrecordable: true}}, []string{"TestA"}, "unrecordable entry"},
		{"changed", []entryledger.Entry{{Test: "TestA"}},
			[]result{{Status: "changed"}}, []string{"TestA"}, "digest changed"},
		{"shadow equal", []entryledger.Entry{{Test: "TestA"}},
			[]result{{Status: "shadow_equal"}}, []string{"TestA"}, "shadow replay only"},
	} {
		t.Run(test.name, func(t *testing.T) {
			verdicts := perTestVerdicts(test.entries, test.results, test.expected)
			for _, verdict := range verdicts {
				if verdict.Test == "TestA" {
					if verdict.InsideRecord || !strings.Contains(verdict.Reason, test.want) {
						t.Fatalf("verdict = %+v", verdict)
					}
					return
				}
			}
			t.Fatal("missing TestA verdict")
		})
	}
}
