//go:build linux

package command

import (
	"path/filepath"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const (
	retainedIndexV3Schema     = "tetra.test-all.original-index.v3"
	retainedNativeABILeaf     = "x64-abi.json"
	retainedNativeABITerminal = captureDir + "/nested-native-linux-x64-abi.json"
	retainedNativeABIReport   = captureDir + "/" + nestedArtifacts + "/" + retainedNativeABILeaf
	retainedNativeABIObserved = "exact retained native x64 ABI terminal and report verified " +
		"without suites-only validation"
)

var retainedNativeABIKey = protectedV3Key{nestedNativeFamily, "native/linux-x64/abi"}
var retainedNativeABIGaps = []string{"kernel-execution-unavailable",
	"complete-build-unavailable", "suites-only-validator-unbound"}

type retainedNativeABIRef struct {
	Revision string              `json:"family_revision_sha256"`
	Status   string              `json:"observed_status"`
	Launch   string              `json:"launch_status"`
	Report   retainedOriginalRef `json:"report"`
	Gaps     []string            `json:"gaps"`
}

type retainedNativeABIRecord struct {
	nestedRecord
	Launch *struct {
		Status     string   `json:"status"`
		Reason     string   `json:"reason,omitempty"`
		Argv       []string `json:"argv,omitempty"`
		Executable *struct {
			Path        string `json:"path"`
			Size        int64  `json:"size"`
			SHA256      string `json:"sha256"`
			Observation string `json:"observation"`
		} `json:"executable,omitempty"`
	} `json:"native_launch,omitempty"`
}

func validRetainedNativeABI(row retainedIndexUnit, unit protectedV3Unit) bool {
	abi := row.NativeABI
	if abi == nil || unit.Terminal != "process" || unit.Mode != testallplan.ChildNativeReport ||
		unit.Target != testallplan.FullPlatform || unit.Artifact != retainedNativeABILeaf ||
		abi.Revision != unit.Revision || !protectedSHA256(abi.Revision) ||
		row.Action != "" || row.Log != nil || row.Smoke != nil ||
		!slices.Equal(abi.Gaps, retainedNativeABIGaps) ||
		!validNativeABIRef(row.Terminal, retainedNativeABITerminal) ||
		!validNativeABIRef(abi.Report, retainedNativeABIReport) {
		return false
	}
	conflict := row.Terminal.Missing == "stored-digest-mismatch" ||
		abi.Report.Missing == "stored-digest-mismatch" ||
		abi.Report.Missing == "native-abi-report-digest-mismatch" ||
		abi.Report.Missing == "native-abi-report-outcome-mismatch"
	if row.Conflict != conflict ||
		(row.ExitCode != nil && (*row.ExitCode < 0 || *row.ExitCode > 255 || *row.ExitCode == 126 ||
			*row.ExitCode == 127)) {
		return false
	}
	if row.Terminal.Missing == "native-abi-terminal-unavailable" {
		return row.ExitCode == nil && abi.Status == "unavailable" && abi.Launch == "unavailable" &&
			abi.Report == (retainedOriginalRef{Name: retainedNativeABIReport,
				Missing: "native-abi-report-unavailable"})
	}
	return (abi.Status == "fail" || abi.Status == "incomplete") &&
		(abi.Launch == "unavailable" || abi.Launch == "recorded-held-file") &&
		(abi.Launch != "recorded-held-file" || abi.Report.SHA256 != "") &&
		(row.ExitCode != nil || (abi.Status == "incomplete" && abi.Launch == "unavailable" &&
			abi.Report.SHA256 == ""))
}

func validNativeABIRef(ref retainedOriginalRef, name string) bool {
	if ref.Name != name {
		return false
	}
	switch ref.Missing {
	case "", "stored-original-missing", "stored-original-unreadable", "stored-digest-mismatch":
		return ref.valid()
	case "native-abi-terminal-unavailable":
		return name == retainedNativeABITerminal && ref.StoredAs == "" && ref.SHA256 == ""
	case "native-abi-report-unavailable":
		return name == retainedNativeABIReport && ref.StoredAs == "" &&
			(ref.SHA256 == "" || protectedSHA256(ref.SHA256))
	case "native-abi-report-digest-mismatch", "native-abi-report-outcome-mismatch":
		return name == retainedNativeABIReport && ref.StoredAs == "" && protectedSHA256(ref.SHA256)
	}
	return false
}

func joinRetainedNativeABI(binding retainedIndexBinding, row retainedIndexUnit,
	witness protectedV3Witness,
	read func(retainedOriginalRef) ([]byte, bool), result *protectedV3JoinedOriginals,
) {
	abi := row.NativeABI
	result.gaps = append(result.gaps, abi.Gaps...)
	if row.Conflict || row.ExitCode == nil {
		result.gaps = append(result.gaps, "native x64 ABI terminal is unavailable or conflicting")
		return
	}
	raw, ok := read(row.Terminal)
	var record retainedNativeABIRecord
	if !ok || strictjson.Decode(raw, &record, strictjson.DefaultLimits()) != nil ||
		record.captureIdentity != (captureIdentity{Identity: binding.Identity,
			PlanSHA: binding.PlanSHA256}) ||
		record.FamilyID != row.Family || record.ID != row.ID || record.RevisionSHA256 != abi.Revision ||
		record.ResultMode != row.ResultMode || record.Target != row.Target ||
		record.Environment == nil || len(record.Environment) != 0 ||
		record.ExitCode == nil || *record.ExitCode != *row.ExitCode ||
		(record.Status != "fail" && record.Status != "incomplete") ||
		(*record.ExitCode != 0 && (record.Status != "fail" || abi.Status != "fail")) {
		result.gaps = append(result.gaps,
			"native x64 ABI terminal does not match its authenticated index and plan")
		return
	}

	launch := record.Launch
	recordedHeldFile := launch != nil && launch.Status == "observed" && launch.Reason == "" &&
		len(launch.Argv) == 6 && filepath.IsAbs(launch.Argv[0]) &&
		slices.Equal(launch.Argv[1:], []string{"test", "--target", "x64", "--abi", "--report=json"}) &&
		launch.Executable != nil && launch.Executable.Path == launch.Argv[0] &&
		launch.Executable.Size > 0 && launch.Executable.Size <= 64<<20 &&
		protectedSHA256(launch.Executable.SHA256) &&
		launch.Executable.Observation == "opened-before-launch-hashed-after-wait"
	if abi.Launch == "recorded-held-file" && !recordedHeldFile {
		result.gaps = append(result.gaps, "native x64 ABI recorded held-file fields do not match")
		return
	}

	var reportBound bool
	if abi.Report.SHA256 != "" {
		ref := nestedArtifact{Path: retainedNativeABIReport, SHA256: abi.Report.SHA256}
		if record.Artifact == nil || record.NativePayload == nil || *record.Artifact != ref ||
			*record.NativePayload != ref {
			result.gaps = append(result.gaps, "native x64 ABI terminal does not bind its exact report")
			return
		}
	}
	if abi.Report.StoredAs != "" {
		payload, ok := read(abi.Report)
		class := ""
		if ok {
			class = nativeReportOutcome(payload, row.Target)
		}
		want := "incomplete"
		if *record.ExitCode != 0 || class == "fail" {
			want = "fail"
		}
		if class == "" || record.Status != want || abi.Status != want ||
			(abi.Launch == "recorded-held-file") != recordedHeldFile {
			result.gaps = append(result.gaps,
				"native x64 ABI retained report or observed state does not match")
			return
		}
		reportBound = true
	} else {
		result.gaps = append(result.gaps, "exact retained native x64 ABI report unavailable")
	}

	outcome := "passed"
	if record.Status == "fail" {
		outcome = "failed"
	}
	match := func(f protectedV3Fact) bool {
		return f.Key == retainedNativeABIKey && f.Revision == abi.Revision &&
			f.Mode == row.ResultMode && f.Target == row.Target && f.Action == "" && f.ExceptionSHA256 ==
			"" &&
			f.Outcome == outcome && f.Exit != nil && *f.Exit == *record.ExitCode &&
			(*f.Exit != 0 && f.Artifact == "" && f.ArtifactSHA256 == "" || reportBound &&
				f.Artifact == retainedNativeABILeaf && f.ArtifactSHA256 == abi.Report.SHA256)
	}
	factMatch := false
	for _, f := range witness.Facts {
		if match(f) {
			factMatch = true
			break
		}
	}
	if !factMatch && witness.RetainedFailure != nil {
		factMatch = match(*witness.RetainedFailure)
	}
	if !factMatch {
		result.gaps = append(result.gaps,
			"native x64 ABI originals have no exact authenticated witness terminal")
		return
	}
	if reportBound {
		result.gaps = append(result.gaps, retainedNativeABIObserved)
	}
	if *record.ExitCode != 0 {
		result.terminalFailures = append(result.terminalFailures, protectedV3TerminalFailure{
			retainedNativeABIKey, *record.ExitCode})
	}
}
