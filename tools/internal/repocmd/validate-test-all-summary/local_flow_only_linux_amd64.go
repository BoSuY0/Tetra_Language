package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"golang.org/x/sys/unix"
	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/flowresult"
)

type localFlowWait struct {
	ExitCode       int  `json:"exit_code"`
	NormalExit     bool `json:"normal_exit"`
	Started        bool `json:"started"`
	StderrComplete bool `json:"stderr_complete"`
	StdoutComplete bool `json:"stdout_complete"`
}

func runLocalFlowOnly(args []string, out, diagnostic io.Writer) int {
	const usage = "usage: validate-test-all-summary read-local-flow-only --owner-root ABS_DIR " +
		"--candidate GIT_OID --tree GIT_OID --files N --projected-bytes N " +
		"--manifest-bytes N --manifest-sha256 SHA256 --wait-bytes N --wait-sha256 SHA256 " +
		"--stdout-bytes N --stdout-sha256 SHA256 --stderr-sha256 SHA256"
	opts := map[string]string{
		"--owner-root": "", "--candidate": "", "--tree": "", "--files": "", "--projected-bytes": "",
		"--manifest-bytes": "", "--manifest-sha256": "", "--wait-bytes": "", "--wait-sha256": "",
		"--stdout-bytes": "", "--stdout-sha256": "", "--stderr-sha256": "",
	}
	if len(args) != 2*len(opts) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	for i := 0; i < len(args); i += 2 {
		previous, known := opts[args[i]]
		if !known || previous != "" || args[i+1] == "" || len(args[i+1]) > 4096 {
			fmt.Fprintln(diagnostic, usage)
			return 2
		}
		opts[args[i]] = args[i+1]
	}
	length := func(flag string) int64 {
		n, err := strconv.ParseInt(opts[flag], 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != opts[flag] {
			return -1
		}
		return n
	}
	manifestPin := directNamedGoPin{SHA256: opts["--manifest-sha256"], Bytes: length(
		"--manifest-bytes")}
	waitPin := directNamedGoPin{SHA256: opts["--wait-sha256"], Bytes: length("--wait-bytes")}
	stdoutPin := directNamedGoPin{SHA256: opts["--stdout-sha256"], Bytes: length("--stdout-bytes")}
	stderrPin := directNamedGoPin{SHA256: opts["--stderr-sha256"], Bytes: 0}
	const waitLimit = 1024
	ownerPath, candidate, tree := opts["--owner-root"], opts["--candidate"], opts["--tree"]
	files, dataBytes := length("--files"), length("--projected-bytes")
	if !validProtectedOwnerPath(ownerPath) || !gitObjectID.MatchString(candidate) ||
		!gitObjectID.MatchString(tree) || len(candidate) != len(tree) ||
		files < 0 || files > manifestPin.Bytes || dataBytes < 0 || dataBytes > flowresult.MaxDataBytes ||
		manifestPin.Bytes <= 0 || !manifestPin.valid(1<<20) || waitPin.Bytes <= 0 || !waitPin.valid(
		waitLimit) ||
		stdoutPin.Bytes <= 0 || !stdoutPin.valid(flowresult.MaxFrame) || stderrPin !=
		directNamedGoBytes(nil) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	scope := flowresult.Projection{
		Candidate: candidate, Tree: tree, ManifestSHA256: manifestPin.SHA256, Files: int(files),
		Bytes: dataBytes,
	}
	owner, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, ownerPath, true)
	if err != nil {
		fmt.Fprintln(diagnostic, "Flow readback unavailable: private owner root is invalid")
		return 2
	}
	defer unix.Close(owner)
	read := func(dir int, name string, pin directNamedGoPin) ([]byte, bool) {
		raw, err := readLocalDirectNamedGoLeaf(dir, name, pin.Bytes)
		return raw, err == nil && directNamedGoBytes(raw) == pin
	}
	manifest, ok := read(owner, "manifest.json", manifestPin)
	if !ok {
		fmt.Fprintln(diagnostic,
			"Flow readback unavailable: retained manifest does not match its independent pin")
		return 2
	}
	decoded, err := flowresult.DecodeManifest(scope.Candidate, scope.Tree, scope.ManifestSHA256,
		manifest)
	if err != nil || (len(decoded.Entries) == 0 && scope.Bytes != 0) {
		fmt.Fprintln(diagnostic,
			"Flow readback unavailable: retained manifest contradicts the expected scope")
		return 2
	}
	for i := 1; i < len(decoded.Entries); i++ {
		if bytes.Compare(decoded.Entries[i-1].Path, decoded.Entries[i].Path) >= 0 {
			fmt.Fprintln(diagnostic,
				"Flow readback unavailable: retained manifest paths are not strictly byte-sorted")
			return 2
		}
	}
	retained, err := openLocalDirectNamedGoDir(owner, "retained", true)
	if err != nil {
		fmt.Fprintln(diagnostic, "Flow readback unavailable: fixed retained directory is invalid")
		return 2
	}
	defer unix.Close(retained)
	rawWait, ok := read(retained, "flow.wait.json", waitPin)
	var wait localFlowWait
	limits := strictjson.Limits{MaxInputBytes: waitLimit, MaxDepth: 1, MaxObjectKeys: 5, MaxValues: 6}
	if !ok || strictjson.Decode(rawWait, &wait, limits) != nil || !wait.NormalExit ||
		!wait.Started || !wait.StdoutComplete || !wait.StderrComplete || wait.ExitCode < 0 ||
		wait.ExitCode > 255 {
		fmt.Fprintln(diagnostic,
			"Flow readback unavailable: complete recorded normal wait does not match its pin")
		return 2
	}
	canonical, err := json.Marshal(wait)
	if err != nil || !bytes.Equal(rawWait, append(canonical, '\n')) {
		fmt.Fprintln(diagnostic, "Flow readback unavailable: recorded wait is not canonical")
		return 2
	}
	if _, ok := read(retained, "flow.stderr", stderrPin); !ok {
		fmt.Fprintln(diagnostic, "Flow readback unavailable: pinned empty stderr is absent")
		return 2
	}
	stdout, ok := read(retained, "flow.stdout", stdoutPin)
	if !ok {
		fmt.Fprintln(diagnostic, "Flow readback unavailable: retained frame does not match its pin")
		return 2
	}
	checked, err := flowresult.Check(scope, manifest, flowresult.Observation{
		Stdout: stdout, StdoutComplete: wait.StdoutComplete, Exited: wait.NormalExit,
		ExitCode: wait.ExitCode,
	})
	if err != nil {
		fmt.Fprintln(diagnostic,
			"Flow readback unavailable: pinned scope, frame and recorded wait do not agree")
		return 2
	}
	report := struct {
		Schema         string            `json:"schema"`
		Scope          string            `json:"scope"`
		Status         flowresult.Status `json:"recorded_flow_status"`
		Candidate      string            `json:"candidate"`
		Tree           string            `json:"tree"`
		Files          int               `json:"manifest_files"`
		ExpectedBytes  int64             `json:"expected_projected_bytes"`
		Manifest       directNamedGoPin  `json:"manifest"`
		Wait           directNamedGoPin  `json:"wait_pin"`
		Stdout         directNamedGoPin  `json:"stdout"`
		Stderr         directNamedGoPin  `json:"stderr"`
		RecordedWait   localFlowWait     `json:"recorded_scanner_wait"`
		FindingCount   int               `json:"finding_count"`
		SamplesChecked int               `json:"samples_checked"`
	}{
		Schema: "tetra.verify.local-flow-only-readback.v1", Scope: "previously-recorded-local-only",
		Status: checked.Status, Candidate: scope.Candidate, Tree: scope.Tree, Files: scope.Files,
		ExpectedBytes: scope.Bytes,
		Manifest:      manifestPin, Wait: waitPin, Stdout: stdoutPin, Stderr: stderrPin,
		RecordedWait: wait,
		FindingCount: checked.FindingCount, SamplesChecked: len(checked.Locations),
	}
	if json.NewEncoder(out).Encode(report) != nil {
		fmt.Fprintln(diagnostic, "Flow readback result could not be written")
		return 2
	}
	return 0
}
