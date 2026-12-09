//go:build linux

package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/verify/testallplan"
)

const nestedObservationSchema = "tetra.test-all.nested-observation.v1"
const nestedNativeFamily = "merge.linux-native-reports"
const nestedCGOFamily = "merge.cgo-refusals"
const nestedArtifacts = "nested-artifacts"

type nestedArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type nestedTerminal struct {
	FamilyID       string            `json:"family_id"`
	RevisionSHA256 string            `json:"family_revision_sha256"`
	ID             string            `json:"id"`
	ResultMode     string            `json:"result_mode"`
	Target         string            `json:"target"`
	Environment    map[string]string `json:"environment"`
	Status         string            `json:"status"`
	ExitCode       *int              `json:"exit_code,omitempty"`
	Artifact       *nestedArtifact   `json:"artifact,omitempty"`
	Reason         string            `json:"reason,omitempty"`
}

type nestedRecord struct {
	captureIdentity
	nestedTerminal
	NativePayload *nestedArtifact `json:"native_payload,omitempty"`
	NativeLaunch  *nativeLaunch   `json:"native_launch,omitempty"`
}

type nestedObservation struct {
	Schema string `json:"schema"`
	captureIdentity
	Terminals []nestedTerminal `json:"terminals"`
}

func validateNestedCapturePlan(
	ctx context.Context, plan testallplan.Plan, inventory testallplan.NestedInventory,
) error {
	if inventory.Schema != testallplan.NestedInventorySchema ||
		inventory.Profile != plan.Profile || inventory.Platform != plan.Platform ||
		!gitObjectID.MatchString(inventory.ApprovedCommit) ||
		!gitObjectID.MatchString(inventory.ApprovedTree) {
		return errors.New("nested inventory does not match the approved Linux full profile")
	}
	raw, err := captureGit(ctx, "rev-parse", "--verify", inventory.ApprovedCommit+"^{tree}")
	if err != nil || strings.TrimSpace(string(raw)) != inventory.ApprovedTree {
		return errors.New("approved nested source tree is unavailable or changed")
	}
	seenFamilies := make(map[string]bool)
	for _, family := range inventory.Families {
		if family.ID == "" || seenFamilies[family.ID] {
			return errors.New("duplicate or empty planned nested family")
		}
		seenFamilies[family.ID] = true
		if family.ID != nestedNativeFamily && family.ID != nestedCGOFamily {
			continue
		}
		digest, err := family.Digest()
		if err != nil || family.RevisionSHA256 != digest || family.ParentStep != "repo test script" ||
			!supportedCaptureFamily(family) {
			return fmt.Errorf("unsupported or conflicting nested family %q", family.ID)
		}
		if err := checkNestedInputs(ctx, plan.CandidateTree, inventory.ApprovedTree, family); err != nil {
			return err
		}
	}
	if !seenFamilies[nestedNativeFamily] || !seenFamilies[nestedCGOFamily] {
		return errors.New("nested Linux full plan lacks the native or cgo family")
	}
	return nil
}

func checkNestedInputs(ctx context.Context, candidate, approved string, f testallplan.ChildFamily,
) error {
	seen := make(map[string]bool)
	for _, input := range f.Inputs {
		if !fs.ValidPath(input.Path) || input.Path == "." || seen[input.Path] ||
			!gitObjectID.MatchString(input.OID) {
			return errors.New("invalid pinned nested source input")
		}
		seen[input.Path] = true
		for _, tree := range []string{approved, candidate} {
			raw, err := captureGit(ctx, "rev-parse", "--verify", tree+":"+input.Path)
			if err != nil || strings.TrimSpace(string(raw)) != input.OID {
				return fmt.Errorf("pinned nested input %q is unavailable or changed", input.Path)
			}
		}
	}
	if !seen["scripts/ci/test.sh"] || !seen["scripts/ci/test-tiers.json"] {
		return errors.New("nested family is missing the runner or tier revision")
	}
	return nil
}

func supportedCaptureFamily(f testallplan.ChildFamily) bool {
	seen := make(map[string]bool)
	for _, child := range f.Required {
		if seen[child.ID] {
			return false
		}
		seen[child.ID] = true
	}
	switch f.ID {
	case nestedNativeFamily:
		if f.Protocol != "native-suites-only.v1" || len(f.Environment) != 0 || len(seen) != 9 {
			return false
		}
		for _, triple := range []string{"x86", "x64", "x32"} {
			for _, suite := range []string{"abi", "atomic-stress", "fuzz"} {
				child, ok := nativeCaptureChild(f, triple, suite)
				if !ok || child.Artifact != triple+"-"+strings.TrimSuffix(suite, "-stress")+".json" ||
					child.ResultMode != testallplan.ChildNativeReport || child.Target != "linux-"+triple {
					return false
				}
			}
		}
		return true
	case nestedCGOFamily:
		if f.Protocol != "cgo-prewrite-refusal.v2" || len(seen) != 4 ||
			!maps.Equal(f.Environment, map[string]string{"CGO_ENABLED": "1"}) {
			return false
		}
		for _, child := range f.Required {
			if _, _, ok := cgoChildName(child); !ok || child.ResultMode != testallplan.ChildRejection ||
				child.Target != testallplan.FullPlatform || child.Artifact != "" {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func nestedFamily(state captureState, id string) testallplan.ChildFamily {
	for _, family := range state.Nested.Families {
		if family.ID == id {
			return family
		}
	}
	return testallplan.ChildFamily{}
}

func runNestedCapture(args []string, out, diagnostic io.Writer) int {
	if len(args) < 2 {
		return 2
	}
	report := args[1]
	state, err := readCaptureState(report)
	if err != nil || state.Nested == nil {
		return 2
	}
	switch {
	case args[0] == "nested-enabled" && len(args) == 2:
		return 0
	case args[0] == "nested-native" && (len(args) == 6 ||
		(len(args) == 13 && args[2] == "x64" && args[3] == "abi")):
		err = captureNativeTerminal(report, state, args[2], args[3], args[4], args[5], args[6:])
	case args[0] == "nested-native-targets" && len(args) == 2:
		err = captureNativeTargets(report, state)
	case args[0] == "nested-native-validate" && len(args) == 2:
		code, err := runNativeValidation(report, state, out, diagnostic)
		if err != nil {
			fmt.Fprintln(diagnostic, "test-all native snapshot validation incomplete:", err)
		}
		return code
	case args[0] == "nested-cgo" && len(args) >= 6:
		err = captureCGOTerminals(report, state, args[2], args[3], args[4], args[5:])
	case args[0] == "nested-go-enabled" && len(args) == 2:
		roster, planned := canonicalGoRoster(state)
		if !planned || roster == nil {
			return 2
		}
	case args[0] == "nested-go" || args[0] == "nested-go-unresolved":
		err = captureCanonicalGo(state, args[0], args[2:])
	default:
		err = errors.New("invalid nested capture operation")
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all nested capture incomplete:", err)
		return 2
	}
	return 0
}

func newNestedRecord(
	state captureState, family testallplan.ChildFamily, child testallplan.Child,
) nestedRecord {
	return nestedRecord{captureIdentity: state.identity(), nestedTerminal: nestedTerminal{
		FamilyID: family.ID, RevisionSHA256: family.RevisionSHA256,
		ID: child.ID, ResultMode: child.ResultMode, Target: child.Target,
		Environment: make(map[string]string), Status: "incomplete",
	}}
}

func nestedRecordFile(child testallplan.Child) string {
	return "nested-" + strings.ReplaceAll(strings.TrimPrefix(child.ID, "./"), "/", "-") + ".json"
}

func readNestedRecord(
	dir string, state captureState, family testallplan.ChildFamily, child testallplan.Child,
) (nestedRecord, bool) {
	var record nestedRecord
	_, err := readShadowJSON(filepath.Join(dir, nestedRecordFile(child)), &record)
	return record, err == nil && record.captureIdentity == state.identity() &&
		record.FamilyID == family.ID && record.RevisionSHA256 == family.RevisionSHA256 &&
		record.ID == child.ID && record.ResultMode == child.ResultMode && record.Target == child.Target
}

func finishNestedCapture(dir string, state captureState) error {
	obs := nestedObservation{Schema: nestedObservationSchema, captureIdentity: state.identity(),
		Terminals: []nestedTerminal{}}
	var validation nativeValidationEvidence
	if root, err := os.OpenRoot(dir); err == nil {
		defer root.Close()
		if artifacts, err := openNestedDir(root, nestedArtifacts); err == nil {
			defer artifacts.Close()
			validation = readNativeValidation(root, artifacts, state)
		}
	}
	var nativeReports []int
	for _, family := range state.Nested.Families {
		if family.ID != nestedNativeFamily && family.ID != nestedCGOFamily {
			continue
		}
		for _, child := range family.Required {
			record, ok := readNestedRecord(dir, state, family, child)
			if !ok {
				continue
			}
			row := record.nestedTerminal
			name := child.Artifact
			if family.ID == nestedCGOFamily {
				name = cgoEventFile(child)
			}
			if row.Artifact != nil && !nestedArtifactMatches(dir, name, *row.Artifact) {
				row.Artifact = nil
			}
			if row.Status == "pass" && row.Artifact == nil {
				row.Status, row.Reason = "incomplete", "retained evidence missing or changed"
			}
			if family.ID == nestedNativeFamily && row.Status == "incomplete" && row.Artifact != nil &&
				validation.ready && validation.payloads[child.ID] == *row.Artifact &&
				row.ExitCode != nil && *row.ExitCode == 0 &&
				row.Reason == nativeAwaitingValidation {
				nativeReports = append(nativeReports, len(obs.Terminals))
			}
			obs.Terminals = append(obs.Terminals, row)
		}
	}
	if len(nativeReports) == len(nestedFamily(state, nestedNativeFamily).Required) {
		for _, i := range nativeReports {
			obs.Terminals[i].Status, obs.Terminals[i].Reason = "pass", ""
		}
	}
	return captureWrite(dir, "nested-observation.json", obs)
}

func nestedArtifactMatches(dir, expected string, ref nestedArtifact) bool {
	prefix := captureDir + "/" + nestedArtifacts + "/"
	name, ok := strings.CutPrefix(ref.Path, prefix)
	if !ok || name == "" || name != expected || filepath.Base(name) != name ||
		name == "." || name == ".." {
		return false
	}
	path := filepath.Join(dir, nestedArtifacts)
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		return false
	}
	digest, err := readShadowFile(filepath.Join(path, name), io.Discard)
	return err == nil && digest == ref.SHA256
}
