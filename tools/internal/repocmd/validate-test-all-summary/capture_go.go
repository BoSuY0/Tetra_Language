//go:build linux

package command

import (
	"errors"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"tetra_language/tools/internal/verify/testallplan"
)

const canonicalGoFamily = "canonical.go"
const canonicalGoPackage = "go-test-package"
const canonicalGoObservation = "canonical-go-observation.json"
const canonicalGoOriginalStream = "canonical-go-stdout.jsonl"
const canonicalGoClaim = "canonical-go-claim"
const canonicalGoStage = "canonical-go-stage.json"
const canonicalGoDuplicate = "canonical-go-duplicate.json"

var canonicalGoArgv = []string{"go", "test", "-json", "./...", "./compiler/...",
	"./cli/...", "./tools/...", "-p=4", "-count=1", "-timeout=45m"}

var canonicalGoEnv = map[string]string{
	"GOOS": "linux", "GOARCH": "amd64", "GOTOOLCHAIN": "go1.26.5", "GOAMD64": "v1",
	"CGO_ENABLED": "0", "GOEXPERIMENT": "nodwarf5", "GOFLAGS": "", "GOENV": "off",
	"GOWORK": "auto", "TETRA_GO_SHARDS": "0", "TETRA_MEMORY_SOAK_TIER": "",
	"TETRA_SURFACE2_EXHAUSTIVE_UNICODE": "", "TETRA_BIDI_CASE_START": "", "TETRA_BIDI_CASE_END": "",
}

type canonicalGoRow struct {
	FamilyID   string `json:"family_id"`
	ID         string `json:"id"`
	ResultMode string `json:"result_mode"`
	Target     string `json:"target"`
	Package    string `json:"package"`
	Test       string `json:"test,omitempty"`
	Status     string `json:"status"`
	Action     string `json:"terminal_action,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type canonicalGoReceipt struct {
	Schema string `json:"schema"`
	captureIdentity
	FamilyRevision string            `json:"family_revision_sha256,omitempty"`
	Argv           []string          `json:"argv,omitempty"`
	Environment    map[string]string `json:"environment,omitempty"`
	Unmatched      []string          `json:"environment_mismatches,omitempty"`
	Exit           *int              `json:"exit_code,omitempty"`
	RawSHA256      string            `json:"raw_sha256,omitempty"`
	StreamComplete bool              `json:"stream_complete"`
	Reason         string            `json:"incomplete_reason,omitempty"`
	Terminals      []canonicalGoRow  `json:"terminals"`
}

func canonicalGoRoster(state captureState) (*canonicalGoReceipt, bool) {
	var family testallplan.ChildFamily
	for _, f := range state.Nested.Families {
		if f.ID == canonicalGoFamily {
			if family.ID != "" {
				return nil, true
			}
			family = f
		}
	}
	if family.ID == "" {
		return nil, false
	}
	digest, err := family.Digest()
	if family.Protocol != "go-list-and-test-binary.v1" || family.ParentStep != "repo test script" ||
		(family.Coverage != "known-subset" && family.Coverage != "active-top-level") ||
		!captureContractSHA.MatchString(family.SnapshotSHA256) ||
		err != nil || digest != family.RevisionSHA256 ||
		!maps.Equal(family.Environment, canonicalGoEnv) || len(family.Required) == 0 ||
		len(family.Required) > canonicalGoMaxIdentities {
		return nil, true
	}
	obs := canonicalGoReceipt{Schema: "tetra.test-all.canonical-go-observation.v1",
		captureIdentity: state.identity(), FamilyRevision: family.RevisionSHA256,
		Terminals: make([]canonicalGoRow, 0, len(family.Required))}
	packages := map[string]string{}
	seen := map[string]bool{}
	for _, child := range family.Required {
		if seen[child.ID] || child.Target != testallplan.FullPlatform || child.Artifact != "" {
			return nil, true
		}
		seen[child.ID] = true
		if pkg, ok := strings.CutPrefix(child.ID, "go-package/"); ok {
			path, known := canonicalGoPackageDir(pkg)
			if !known || (child.ResultMode != canonicalGoPackage &&
				child.ResultMode != testallplan.ResultBuild) {
				return nil, true
			}
			packages[path] = pkg
		}
	}
	for _, child := range family.Required {
		row := canonicalGoRow{FamilyID: family.ID, ID: child.ID, ResultMode: child.ResultMode,
			Target: child.Target, Status: "incomplete"}
		if pkg, ok := strings.CutPrefix(child.ID, "go-package/"); ok {
			row.Package = pkg
		} else {
			row.Package, row.Test = canonicalGoCase(child.ID, packages)
			if row.Package == "" || child.ResultMode != testallplan.ResultRun {
				return nil, true
			}
		}
		obs.Terminals = append(obs.Terminals, row)
	}
	return &obs, true
}

func canonicalGoPackageDir(pkg string) (string, bool) {
	if !goEventPackage(pkg) {
		return "", false
	}
	if pkg == "tetra_language" {
		return ".", true
	}
	suffix, ok := strings.CutPrefix(pkg, "tetra_language/")
	return "./" + suffix, ok
}

func canonicalGoCase(id string, packages map[string]string) (pkg, name string) {
	if !strings.HasPrefix(id, "./") || len(id) > 1024 {
		return "", ""
	}
	for cut := 1; cut < len(id); {
		slash := strings.IndexByte(id[cut:], '/')
		if slash < 0 {
			break
		}
		cut += slash
		if candidate := packages[id[:cut]]; candidate != "" && goEventTest(id[cut+1:]) {
			if pkg != "" {
				return "", ""
			}
			pkg, name = candidate, id[cut+1:]
		}
		cut++
	}
	return pkg, name
}

func goEventPackage(pkg string) bool {
	return len(pkg) <= 512 && pkg != "." && fs.ValidPath(pkg) &&
		!strings.ContainsAny(pkg, " \\:\"") &&
		!strings.ContainsFunc(pkg, func(r rune) bool { return r < 33 || r > 126 })
}

func goEventTest(name string) bool {
	base, _, _ := strings.Cut(name, "/")
	return len(name) <= 512 && token.IsIdentifier(base) &&
		(strings.HasPrefix(base, "Test") || strings.HasPrefix(base, "Fuzz") ||
			strings.HasPrefix(base, "Example")) && base != "TestMain" &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < 33 || r == 127 })
}

func captureCanonicalGo(state captureState, operation string, args []string) error {
	obs, planned := canonicalGoRoster(state)
	if !planned || obs == nil {
		return nil
	}
	scratch, err := canonicalGoScratch()
	if err != nil {
		return err
	}
	claim := filepath.Join(scratch, canonicalGoClaim)
	if err := os.Mkdir(claim, 0o700); err != nil {
		if os.IsExist(err) {
			_ = captureWrite(scratch, canonicalGoDuplicate, state.identity())
			return errors.New("canonical Go invocation already observed for this attempt")
		}
		return err
	}
	obs.Reason = "invocation-mismatch"
	if operation == "nested-go-unresolved" && len(args) == 1 &&
		(args[0] == "sharded" || args[0] == "sink-unavailable") {
		obs.Reason = args[0]
	}
	if operation == "nested-go" && len(args) != 0 && slices.Equal(args[1:], canonicalGoArgv) {
		if code, err := strconv.Atoi(args[0]); err == nil && code >= 0 && code <= 255 {
			observeCanonicalGo(scratch, obs, code, args[1:])
			if canonicalGoOriginalsEnabled(state) && captureContractSHA.MatchString(obs.RawSHA256) {
				source := filepath.Join(scratch, "canonical-go", "stdout.jsonl")
				// Raw evidence is optional. A changed or oversized stream must not replace the receipt.
				_ = writeCanonicalGoOriginal(claim, source, obs.RawSHA256)
			}
		}
	}
	return captureWrite(scratch, canonicalGoStage, obs)
}

func canonicalGoOriginalsEnabled(state captureState) bool {
	return os.Getenv("TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS") == "1" &&
		state.Plan.Schema == testallplan.SchemaV3 && state.Plan.Mode == "full" &&
		state.Plan.Profile == testallplan.FullProfile && state.Plan.Platform ==
		testallplan.FullPlatform &&
		captureContractSHA.MatchString(state.PlanSHA)
}

func writeCanonicalGoOriginal(dir, source, digest string) error {
	return captureWriteFile(dir, canonicalGoOriginalStream, func(out *os.File) error {
		sum, err := readShadowFile(source, out)
		if err != nil || sum != digest {
			return errors.New("canonical Go original stream does not match the observed digest")
		}
		return nil
	})
}

func canonicalGoScratch() (string, error) {
	path := os.Getenv("TETRA_TEST_ALL_NESTED_SCRATCH")
	if info, err := os.Lstat(path); !filepath.IsAbs(path) || err != nil || !info.IsDir() {
		return "", errors.New("canonical Go scratch directory unavailable")
	}
	return path, nil
}

func observeCanonicalGo(scratch string, obs *canonicalGoReceipt, code int, argv []string) {
	obs.Argv = argv
	if code == 126 || code == 127 {
		obs.Reason = "process-start-unconfirmed"
		return
	}
	obs.Exit = &code
	path := filepath.Join(scratch, "canonical-go")
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		obs.Reason = "sink-unavailable"
		return
	}
	obs.Environment, obs.Unmatched = observedCanonicalGoEnv(path)
	facts, digest, complete := readCanonicalGoStream(filepath.Join(path, "stdout.jsonl"))
	obs.RawSHA256, obs.StreamComplete = digest, complete
	switch {
	case len(obs.Unmatched) != 0:
		obs.Reason = "environment-mismatch"
	case !complete:
		obs.Reason = "stream-incomplete"
	case code != 0:
		obs.Reason = "invocation-failed"
	default:
		obs.Reason = ""
	}
	if len(obs.Unmatched) == 0 && digest != "" {
		applyCanonicalGoFacts(obs, facts)
	}
}

func applyCanonicalGoFacts(obs *canonicalGoReceipt, facts canonicalGoFacts) {
	for _, row := range obs.Terminals {
		if pkg := facts[row.Package]; pkg != nil && row.Test != "" &&
			!strings.Contains(row.Test, "/") {
			if fact := pkg.tests[row.Test]; fact != nil && fact.complete() && fact.action == "pass" {
				pkg.ranTest = true
			}
		}
	}
	for i := range obs.Terminals {
		facts.apply(&obs.Terminals[i], obs.Reason == "")
	}
}

func observedCanonicalGoEnv(sink string) (map[string]string, []string) {
	var effective map[string]*string
	_, err := readShadowJSON(filepath.Join(sink, "environment.json"), &effective)
	seen := map[string]string{}
	var mismatches []string
	for name, want := range canonicalGoEnv {
		match := false
		switch {
		case strings.HasPrefix(name, "TETRA_"):
			got := os.Getenv(name)
			if name == "TETRA_GO_SHARDS" && got == "" {
				got = "0"
			}
			match = got == want
		case name == "GOWORK":
			root, cwdErr := os.Getwd()
			override := os.Getenv(name)
			match = err == nil && cwdErr == nil && effective[name] != nil &&
				*effective[name] == filepath.Join(root, "go.work") &&
				(override == "" || override == "auto")
		case name == "GOENV":
			match = err == nil && os.Getenv(name) == "off" &&
				effective[name] != nil && *effective[name] == ""
		default:
			match = err == nil && effective[name] != nil && *effective[name] == want
		}
		if match {
			seen[name] = want
		} else {
			mismatches = append(mismatches, name)
		}
	}
	if err == nil && effective["GOVERSION"] != nil && *effective["GOVERSION"] == "go1.26.5" {
		seen["GOVERSION"] = *effective["GOVERSION"]
	} else {
		mismatches = append(mismatches, "GOVERSION")
	}
	slices.Sort(mismatches)
	return seen, mismatches
}

func finishCanonicalGo(dir string, state captureState) error {
	obs, planned := canonicalGoRoster(state)
	if !planned {
		return nil
	}
	if obs == nil {
		obs = &canonicalGoReceipt{Schema: "tetra.test-all.canonical-go-observation.v1",
			captureIdentity: state.identity(), Reason: "unsupported-roster", Terminals: []canonicalGoRow{}}
		return captureWrite(dir, canonicalGoObservation, obs)
	}
	obs.Reason = "not-observed"
	scratch, scratchErr := canonicalGoScratch()
	if scratchErr == nil {
		var staged canonicalGoReceipt
		if _, err := readShadowJSON(filepath.Join(scratch, canonicalGoStage), &staged); err == nil {
			if sameCanonicalGoStage(*obs, staged) {
				obs = &staged
			} else {
				obs.Reason = "stale-or-mismatched-stage"
			}
		}
		var duplicate captureIdentity
		_, err := readShadowJSON(filepath.Join(scratch, canonicalGoDuplicate), &duplicate)
		if err == nil && duplicate == state.identity() {
			obs.Reason = "duplicate-invocation"
		}
	}
	finalizeCanonicalGoRows(obs)
	if err := captureWrite(dir, canonicalGoObservation, obs); err != nil {
		return err
	}
	if !canonicalGoOriginalsEnabled(state) || scratchErr != nil || obs.Reason ==
		"duplicate-invocation" ||
		!captureContractSHA.MatchString(obs.RawSHA256) {
		return nil
	}
	source := filepath.Join(scratch, canonicalGoClaim, canonicalGoOriginalStream)
	if _, err := os.Lstat(source); errors.Is(err, os.ErrNotExist) {
		// The owner can opt in at close without passing its options to Go tests.
		if !obs.StreamComplete || len(obs.Unmatched) != 0 ||
			(obs.Reason != "" && obs.Reason != "invocation-failed") {
			return nil
		}
		source = filepath.Join(scratch, "canonical-go", "stdout.jsonl")
		if _, err := os.Lstat(source); errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	return writeCanonicalGoOriginal(dir, source, obs.RawSHA256)
}

func finalizeCanonicalGoRows(obs *canonicalGoReceipt) {
	for i := range obs.Terminals {
		row := &obs.Terminals[i]
		if obs.Reason != "" && row.Status != "fail" {
			row.Status, row.Reason = "incomplete", obs.Reason
		}
	}
}

func sameCanonicalGoStage(expect, staged canonicalGoReceipt) bool {
	if expect.Schema != staged.Schema || expect.captureIdentity != staged.captureIdentity ||
		expect.FamilyRevision != staged.FamilyRevision || len(expect.Terminals) != len(staged.Terminals) {
		return false
	}
	for i, row := range staged.Terminals {
		row.Reason, row.Action, row.Status = "", "", "incomplete"
		if row != expect.Terminals[i] {
			return false
		}
	}
	return true
}
