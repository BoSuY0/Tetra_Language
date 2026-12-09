//go:build linux && amd64

package command

import (
	"encoding/json"
	"errors"
	"os"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

func retainOwnerNativeValidation(report *os.Root, plan testallplan.NestedPlan, pin string,
	sink *testallcapture.Sink) error {
	state := captureState{Plan: plan.Plan, PlanSHA: pin, Nested: &plan.NestedInventory}
	family := nestedFamily(state, nestedNativeFamily)
	limits := strictjson.DefaultLimits()
	if !supportedCaptureFamily(family) || !slices.Equal(family.Pending, nativeValidatorPending) {
		return errors.New("planned native validation group is unsupported")
	}
	planned := map[string]string{nativeTargetsID: nativeTargetsFile}
	children := make(map[string]testallplan.Child)
	for _, child := range family.Required {
		planned[child.ID], children[child.ID] = child.Artifact, child
	}
	bindReceipt := func(raw []byte) (int, map[string]string, error) {
		var receipt nativeValidationReceipt
		if strictjson.Decode(raw, &receipt, limits) != nil ||
			receipt.nativeValidationContext != nativeContext(state, family) ||
			receipt.ExitCode == nil || *receipt.ExitCode < 0 || *receipt.ExitCode > 255 ||
			len(receipt.Payloads) != len(planned) {
			return 0, nil, errors.New("native validation receipt outside pinned scope")
		}
		paths, hashes := make(map[string]string), make(map[string]string)
		fds := make(map[string]bool)
		var pid string
		for _, payload := range receipt.Payloads {
			owner, ok := nativeSnapshotPID(payload.SnapshotPath)
			name, known := planned[payload.ID]
			if !ok || !known || paths[payload.ID] != "" || fds[payload.SnapshotPath] ||
				(pid != "" && pid != owner) || !captureContractSHA.MatchString(payload.SHA256) ||
				payload.nestedArtifact != *nestedArtifactRef(name, payload.SHA256) {
				return 0, nil, errors.New("native validation source refs are incomplete or unbound")
			}
			pid, fds[payload.SnapshotPath] = owner, true
			paths[payload.ID], hashes[payload.ID] = payload.SnapshotPath, payload.SHA256
		}
		if !slices.Equal(receipt.Argv, nativeValidatorArgv(paths)) {
			return 0, nil, errors.New("native validation argv differs from fixed suites-only group")
		}
		return *receipt.ExitCode, hashes, nil
	}
	bindEarly := func(id string, raw []byte, path, sha string) bool {
		want := nestedArtifact{Path: path, SHA256: sha}
		if id == nativeTargetsID {
			var metadata nativeTargetsRecord
			return strictjson.Decode(raw, &metadata, limits) == nil &&
				metadata.captureIdentity == state.identity() && metadata.Artifact == want
		}
		child, planned := children[id]
		var terminal struct {
			nestedRecord
			NativeLaunch json.RawMessage `json:"native_launch,omitempty"`
		}
		return planned && strictjson.Decode(raw, &terminal, limits) == nil &&
			(len(terminal.NativeLaunch) == 0 || id == "native/linux-x64/abi") &&
			terminal.captureIdentity == state.identity() && terminal.FamilyID == family.ID &&
			terminal.RevisionSHA256 == family.RevisionSHA256 && terminal.ID == child.ID &&
			terminal.ResultMode == child.ResultMode && terminal.Target == child.Target &&
			terminal.ExitCode != nil && *terminal.ExitCode == 0 &&
			(terminal.Status == "incomplete" || terminal.Status == "fail") &&
			terminal.Environment != nil && len(terminal.Environment) == 0 &&
			terminal.NativePayload != nil && *terminal.NativePayload == want &&
			(terminal.Artifact == nil || *terminal.Artifact == want)
	}
	return sink.RecordNativeValidationGroup(report, bindReceipt, bindEarly)
}
