package command

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	versionPolicySchema           = "tetra.release.version-policy.v1"
	actorRuntimeProfileSchema     = "tetra.actor.runtime-profile.v1"
	actorCapabilityManifestSchema = "tetra.actor.capability_manifest.v1"

	versionPolicyCanonicalSHA256 = "4ff223e6bcd53893775ea661b2dfc39484ac00e9a07467ca476b2495cc486732"
	actorProfileCanonicalSHA256  = "113a220644cfd3a90b636f50cbb44fda76c8f04c363aa96c05c3843796a715b8"
	capabilityCanonicalSHA256    = "d681235dc105c263e8cccce40beda9bb4ce86dc3dfcd29f6c87963917b619855"
)

var (
	actionCommitRef = regexp.MustCompile(`^[a-z0-9_.-]+/[a-z0-9_.-]+@[0-9a-f]{40}$`)
	imageDigestRef  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	lowerSHA256     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	workflowUse     = regexp.MustCompile(`^\s*uses:\s*([^\s#]+)`)
)

type authorityRef struct {
	DecisionID string `json:"decision_id"`
	Path       string `json:"path"`
	SHA256     string `json:"sha256"`
}

type versionPolicyProjection struct {
	Schema        string         `json:"schema"`
	AuthorityRefs []authorityRef `json:"authority_refs"`
	Candidate     struct {
		Format  string `json:"format"`
		Counter struct {
			Minimum       int  `json:"minimum"`
			Maximum       int  `json:"maximum"`
			Initial       int  `json:"initial"`
			Step          int  `json:"step"`
			LeadingZeroes bool `json:"leading_zeroes"`
			Reuse         bool `json:"reuse"`
			Skip          bool `json:"skip"`
		} `json:"counter"`
	} `json:"candidate"`
	ToolchainPinPolicy struct {
		FloatingRefAllowed bool `json:"floating_ref_allowed"`
		WorkflowActions    []struct {
			Ref string `json:"ref"`
		} `json:"workflow_actions"`
		OCIImages []struct {
			Digest string `json:"digest"`
		} `json:"oci_images"`
		CurrentWorkflowConformance struct {
			Status                       string   `json:"status"`
			ObservedNonconformingRefs    []string `json:"observed_nonconforming_refs"`
			ActivationRequiresExactMatch bool     `json:"activation_requires_exact_match"`
		} `json:"current_workflow_conformance"`
	} `json:"toolchain_pin_policy"`
}

type actorProfileProjection struct {
	Schema           string         `json:"schema"`
	ProfileID        string         `json:"profile_id"`
	ReleaseTarget    string         `json:"release_target"`
	AuthorityRefs    []authorityRef `json:"authority_refs"`
	ResourceGovernor struct {
		CommittedProcessParentBytes uint64 `json:"committed_process_parent_bytes"`
		ReservedVirtualParentBytes  uint64 `json:"reserved_virtual_parent_bytes"`
		Classes                     []struct {
			Index             int    `json:"index"`
			ID                string `json:"id"`
			CommittedCapBytes uint64 `json:"committed_cap_bytes"`
		} `json:"classes"`
	} `json:"resource_governor"`
	Delivery struct {
		AckAfterCommit       bool `json:"ack_after_receiver_allocation_and_mailbox_commit"`
		AtMostOnceAcceptance bool `json:"at_most_once_mailbox_acceptance_in_dedup_window"`
		ExactlyOnceExecution bool `json:"exactly_once_execution"`
		ExactlyOnceEffects   bool `json:"exactly_once_side_effects"`
		DeliveryDeadline     int  `json:"delivery_ttl_seconds"`
		DedupSeconds         int  `json:"dedup_seconds"`
	} `json:"delivery"`
	FailurePolicy struct {
		CompatibilityDefault bool `json:"compatibility_default"`
	} `json:"failure_policy"`
}

type capabilityProjection struct {
	Schema        string `json:"schema"`
	Profile       string `json:"profile"`
	ValidatorRefs []struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	} `json:"validator_refs"`
	Capabilities []struct {
		ID            string   `json:"id"`
		EvidenceRefs  []string `json:"evidence_refs"`
		ValidatorRefs []string `json:"validator_refs"`
	} `json:"capabilities"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-v1-profiles", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	versionPath := flags.String("version-policy", "", "version policy JSON")
	actorPath := flags.String("actor-runtime-profile", "", "Actor profile JSON")
	capabilityPath := flags.String("capability-manifest", "", "Actor capability manifest JSON")
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 ||
		*versionPath == "" || *actorPath == "" || *capabilityPath == "" {
		fmt.Fprintln(stderr, "usage: validate-v1-profiles --root DIR --version-policy FILE --actor-runtime-profile FILE --capability-manifest FILE")
		return 2
	}
	versionRaw, err := os.ReadFile(*versionPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	actorRaw, err := os.ReadFile(*actorPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	capabilityRaw, err := os.ReadFile(*capabilityPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := validateVersionPolicy(versionRaw); err != nil {
		fmt.Fprintln(stderr, "version policy:", err)
		return 1
	}
	if err := validateActorRuntimeProfile(actorRaw); err != nil {
		fmt.Fprintln(stderr, "Actor runtime profile:", err)
		return 1
	}
	if err := validateCapabilityProfileBindings(capabilityRaw); err != nil {
		fmt.Fprintln(stderr, "Actor capability manifest:", err)
		return 1
	}
	var version versionPolicyProjection
	var actor actorProfileProjection
	if err := strictjson.DecodeExtensible(versionRaw, &version, strictjson.DefaultLimits()); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := strictjson.DecodeExtensible(actorRaw, &actor, strictjson.DefaultLimits()); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, refs := range [][]authorityRef{version.AuthorityRefs, actor.AuthorityRefs} {
		if err := validateAuthorityRefs(*root, refs); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if err := validateWorkflowObservation(
		filepath.Join(*root, ".github", "workflows"),
		version.ToolchainPinPolicy.CurrentWorkflowConformance.ObservedNonconformingRefs,
	); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "V1_PROFILES_VALID")
	return 0
}

func validateVersionPolicy(raw []byte) error {
	if err := validateCanonicalContract(
		raw, versionPolicyCanonicalSHA256, "version policy",
	); err != nil {
		return err
	}
	var value versionPolicyProjection
	if err := strictjson.DecodeExtensible(raw, &value, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if value.Schema != versionPolicySchema {
		return fmt.Errorf("schema = %q", value.Schema)
	}
	if value.Candidate.Format != "v1.0.0-rc.N" ||
		value.Candidate.Counter.Minimum != 1 ||
		value.Candidate.Counter.Maximum != 2147483647 ||
		value.Candidate.Counter.Initial != 1 ||
		value.Candidate.Counter.Step != 1 ||
		value.Candidate.Counter.LeadingZeroes ||
		value.Candidate.Counter.Reuse ||
		value.Candidate.Counter.Skip {
		return errors.New("candidate counter policy conflicts with TD-011")
	}
	if value.ToolchainPinPolicy.FloatingRefAllowed {
		return errors.New("floating workflow references are forbidden")
	}
	for _, row := range value.ToolchainPinPolicy.WorkflowActions {
		if !actionCommitRef.MatchString(row.Ref) {
			return fmt.Errorf("workflow Action is not commit-pinned: %s", row.Ref)
		}
	}
	for _, row := range value.ToolchainPinPolicy.OCIImages {
		if !imageDigestRef.MatchString(row.Digest) {
			return fmt.Errorf("OCI image is not digest-pinned: %s", row.Digest)
		}
	}
	current := value.ToolchainPinPolicy.CurrentWorkflowConformance
	if current.Status != "BLOCKED_PENDING_V1_000_TOOLCHAIN_LOCK_EVIDENCE" ||
		!current.ActivationRequiresExactMatch {
		return errors.New("current workflow pin activation is not fail-closed")
	}
	return nil
}

func validateActorRuntimeProfile(raw []byte) error {
	if err := validateCanonicalContract(
		raw, actorProfileCanonicalSHA256, "Actor runtime profile",
	); err != nil {
		return err
	}
	var value actorProfileProjection
	if err := strictjson.DecodeExtensible(raw, &value, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if value.Schema != actorRuntimeProfileSchema ||
		value.ProfileID != "actor-runtime-v1" ||
		value.ReleaseTarget != "linux-x64" {
		return errors.New("Actor profile identity mismatch")
	}
	wantClasses := []struct {
		id  string
		cap uint64
	}{
		{"STACK", 536870912},
		{"STATE_TASK_REGION", 536870912},
		{"USER_MAILBOX", 268435456},
		{"NETWORK_BROKER", 268435456},
		{"DEDUP", 67108864},
		{"SYSTEM_LANE", 16777216},
		{"BLOCKING_IO", 268435456},
		{"REACTOR_PAYLOAD", 67108864},
	}
	if value.ResourceGovernor.CommittedProcessParentBytes != 1073741824 ||
		value.ResourceGovernor.ReservedVirtualParentBytes != 2147483648 ||
		len(value.ResourceGovernor.Classes) != len(wantClasses) {
		return errors.New("Actor resource parent or class count mismatch")
	}
	for index, want := range wantClasses {
		got := value.ResourceGovernor.Classes[index]
		if got.Index != index || got.ID != want.id || got.CommittedCapBytes != want.cap {
			return fmt.Errorf("Actor resource class %d mismatch", index)
		}
	}
	if !value.Delivery.AckAfterCommit ||
		!value.Delivery.AtMostOnceAcceptance ||
		value.Delivery.ExactlyOnceExecution ||
		value.Delivery.ExactlyOnceEffects ||
		value.Delivery.DeliveryDeadline != 30 ||
		value.Delivery.DedupSeconds != 120 {
		return errors.New("Actor delivery contract conflicts with TD-005")
	}
	if value.FailurePolicy.CompatibilityDefault {
		return errors.New("Actor compatibility default is forbidden")
	}
	return nil
}

func validateCapabilityProfileBindings(raw []byte) error {
	if err := validateCanonicalContract(
		raw, capabilityCanonicalSHA256, "Actor capability manifest",
	); err != nil {
		return err
	}
	var value capabilityProjection
	if err := strictjson.DecodeExtensible(raw, &value, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if value.Schema != actorCapabilityManifestSchema ||
		value.Profile != "actor-runtime-v1" {
		return errors.New("Actor capability profile identity mismatch")
	}
	validatorFound := false
	for _, row := range value.ValidatorRefs {
		if row.ID == "validate-v1-profiles" &&
			row.Path == "tools/internal/repocmd/validate-v1-profiles" {
			validatorFound = true
		}
	}
	if !validatorFound {
		return errors.New("validate-v1-profiles binding is absent")
	}
	required := map[string]struct {
		evidence  string
		validator string
	}{
		"local_actor_runtime": {
			"docs/contracts/actors/actor-runtime-profile.v1.json",
			"validate-v1-profiles",
		},
		"strict_aggregate_release_gate": {
			"docs/release/v1_0/version_policy_v1.json",
			"validate-v1-profiles",
		},
	}
	for id, want := range required {
		found := false
		for _, capability := range value.Capabilities {
			if capability.ID != id {
				continue
			}
			found = stringSetContains(capability.EvidenceRefs, want.evidence) &&
				stringSetContains(capability.ValidatorRefs, want.validator)
		}
		if !found {
			return fmt.Errorf("capability %s profile binding is absent", id)
		}
	}
	return nil
}

func validateCanonicalContract(raw []byte, expected, label string) error {
	if err := strictjson.Validate(raw, strictjson.DefaultLimits()); err != nil {
		return err
	}
	encoded, err := canonical.Canonicalize(raw)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(encoded)
	if hex.EncodeToString(digest[:]) != expected {
		return fmt.Errorf("%s differs from its frozen contract", label)
	}
	return nil
}

func validateAuthorityRefs(root string, refs []authorityRef) error {
	if len(refs) == 0 {
		return errors.New("authority_refs is empty")
	}
	for _, ref := range refs {
		if ref.DecisionID == "" || filepath.IsAbs(ref.Path) ||
			strings.Contains(ref.Path, `\`) || strings.Contains(ref.Path, "..") ||
			!lowerSHA256.MatchString(ref.SHA256) {
			return fmt.Errorf("invalid authority reference for %s", ref.DecisionID)
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref.Path)))
		if err != nil {
			return err
		}
		digest := sha256.Sum256(raw)
		if hex.EncodeToString(digest[:]) != ref.SHA256 {
			return fmt.Errorf("authority digest mismatch: %s", ref.Path)
		}
	}
	return nil
}

func validateWorkflowObservation(directory string, expected []string) error {
	var observed []string
	err := filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || (filepath.Ext(path) != ".yml" && filepath.Ext(path) != ".yaml") {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			match := workflowUse.FindStringSubmatch(scanner.Text())
			if len(match) == 2 && !actionCommitRef.MatchString(match[1]) {
				observed = append(observed, match[1])
			}
		}
		return scanner.Err()
	})
	if err != nil {
		return err
	}
	observed = uniqueSorted(observed)
	expected = uniqueSorted(append([]string(nil), expected...))
	if strings.Join(observed, "\n") != strings.Join(expected, "\n") {
		return fmt.Errorf(
			"workflow nonconforming refs = %v, policy records %v",
			observed,
			expected,
		)
	}
	return nil
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	var result []string
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func stringSetContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
