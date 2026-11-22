//go:build linux && amd64

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

func runLocalNativeV4(args []string, out, diagnostic io.Writer) int {
	const usage = "usage: validate-test-all-summary read-local-native-v4 --sink ABS_DIR " +
		"--attempt ID --candidate SHA --tree SHA --target linux-x64 --contract-sha256 SHA256 " +
		"--approved-commit SHA --approved-tree SHA --plan-sha256 SHA256 --index-sha256 SHA256 --receipt-sha256 SHA256"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		fmt.Fprintln(out, "Checks local stored native suites-only bytes and labels, not origin or outcomes.")
		return 0
	}
	names := []string{"sink", "attempt", "candidate", "tree", "target", "contract-sha256", "approved-commit",
		"approved-tree", "plan-sha256", "index-sha256", "receipt-sha256"}
	options := make(map[string]string, len(names))
	flags := flag.NewFlagSet("read-local-native-v4", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, name := range names {
		flags.Func(name, "", func(value string) error {
			if options[name] != "" || value == "" || len(value) > 4096 {
				return errors.New("expected one bounded option value")
			}
			options[name] = value
			return nil
		})
	}
	if flags.Parse(args) != nil || flags.NArg() != 0 || len(options) != len(names) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	binding := retainedIndexBinding{
		Identity: testallplan.Identity{CandidateSHA: options["candidate"], CandidateTree: options["tree"],
			AttemptID: options["attempt"], Profile: testallplan.FullProfile, Mode: "full"},
		PlanSHA256: options["plan-sha256"], ContractSHA256: options["contract-sha256"], Target: options["target"],
	}
	sink, indexPin, receiptPin := options["sink"], options["index-sha256"], options["receipt-sha256"]
	approvedCommit, approvedTree := options["approved-commit"], options["approved-tree"]
	valid := filepath.IsAbs(sink) && filepath.Clean(sink) == sink && shadowAttemptID.MatchString(binding.AttemptID) &&
		binding.Target == testallplan.FullPlatform && protectedSHA256(binding.PlanSHA256) &&
		protectedSHA256(binding.ContractSHA256) && protectedSHA256(indexPin) && protectedSHA256(receiptPin)
	for _, id := range []string{binding.CandidateSHA, binding.CandidateTree, approvedCommit, approvedTree} {
		valid = valid && gitObjectID.MatchString(id) && len(id) == len(binding.CandidateSHA)
	}
	report := map[string]any{
		"schema": "tetra.test-all.local-native-storage.v1", "scope": "local-bytes-only", "status": "unavailable",
		"originals_verified": 0, "payload_early_pairs_verified": 0, "shared_x64_abi_refs": "unavailable",
		"not_assessed": []string{"origin", "child_or_leaf_outcomes", "abi_outcome", "wrapper_outcome", "go_originals",
			"held_executable", "validator_identity", "timing", "admission", "protected_result"},
	}
	code := 2
	if valid {
		complete, sharedABI := readLocalNativeV4(sink, binding, approvedCommit, approvedTree, indexPin, receiptPin)
		if complete {
			report["status"] = "bytes_verified"
			report["originals_verified"], report["payload_early_pairs_verified"] = 21, 10
			if sharedABI {
				report["shared_x64_abi_refs"] = "matched_in_group"
			}
			code = 0
		}
	}
	if json.NewEncoder(out).Encode(report) != nil {
		fmt.Fprintln(diagnostic, "local native v4 storage result could not be written")
		return 2
	}
	return code
}

func readLocalNativeV4(sink string, binding retainedIndexBinding, approvedCommit, approvedTree, indexPin, receiptPin string) (bool, bool) {
	owner, err := os.OpenRoot(sink)
	if err != nil {
		return false, false
	}
	defer owner.Close()
	if !privateRetainedDirectory(owner) {
		return false, false
	}
	root, err := openNestedDir(owner, binding.AttemptID)
	if err != nil {
		return false, false
	}
	defer root.Close()
	if !privateRetainedDirectory(root) {
		return false, false
	}
	raw, err := readRetainedOriginal(root, retainedIndexName)
	var index retainedIndexV1
	if err != nil || providerWitnessDigest(raw) != indexPin || !decodeRetainedOriginal(raw, &index) ||
		index.Schema != retainedIndexV4Schema || !index.validOriginalSections() ||
		index.retainedIndexBinding != binding || index.PlanFile != "plan.json" {
		return false, false
	}
	raw, err = readRetainedOriginal(root, "plan.json")
	var plan testallplan.NestedPlan
	if err != nil || providerWitnessDigest(raw) != binding.PlanSHA256 ||
		strictjson.Decode(raw, &plan, strictjson.DefaultLimits()) != nil || plan.Schema != testallplan.SchemaV3 ||
		plan.Identity != binding.Identity || plan.ContractSHA256 != binding.ContractSHA256 ||
		plan.Platform != binding.Target || !plan.HasFullStepIDs() {
		return false, false
	}
	inv := &plan.NestedInventory
	if inv.Schema != testallplan.NestedInventorySchema || inv.Profile != plan.Profile || inv.Platform != plan.Platform ||
		inv.ApprovedCommit != approvedCommit || inv.ApprovedTree != approvedTree {
		return false, false
	}
	var family testallplan.ChildFamily
	for _, f := range inv.Families {
		if f.ID == nestedNativeFamily {
			if family.ID != "" {
				return false, false
			}
			family = f
		}
	}
	group := *index.NativeValidation
	if family.ID == "" || !validExpectedNestedFamily(family, nativeValidatorPending) ||
		group.FamilyID != family.ID || group.Revision != family.RevisionSHA256 || group.Mode != "suites-only" ||
		group.Storage != "retained" || group.LauncherExit == nil || *group.LauncherExit < 0 || *group.LauncherExit > 255 ||
		!slices.Equal(group.Gaps, []string{"validator-executed-image-unavailable", "validator-launcher-identity-unavailable"}) ||
		len(group.Payloads) != 10 || group.Receipt.SHA256 != receiptPin {
		return false, false
	}
	members := []retainedNativeValidationMember{{ID: nativeTargetsID, Leaf: nativeTargetsFile, Early: nativeTargetsRecordFile}}
	for _, arch := range []string{"x86", "x64", "x32"} {
		for _, suite := range []string{"abi", "atomic-stress", "fuzz"} {
			child, ok := nativeCaptureChild(family, arch, suite)
			if !ok {
				return false, false
			}
			members = append(members, retainedNativeValidationMember{child.ID, child.Artifact, nestedRecordFile(child), child})
		}
	}
	refs := make(map[retainedOriginalRef]bool, 21)
	digests := make(map[string]bool, 21)
	add := func(ref retainedOriginalRef, name string) bool {
		if !validRetainedNativeGroupRef(ref, name) || ref.Missing != "" || digests[ref.SHA256] {
			return false
		}
		refs[ref], digests[ref.SHA256] = true, true
		return true
	}
	if !add(group.Receipt, captureDir+"/"+nativeValidationFile) {
		return false, false
	}
	var shared retainedNativeValidationPayload
	for i, item := range group.Payloads {
		member := members[i]
		if item.ID != member.ID || !add(item.Payload, captureDir+"/"+nestedArtifacts+"/"+member.Leaf) ||
			!add(item.EarlyReceipt, captureDir+"/"+member.Early) {
			return false, false
		}
		if item.ID == retainedNativeABIKey.ID {
			shared = item
		}
	}
	var abi retainedIndexUnit
	for _, row := range index.Units {
		if row.Family == retainedNativeABIKey.FamilyID && row.ID == retainedNativeABIKey.ID {
			if abi.ID != "" {
				return false, false
			}
			abi = row
		}
	}
	if shared.ID == "" || abi.NativeABI == nil || abi.Conflict || abi.Target != binding.Target ||
		abi.ResultMode != testallplan.ChildNativeReport || abi.Disposition != testallplan.Required ||
		abi.NativeABI.Revision != family.RevisionSHA256 ||
		!validNativeABIRef(abi.Terminal, retainedNativeABITerminal) ||
		!validNativeABIRef(abi.NativeABI.Report, retainedNativeABIReport) ||
		(abi.Terminal.SHA256 != "" && abi.Terminal.SHA256 != shared.EarlyReceipt.SHA256) ||
		(abi.NativeABI.Report.SHA256 != "" && abi.NativeABI.Report.SHA256 != shared.Payload.SHA256) {
		return false, false
	}
	budget := int64(64 << 20)
	read := func(ref retainedOriginalRef) ([]byte, bool) {
		if !refs[ref] || budget <= 0 {
			return nil, false
		}
		delete(refs, ref)
		raw, err := readBoundedRetainedOriginal(root, ref.StoredAs, min(budget, retainedOriginalLimit))
		budget -= int64(len(raw))
		return raw, err == nil && providerWitnessDigest(raw) == ref.SHA256
	}
	state := captureState{Plan: plan.Plan, PlanSHA: binding.PlanSHA256, Nested: inv}
	complete := verifyRetainedNativeValidationStorage(state, family, abi, group, members, read, func(string) {}) && len(refs) == 0
	return complete, complete && abi.Terminal == shared.EarlyReceipt && abi.NativeABI.Report == shared.Payload
}
