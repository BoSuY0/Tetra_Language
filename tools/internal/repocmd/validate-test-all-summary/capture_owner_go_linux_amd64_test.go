//go:build linux && amd64

package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

func ownerCanonicalGoFixture(t *testing.T, raw, exit string, retain bool) ownerCaptureFixture {
	t.Helper()
	f := newOwnerCaptureFixture(t)
	family := testallplan.ChildFamily{
		ID: testallplan.GoRosterFamily, ParentStep: "repo test script",
		Protocol: testallplan.GoRosterProtocol,
		Coverage: testallplan.GoRosterSubset, SnapshotSHA256: strings.Repeat("d", 64),
		Environment: canonicalGoEnv,
		Required: []testallplan.Child{
			{ID: "go-package/" + goFixturePkg, ResultMode: testallplan.GoPackageTerminal,
				Target: testallplan.FullPlatform},
			{ID: goFixtureCase, ResultMode: testallplan.ResultRun, Target: testallplan.FullPlatform},
			{ID: goFixtureCase + "Missing", ResultMode: testallplan.ResultRun,
				Target: testallplan.FullPlatform},
		},
	}
	var err error
	family.RevisionSHA256, err = family.Digest()
	if err != nil {
		t.Fatal(err)
	}
	f.plan.NestedInventory.Families = []testallplan.ChildFamily{family}
	planBytes, err := json.Marshal(f.plan)
	if err != nil {
		t.Fatal(err)
	}
	f.pin = ownerCaptureSHA(planBytes)
	if err := os.WriteFile(f.planPath, planBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	f.writeProducerPlan(t, f.plan)
	scratch := t.TempDir()
	t.Setenv("TETRA_TEST_ALL_NESTED_SCRATCH", scratch)
	t.Setenv("TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS", "")
	if retain {
		t.Setenv("TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS", "1")
	}
	for k, v := range canonicalGoEnv {
		if strings.HasPrefix(k, "TETRA_") || k == "GOWORK" || k == "GOENV" {
			t.Setenv(k, v)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	sink := filepath.Join(scratch, "canonical-go")
	if err := os.Mkdir(sink, 0o700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"GOVERSION": "go1.26.5"}
	for k, v := range canonicalGoEnv {
		env[k] = v
	}
	env["GOWORK"], env["GOENV"] = filepath.Join(cwd, "go.work"), ""
	if err := captureWrite(sink, "environment.json", env); err != nil {
		t.Fatal(err)
	}
	stream := filepath.Join(sink, "stdout.jsonl")
	if err := os.WriteFile(stream, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"nested-go", f.report, exit}, canonicalGoArgv...)
	f.capture(t, args...)
	f.capture(t, "finish", f.report)
	if err := os.Remove(stream); err != nil {
		t.Fatal(err)
	}
	return f
}

type ownerGoTestUnit struct {
	ownerTestUnit
	Family string `json:"family_id"`
	Action string `json:"terminal_action"`
}

type ownerGoTestIndex struct {
	Schema      string `json:"schema"`
	CanonicalGo *struct {
		Observation ownerTestOriginal `json:"observation"`
		Stream      ownerTestOriginal `json:"stream"`
	} `json:"canonical_go"`
	Units []ownerGoTestUnit `json:"units"`
}

func sealOwnerGoFixture(t *testing.T, f ownerCaptureFixture, v2 bool, diagnostic io.Writer) (
	ownerGoTestIndex, []byte) {
	t.Helper()
	args := f.args()
	if v2 {
		args = append(args, "--canonical-go-originals")
	}
	var out bytes.Buffer
	if code := runTestAllCapture(args, &out, diagnostic); code != 0 {
		t.Fatalf("owner seal exited %d", code)
	}
	raw := readOwnerCaptureFixture(t, filepath.Join(f.owner, f.plan.AttemptID,
		testallcapture.IndexName))
	var index ownerGoTestIndex
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != ownerCaptureSHA(raw) {
		t.Fatal("owner seal did not return the exact index digest")
	}
	return index, raw
}

func TestOwnerCanonicalGoRetainsExactNamedOriginal(t *testing.T) {
	for _, tc := range []struct{ action, exit string }{{"pass", "0"}, {"fail", "1"}} {
		t.Run(tc.action, func(t *testing.T) {
			terminal := fmt.Sprintf(" { \"Test\" : \"TestExact\", \"Package\" : %q, \"Action\" : %q } \n",
				goFixturePkg, tc.action)
			stream := goFixtureEvent("start", goFixturePkg, "") + goFixtureEvent("run", goFixturePkg,
				"TestExact") +
				terminal + goFixtureEvent(tc.action, goFixturePkg, "")
			f := ownerCanonicalGoFixture(t, stream, tc.exit, true)
			var diagnostic bytes.Buffer
			index, _ := sealOwnerGoFixture(t, f, true, &diagnostic)
			if diagnostic.Len() != 0 || index.Schema != "tetra.test-all.original-index.v2" ||
				index.CanonicalGo == nil {
				t.Fatalf("missing v2 canonical Go index: %s", diagnostic.String())
			}
			checkOriginal := func(ref ownerTestOriginal, name string, want []byte) {
				t.Helper()
				if ref.Name != name || ref.SHA256 != ownerCaptureSHA(want) || ref.Missing != "" ||
					!bytes.Equal(readOwnerCaptureFixture(t, filepath.Join(f.owner, f.plan.AttemptID,
						ref.StoredAs)), want) {
					t.Fatalf("did not retain the original %s: %#v", name, ref)
				}
			}
			source := readOwnerCaptureFixture(t, filepath.Join(f.report,
				testallcapture.CanonicalGoStreamName))
			if !bytes.Equal(source, []byte(stream)) {
				t.Fatal("producer did not keep the exact stream after scratch loss")
			}
			checkOriginal(index.CanonicalGo.Stream, testallcapture.CanonicalGoStreamName, source)
			obs := readOwnerCaptureFixture(t, filepath.Join(f.report,
				testallcapture.CanonicalGoObservationName))
			checkOriginal(index.CanonicalGo.Observation, testallcapture.CanonicalGoObservationName, obs)
			var invocation canonicalGoReceipt
			if err := json.Unmarshal(obs, &invocation); err != nil || invocation.Exit == nil ||
				fmt.Sprint(*invocation.Exit) != tc.exit || invocation.RawSHA256 != ownerCaptureSHA(source) ||
				invocation.PlanSHA != f.pin || invocation.FamilyRevision !=
				f.plan.NestedInventory.Families[0].RevisionSHA256 ||
				invocation.captureIdentity.Identity != f.plan.Identity {
				t.Fatalf("retained Go invocation is not the exact observed attempt: %v", err)
			}
			if len(index.Units) != len(f.plan.RequiredSteps)+3 {
				t.Fatalf("wrong number of planned units: %d", len(index.Units))
			}
			for _, row := range index.Units[len(f.plan.RequiredSteps):] {
				if row.Family != testallplan.GoRosterFamily || row.Exit != nil {
					t.Fatalf("named terminal inferred a process exit: %#v", row)
				}
				if row.ID == goFixtureCase {
					name := "shadow-capture/canonical-go-terminals/" +
						ownerCaptureSHA([]byte(testallplan.GoRosterFamily+"\x00"+row.ID)) + ".jsonl"
					checkOriginal(row.Terminal, name, []byte(terminal))
					if row.Action != tc.action {
						t.Fatalf("wrong observed action: %#v", row)
					}
					continue
				}
				if row.Action != "" || row.Terminal.StoredAs != "" || row.Terminal.Missing == "" {
					t.Fatalf("a missing case or unsupported package got inferred evidence: %#v", row)
				}
			}
		})
	}
}

func TestOwnerCanonicalGoMissingStreamAndV1Default(t *testing.T) {
	stream := goFixtureEvent("start", goFixturePkg, "") + goFixtureEvent("run", goFixturePkg,
		"TestExact") +
		goFixtureEvent("pass", goFixturePkg, "TestExact") + goFixtureEvent("pass", goFixturePkg, "")
	for _, tc := range []struct {
		name                 string
		retain, mismatch, v2 bool
	}{
		{name: "v1-off"},
		{name: "v2-original-not-retained", v2: true},
		{name: "v2-original-digest-mismatch", retain: true, mismatch: true, v2: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ownerCanonicalGoFixture(t, stream, "0", tc.retain)
			source := filepath.Join(f.report, testallcapture.CanonicalGoStreamName)
			if !tc.retain {
				if _, err := os.Stat(source); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("producer changed when original retention is off: %v", err)
				}
			}
			if tc.mismatch {
				f.write(t, testallcapture.CanonicalGoStreamName, []byte(stream+goFixtureEvent("start",
					"unused/package", "")))
			}
			var diagnostic bytes.Buffer
			index, raw := sealOwnerGoFixture(t, f, tc.v2, &diagnostic)
			if !tc.v2 {
				if index.Schema != "tetra.test-all.original-index.v1" || index.CanonicalGo != nil ||
					bytes.Contains(raw, []byte(`"terminal_action"`)) || diagnostic.Len() != 0 {
					t.Fatal("the v1 default gained canonical Go fields")
				}
				return
			}
			if index.CanonicalGo == nil || index.CanonicalGo.Stream.StoredAs != "" ||
				index.CanonicalGo.Stream.Missing == "" ||
				!strings.Contains(diagnostic.String(), "canonical Go raw stream") {
				t.Fatalf("missing or changed stream was not explicit: %s", diagnostic.String())
			}
			for _, row := range index.Units {
				if row.ID == goFixtureCase && (row.Action != "" || row.Terminal.StoredAs != "" ||
					row.Terminal.Missing != "canonical-go-named-terminal-unavailable") {
					t.Fatalf("sidecar was used instead of the unavailable stream: %#v", row)
				}
			}
		})
	}
}
