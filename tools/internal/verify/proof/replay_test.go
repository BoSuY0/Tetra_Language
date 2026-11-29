package proof

import (
	"strings"
	"testing"
)

func TestReplayFieldsFailClosed(t *testing.T) {
	const header = `{"schema":"tetra.test.build-replay.v1","mode":"replay","tests":[`
	const good = `{"test":"./p/TestA","inside_record":true,"reason":"","entries":[` +
		`{"index":0,"entry":"Build","status":"equal","unrecordable":false,"reason":""}]}`
	for _, tc := range []struct {
		name, raw string
		wantEqual bool
	}{
		{"equal", header + good + `]}`, true},
		{"shadow mode", strings.Replace(header, `"replay"`, `"shadow"`, 1) + good + `]}`, false},
		{"shadow status", header + strings.Replace(good, `"equal"`, `"shadow_equal"`, 1) + `]}`, false},
		{"bare name", header + strings.Replace(good, `./p/TestA`, `TestA`, 1) + `]}`, false},
		{"subtest", header + strings.Replace(good, `./p/TestA`, `./p/TestA/Sub`, 1) + `]}`, false},
		{"missing inside record", header + strings.Replace(good,
			`"inside_record":true,`, "", 1) + `]}`, false},
		{"false inside record", header + strings.Replace(good, `"inside_record":true`,
			`"inside_record":false`, 1) + `]}`, false},
		{"refusal reason", header + strings.Replace(good, `"reason":""`,
			`"reason":"unknown attribution"`, 1) + `]}`, false},
		{"missing entry", header + strings.Replace(good, `"entry":"Build",`, "", 1) + `]}`, false},
		{"missing status", header + strings.Replace(good, `"status":"equal",`, "", 1) + `]}`, false},
		{"missing bool", header + strings.Replace(good, `"unrecordable":false,`, "", 1) + `]}`, false},
		{"unrecordable", header + strings.Replace(good, `"unrecordable":false`,
			`"unrecordable":true`, 1) + `]}`, false},
		{"changed", header + strings.Replace(good,
			`"status":"equal"`, `"status":"changed"`, 1) + `]}`, false},
		{"unknown status", header + strings.Replace(good,
			`"status":"equal"`, `"status":"unknown"`, 1) + `]}`, false},
		{"duplicate", header + good + `,` + good + `]}`, false},
		{"unknown attribution", header + strings.Replace(good, `./p/TestA`, `unknown`, 1) + `]}`, false},
		{"missing test", header + `]}`, false},
		{"trailing JSON", header + good + `]} {}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := ReadReplay(strings.NewReader(tc.raw))
			got := err == nil && report.equal("./p/TestA")
			if got != tc.wantEqual {
				t.Fatalf("equal=%t, error=%v", got, err)
			}
		})
	}
}

func TestClaimsReportEvenWhenTestsPass(t *testing.T) {
	report, err := ReadReplay(strings.NewReader(`{"schema":"tetra.test.build-replay.v1",` +
		`"mode":"shadow","tests":[{"test":"./p/TestA","inside_record":false,` +
		`"reason":"output digest changed","entries":[{"index":3,"entry":"Build",` +
		`"status":"changed","unrecordable":false,"reason":""}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	changes, err := report.Changes()
	if err != nil || len(changes) != 1 || changes[0].TestID != "./p/TestA" || changes[0].Index != 3 {
		t.Fatalf("changes = %+v, %v", changes, err)
	}
	for _, tc := range []struct {
		name  string
		claim Claim
		want  string
	}{
		{"no output", Claim{Kind: "no-output-change", ReplayCoverageComplete: true}, "violated"},
		{"only X", Claim{Kind: "only-programs-using", Feature: "X", UsageComplete: true,
			ReplayCoverageComplete: true, FeatureUse: map[string]bool{"./p/TestA#3": true}}, "holds"},
		{"other program", Claim{Kind: "only-programs-using", Feature: "X", UsageComplete: true,
			ReplayCoverageComplete: true, FeatureUse: map[string]bool{"./p/TestA#3": false}}, "violated"},
		{"unknown use", Claim{Kind: "only-programs-using", Feature: "X", UsageComplete: true,
			ReplayCoverageComplete: true, FeatureUse: map[string]bool{}}, "unknown"},
		{"coverage missing", Claim{Kind: "only-programs-using", Feature: "X", UsageComplete: true,
			FeatureUse: map[string]bool{"p/TestA#3": true}}, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := CheckClaim(report, tc.claim); got.Status != tc.want {
				t.Fatalf("claim = %+v", got)
			}
		})
	}
}

func TestClaimDoesNotAcceptIncompleteVerdict(t *testing.T) {
	report, err := ReadReplay(strings.NewReader(`{"schema":"tetra.test.build-replay.v1",` +
		`"mode":"shadow","tests":[{"test":"./p/TestA","inside_record":false,` +
		`"reason":"unknown attribution","entries":[{"index":0,"entry":"Build",` +
		`"status":"equal","unrecordable":false,"reason":""}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := CheckClaim(report, Claim{Kind: "no-output-change", ReplayCoverageComplete: true})
	if got.Status != "unknown" {
		t.Fatalf("incomplete verdict accepted: %+v", got)
	}
}
