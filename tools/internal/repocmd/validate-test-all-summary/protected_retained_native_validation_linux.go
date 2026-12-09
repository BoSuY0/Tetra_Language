//go:build linux

package command

import (
	"fmt"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const retainedIndexV4Schema = "tetra.test-all.original-index.v4"
const retainedNativeValidationObserved = "exact retained suites-only validator receipt and " +
	"all ten payload/early-original pairs verified without qualification"

type retainedNativeValidation struct {
	FamilyID     string                            `json:"family_id"`
	Revision     string                            `json:"family_revision_sha256"`
	Mode         string                            `json:"validator_mode"`
	Storage      string                            `json:"storage_status"`
	LauncherExit *int                              `json:"launcher_exit_code,omitempty"`
	Receipt      retainedOriginalRef               `json:"receipt"`
	Payloads     []retainedNativeValidationPayload `json:"payloads"`
	Gaps         []string                          `json:"gaps"`
}

type retainedNativeValidationPayload struct {
	ID           string              `json:"id"`
	Payload      retainedOriginalRef `json:"payload"`
	EarlyReceipt retainedOriginalRef `json:"early_receipt"`
}

type retainedNativeValidationMember struct {
	ID, Leaf, Early string
	Child           testallplan.Child
}

func (index retainedIndexV1) validOriginalSections() bool {
	if (index.Schema == retainedIndexV5Schema) != (index.CGOOriginals != nil) {
		return false
	}
	switch index.Schema {
	case retainedIndexSchema, retainedIndexV3Schema:
		return index.CanonicalGo == nil && index.NativeValidation == nil
	case retainedIndexV2Schema:
		return index.CanonicalGo != nil && index.CanonicalGo.valid() && index.NativeValidation == nil
	case retainedIndexV4Schema, retainedIndexV5Schema:
		return index.CanonicalGo != nil && index.CanonicalGo.valid() && index.NativeValidation != nil
	}
	return false
}

func retainedV4EmptyExtension(f testallplan.ChildFamily) bool {
	return shadowAttemptID.MatchString(f.ID) && f.ID != nestedNativeFamily &&
		f.ID != canonicalGoFamily && f.ID != nestedCGOFamily &&
		f.ParentStep == "" && f.Protocol == "" && f.Coverage == "" &&
		f.RevisionSHA256 == "" && f.SnapshotSHA256 == "" && len(f.Inputs) == 0 &&
		len(f.Environment) == 0 && len(f.Required) == 0 && len(f.Pending) == 0
}

func validRetainedNativeGroupRef(ref retainedOriginalRef, name string, missing ...string) bool {
	if ref.Name != name {
		return false
	}
	switch ref.Missing {
	case "", "stored-original-missing", "stored-original-unreadable", "stored-digest-mismatch":
		return ref.valid()
	case "validator-payload-unavailable":
		return slices.Contains(missing, ref.Missing) && ref.StoredAs == "" &&
			(ref.SHA256 == "" || protectedSHA256(ref.SHA256))
	case "validator-payload-digest-mismatch":
		return slices.Contains(missing, ref.Missing) && ref.StoredAs == "" && protectedSHA256(ref.SHA256)
	default:
		return slices.Contains(missing, ref.Missing) && ref.StoredAs == "" && ref.SHA256 == ""
	}
}

func joinRetainedNativeValidation(plan testallplan.NestedPlan, binding retainedIndexBinding,
	family testallplan.ChildFamily,
	expected protectedV3Expected, abi retainedIndexUnit, group retainedNativeValidation,
	read func(retainedOriginalRef) ([]byte, bool), result *protectedV3JoinedOriginals,
) {
	gap := func(reason string) {
		result.gaps = append(result.gaps, "native suites-only originals: "+reason)
	}
	if family.ID != nestedNativeFamily || !supportedCaptureFamily(family) ||
		!slices.Equal(family.Pending, nativeValidatorPending) ||
		group.FamilyID != family.ID || group.Revision != family.RevisionSHA256 || group.Mode !=
		"suites-only" ||
		!slices.Equal(group.Gaps, []string{"validator-executed-image-unavailable",
			"validator-launcher-identity-unavailable"}) ||
		len(group.Payloads) != 10 ||
		!validRetainedNativeGroupRef(group.Receipt, captureDir+"/"+nativeValidationFile,
			"validator-receipt-unavailable", "validator-receipt-unbound") ||
		(group.LauncherExit == nil) != (group.Receipt.SHA256 == "") ||
		(group.LauncherExit != nil && (*group.LauncherExit < 0 || *group.LauncherExit > 255)) {
		gap("index or planned group is unbound")
		return
	}
	result.gaps = append(result.gaps, group.Gaps...)
	members := []retainedNativeValidationMember{{ID: nativeTargetsID, Leaf: nativeTargetsFile,
		Early: nativeTargetsRecordFile}}
	for _, arch := range []string{"x86", "x64", "x32"} {
		for _, suite := range []string{"abi", "atomic-stress", "fuzz"} {
			child, ok := nativeCaptureChild(family, arch, suite)
			key := protectedV3Key{family.ID, child.ID}
			unit := expected.units[key]
			if !ok || !completeV3Unit(unit) || unit.Revision != family.RevisionSHA256 || unit.Terminal !=
				"process" ||
				unit.Mode != child.ResultMode || unit.Target != child.Target || unit.Artifact !=
				child.Artifact {
				gap("missing independent policy for a planned native suite")
				return
			}
			members = append(members, retainedNativeValidationMember{child.ID, child.Artifact,
				nestedRecordFile(child), child})
		}
	}
	indexedComplete := group.Receipt.StoredAs != ""
	for i, item := range group.Payloads {
		want := members[i]
		if item.ID != want.ID ||
			!validRetainedNativeGroupRef(item.Payload, captureDir+"/"+nestedArtifacts+"/"+want.Leaf,
				"validator-payload-unavailable", "validator-payload-digest-mismatch") ||
			!validRetainedNativeGroupRef(item.EarlyReceipt, captureDir+"/"+want.Early,
				"early-binding-unavailable", "early-binding-mismatch") ||
			(group.LauncherExit == nil && (item.Payload.SHA256 != "" || item.EarlyReceipt.SHA256 != "")) {
			gap("index has an unbound payload or early reference")
			return
		}
		indexedComplete = indexedComplete && item.Payload.StoredAs != "" &&
			item.EarlyReceipt.StoredAs != ""
	}
	if (indexedComplete && group.Storage != "retained") || (!indexedComplete && group.Storage !=
		"incomplete") {
		gap("indexed storage state does not match its references")
		return
	}
	state := captureState{Plan: plan.Plan, PlanSHA: binding.PlanSHA256, Nested: &plan.NestedInventory}
	if verifyRetainedNativeValidationStorage(state, family, abi, group, members, read, gap) {
		result.gaps = append(result.gaps, retainedNativeValidationObserved)
	}
}

func verifyRetainedNativeValidationStorage(state captureState, family testallplan.ChildFamily,
	abi retainedIndexUnit, group retainedNativeValidation, members []retainedNativeValidationMember,
	read func(retainedOriginalRef) ([]byte, bool), gap func(string),
) bool {
	raw, ok := read(group.Receipt)
	var receipt nativeValidationReceipt
	limits := strictjson.DefaultLimits()
	if !ok {
		gap("exact validator receipt unavailable (" + group.Receipt.Missing + ")")
		return false
	}
	if strictjson.Decode(raw, &receipt, limits) != nil || receipt.nativeValidationContext !=
		nativeContext(state, family) ||
		receipt.ExitCode == nil || group.LauncherExit == nil || *receipt.ExitCode !=
		*group.LauncherExit ||
		len(receipt.Payloads) != len(group.Payloads) {
		gap("original validator receipt does not match the pinned attempt and group")
		return false
	}
	payloads := make(map[string]nativeValidationPayload)
	descriptors, fdSeen := map[string]string{}, map[string]bool{}
	var owner string
	for _, payload := range receipt.Payloads {
		pid, valid := nativeSnapshotPID(payload.SnapshotPath)
		if !valid || payload.ID == "" || descriptors[payload.ID] != "" || fdSeen[payload.SnapshotPath] ||
			(owner != "" && owner != pid) || !protectedSHA256(payload.SHA256) {
			gap("original validator receipt has unbound payload descriptors")
			return false
		}
		owner, fdSeen[payload.SnapshotPath] = pid, true
		payloads[payload.ID], descriptors[payload.ID] = payload, payload.SnapshotPath
	}
	for _, item := range group.Payloads {
		if payloads[item.ID].nestedArtifact != (nestedArtifact{Path: item.Payload.Name,
			SHA256: item.Payload.SHA256}) {
			gap("original validator receipt does not match the indexed payload roster")
			return false
		}
	}
	if !slices.Equal(receipt.Argv, nativeValidatorArgv(descriptors)) {
		gap("original validator argv is not the modeled suites-only invocation")
		return false
	}

	complete := true
	for i, item := range group.Payloads {
		payload, payloadOK := read(item.Payload)
		early, earlyOK := read(item.EarlyReceipt)
		if !payloadOK || len(payload) == 0 || !earlyOK {
			if !payloadOK || len(payload) == 0 {
				gap(fmt.Sprintf("%s payload unavailable (%s)", item.ID, item.Payload.Missing))
			}
			if !earlyOK {
				gap(fmt.Sprintf("%s early original unavailable (%s)", item.ID, item.EarlyReceipt.Missing))
			}
			complete = false
			continue
		}
		ref := nestedArtifact{Path: item.Payload.Name, SHA256: item.Payload.SHA256}
		if i == 0 {
			var meta nativeTargetsRecord
			if strictjson.Decode(early, &meta, limits) == nil && meta.captureIdentity == state.identity() &&
				meta.Artifact == ref {
				continue
			}
		} else {
			child := members[i].Child
			var record retainedNativeABIRecord
			if strictjson.Decode(early, &record, limits) == nil && record.captureIdentity ==
				state.identity() &&
				record.FamilyID == family.ID && record.RevisionSHA256 == family.RevisionSHA256 &&
				record.ID == child.ID && record.Target == child.Target && record.ResultMode ==
				child.ResultMode &&
				record.ExitCode != nil && *record.ExitCode == 0 && (record.Status == "incomplete" ||
				record.Status == "fail") &&
				record.Environment != nil && len(record.Environment) == 0 && record.NativePayload != nil &&
				*record.NativePayload == ref && (record.Artifact == nil || *record.Artifact == ref) &&
				(record.Launch == nil || child.ID == retainedNativeABIKey.ID) {
				if child.ID == retainedNativeABIKey.ID &&
					(abi.Terminal.SHA256 != "" && abi.Terminal.SHA256 != item.EarlyReceipt.SHA256 ||
						abi.NativeABI.Report.SHA256 != "" && abi.NativeABI.Report.SHA256 != item.Payload.SHA256) {
					gap("x64 ABI sections do not bind the same original digests")
					complete = false
				}
				continue
			}
		}
		gap(item.ID + " early original does not bind the exact attempt and payload")
		complete = false
	}
	return complete
}
