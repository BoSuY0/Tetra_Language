//go:build linux

package command

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

var cgoTestName = regexp.MustCompile(`^Test[A-Za-z0-9_]+$`)

const cgoOriginalStream = "cgo-stdout.jsonl"
const cgoOriginalBinding = "nested-cgo-original.json"

func cgoChildName(child testallplan.Child) (string, string, bool) {
	i := strings.LastIndexByte(child.ID, '/')
	if i < 0 {
		return "", "", false
	}
	pkg, name := child.ID[:i], child.ID[i+1:]
	if (pkg != "./compiler/driver" && pkg != "./compiler/tests/memory") ||
		!cgoTestName.MatchString(name) {
		return "", "", false
	}
	return "tetra_language/" + strings.TrimPrefix(pkg, "./"), name, true
}

func cgoCaptureArgv(f testallplan.ChildFamily) []string {
	var names []string
	for _, child := range f.Required {
		_, name, _ := cgoChildName(child)
		names = append(names, name)
	}
	return []string{"go", "test", "-json", "./compiler/driver", "./compiler/tests/memory",
		"-run", "^(" + strings.Join(names, "|") + ")$", "-count=1", "-timeout=10m"}
}

type cgoCaptureInvocation struct {
	captureIdentity
	Argv        []string          `json:"argv"`
	Environment map[string]string `json:"environment"`
	Target      string            `json:"target,omitempty"`
	ExitCode    int               `json:"exit_code"`
}

type cgoOriginalReceipt struct {
	Schema string `json:"schema"`
	cgoCaptureInvocation
	FamilyID       string   `json:"family_id"`
	FamilyRevision string   `json:"family_revision_sha256"`
	CaseIDs        []string `json:"case_ids"`
	Stdout         struct {
		nestedArtifact
		Size int `json:"size"`
	} `json:"stdout"`
}

type cgoStreamEvent struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
}

type cgoTestEvents struct {
	Recorded  []cgoStreamEvent
	Runs      int
	Terminals int
	Failed    bool
	Sequence  bool
	SubGap    bool
}

func captureCGOTerminals(
	report string, state captureState, path, platform, exit string, argv []string,
) error {
	family := nestedFamily(state, nestedCGOFamily)
	code, err := strconv.Atoi(exit)
	if err != nil || code < 0 || code > 255 || !slices.Equal(argv, cgoCaptureArgv(family)) ||
		path != filepath.Join(os.Getenv("TETRA_TEST_ALL_NESTED_SCRATCH"), "cgo-results.jsonl") {
		return errors.New("cgo invocation does not match the planned command or sink")
	}
	inv := cgoCaptureInvocation{captureIdentity: state.identity(), Argv: argv,
		ExitCode: code, Environment: make(map[string]string)}
	if fields := strings.Split(platform, "\n"); len(fields) == 3 &&
		(fields[2] == "0" || fields[2] == "1") && fields[2] == os.Getenv("CGO_ENABLED") {
		actual := fields[2]
		inv.Environment["CGO_ENABLED"] = actual
	}
	if platform == "linux\namd64\n1" {
		inv.Target = testallplan.FullPlatform
	}
	dir := filepath.Join(report, captureDir)
	if err := captureWrite(dir, "nested-cgo-invocation.json", inv); err != nil {
		return err
	}
	names := make(map[string]*cgoTestEvents)
	for _, child := range family.Required {
		pkg, name, _ := cgoChildName(child)
		names[pkg+"\x00"+name] = &cgoTestEvents{}
	}
	var raw bytes.Buffer
	sum, readErr := readShadowFile(path, &raw)
	complete := readErr == nil && readCGOEvents(raw.Bytes(), names)
	for _, child := range family.Required {
		pkg, test, _ := cgoChildName(child)
		record := newNestedRecord(state, family, child)
		record.Environment = inv.Environment
		events := names[pkg+"\x00"+test]
		validMode := inv.Target == child.Target && inv.Environment["CGO_ENABLED"] == "1"
		switch {
		case !validMode:
			record.Reason = "effective Go environment does not match the approved cgo mode"
		case events.Failed:
			record.Status, record.Reason = "fail", "observed an exact named Go fail event"
		case !complete:
			record.Reason = "Go JSON result stream missing or incomplete"
		case events.Runs == 1 && events.Terminals == 1 && events.Sequence && !events.SubGap &&
			events.Recorded[len(events.Recorded)-1].Action == "pass":
			record.Status = "pass"
		default:
			record.Reason = "exact named test did not emit a complete unskipped terminal"
		}
		if validMode && len(events.Recorded) != 0 {
			if err := retainCGOEvents(dir, child, &record, events.Recorded); err != nil &&
				record.Status != "fail" {
				record.Status, record.Reason = "incomplete", "Go events could not be retained"
			}
		}
		if err := captureWrite(dir, nestedRecordFile(child), record); err != nil {
			return err
		}
	}
	if complete && os.Getenv("TETRA_TEST_ALL_CAPTURE_CGO_ORIGINALS") == "1" {
		retainCGOOriginal(dir, state, family, inv, raw.Bytes(), sum)
	}
	return nil
}

func retainCGOOriginal(dir string, state captureState, family testallplan.ChildFamily,
	inv cgoCaptureInvocation, raw []byte, sum string,
) {
	if state.Plan.Schema != testallplan.SchemaV3 || inv.Profile != testallplan.FullProfile ||
		inv.Mode != "full" || state.Plan.Platform != testallplan.FullPlatform ||
		inv.Target != testallplan.FullPlatform || inv.Environment["CGO_ENABLED"] != "1" ||
		!gitObjectID.MatchString(inv.CandidateSHA) || !gitObjectID.MatchString(inv.CandidateTree) ||
		!shadowAttemptID.MatchString(inv.AttemptID) || !captureContractSHA.MatchString(inv.PlanSHA) ||
		!supportedCaptureFamily(family) {
		return
	}
	revision, err := family.Digest()
	if err != nil || revision != family.RevisionSHA256 {
		return
	}
	receipt := cgoOriginalReceipt{
		Schema: "tetra.test-all.cgo-original.v1", cgoCaptureInvocation: inv,
		FamilyID: family.ID, FamilyRevision: revision, CaseIDs: make([]string, 0, len(family.Required)),
	}
	for _, child := range family.Required {
		receipt.CaseIDs = append(receipt.CaseIDs, child.ID)
	}
	receipt.Stdout.nestedArtifact = *nestedArtifactRef(cgoOriginalStream, sum)
	receipt.Stdout.Size = len(raw)
	if writeNestedBytes(dir, cgoOriginalStream, raw) == nil {
		_ = captureWrite(dir, cgoOriginalBinding, receipt)
	}
}

func readCGOEvents(raw []byte, names map[string]*cgoTestEvents) bool {
	if len(raw) == 0 {
		return false
	}
	complete := raw[len(raw)-1] == '\n'
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 4<<20)
	for scanner.Scan() {
		var event cgoStreamEvent
		if strictjson.DecodeExtensible(scanner.Bytes(), &event, strictjson.DefaultLimits()) != nil ||
			event.Action == "" {
			complete = false
			continue
		}
		row := names[event.Package+"\x00"+event.Test]
		if row == nil {
			if parent, _, subtest := strings.Cut(event.Test, "/"); subtest &&
				(event.Action == "skip" || event.Action == "fail") {
				if parentRow := names[event.Package+"\x00"+parent]; parentRow != nil {
					parentRow.SubGap = true
				}
			}
			continue
		}
		switch event.Action {
		case "run":
			row.Runs++
		case "pass", "fail", "skip":
			row.Terminals++
			row.Sequence = row.Runs == 1
			row.Failed = row.Failed || event.Action == "fail"
		default:
			continue
		}
		row.Recorded = append(row.Recorded, event)
	}
	return complete && scanner.Err() == nil
}

func retainCGOEvents(
	dir string, child testallplan.Child, record *nestedRecord, events []cgoStreamEvent,
) error {
	name := cgoEventFile(child)
	raw, err := json.Marshal(events)
	if err == nil {
		err = writeNestedBytes(dir, name, raw)
	}
	if err != nil {
		return err
	}
	record.Artifact = nestedArtifactRef(name, fmt.Sprintf("%x", sha256.Sum256(raw)))
	return nil
}

func cgoEventFile(child testallplan.Child) string {
	return strings.TrimSuffix(nestedRecordFile(child), ".json") + "-events.json"
}
