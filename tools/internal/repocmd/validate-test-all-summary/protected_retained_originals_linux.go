//go:build linux

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/testallplan"
)

const (
	retainedIndexSchema   = "tetra.test-all.original-index.v1"
	retainedIndexName     = "final-index.json"
	retainedPrimaryName   = "shadow-capture/primary-failure.json"
	retainedOriginalLimit = 8 << 20
)

var retainedWrapperName = regexp.MustCompile(
	`^shadow-capture/(?:0[1-9]|[1-9][0-9])-terminal\.json$`)

type retainedIndexBinding struct {
	testallplan.Identity
	PlanSHA256     string `json:"plan_sha256"`
	ContractSHA256 string `json:"contract_sha256"`
	Target         string `json:"target"`
}

type retainedOriginalRef struct {
	Name     string `json:"name,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	StoredAs string `json:"stored_as,omitempty"`
	Missing  string `json:"missing,omitempty"`
}

type retainedIndexUnit struct {
	Family      string                `json:"family_id,omitempty"`
	ID          string                `json:"id"`
	Target      string                `json:"target"`
	ResultMode  string                `json:"result_mode"`
	Disposition string                `json:"disposition"`
	ExitCode    *int                  `json:"exit_code,omitempty"`
	Action      string                `json:"terminal_action,omitempty"`
	Terminal    retainedOriginalRef   `json:"terminal"`
	Log         *retainedOriginalRef  `json:"log,omitempty"`
	Smoke       *retainedOriginalRef  `json:"smoke,omitempty"`
	Conflict    bool                  `json:"conflict,omitempty"`
	NativeABI   *retainedNativeABIRef `json:"native_x64_abi,omitempty"`
}

type retainedIndexV1 struct {
	Schema string `json:"schema"`
	retainedIndexBinding
	PlanFile         string                    `json:"plan_file"`
	Units            []retainedIndexUnit       `json:"units"`
	PrimaryFailure   retainedIndexUnit         `json:"primary_failure"`
	InventoryGaps    []string                  `json:"inventory_gaps,omitempty"`
	CanonicalGo      *retainedCanonicalGo      `json:"canonical_go,omitempty"`
	NativeValidation *retainedNativeValidation `json:"native_validation,omitempty"`
	CGOOriginals     *retainedCGOOriginals     `json:"cgo_originals,omitempty"`
}

type retainedOwnerShadowArm struct {
	Owner                                                 *os.Root
	Expected                                              githubShadowCustodyExpectation
	Witness, Bundle, CustodyStatement, CustodyAttestation []byte
}

func verifyOwnerRetainedGitHubShadowPair(ctx context.Context, pins protectedV3ShadowRolePins,
	current, candidate retainedOwnerShadowArm, verifier githubCLIAttestationVerifier,
	validate func(protectedV3Key, protectedV3Fact, []byte) error,
) protectedV3ShadowReport {
	return verifyOwnerRetainedPair(ctx, pins, current, candidate,
		func(left, right githubShadowCustodyArm) protectedV3ShadowReport {
			return verifyRetainedGitHubShadowPair(ctx, pins, left, right, verifier, validate)
		})
}

func verifyOwnerRetainedPair(ctx context.Context, pins protectedV3ShadowRolePins,
	current, candidate retainedOwnerShadowArm,
	compare func(githubShadowCustodyArm, githubShadowCustodyArm) protectedV3ShadowReport,
) protectedV3ShadowReport {
	left, leftRoot, leftErr := openRetainedShadowArm(ctx, current)
	if leftRoot != nil {
		defer leftRoot.Close()
	}
	right, rightRoot, rightErr := openRetainedShadowArm(ctx, candidate)
	if rightRoot != nil {
		defer rightRoot.Close()
	}
	result := compare(left, right)
	if leftErr != nil && result.Current.Status != "" && pins.Current.Identity ==
		current.Expected.Plan.Identity {
		result.Current.Gaps = append(result.Current.Gaps, leftErr.Error())
	}
	if rightErr != nil && result.Candidate.Status != "" && pins.Candidate.Identity ==
		candidate.Expected.Plan.Identity {
		result.Candidate.Gaps = append(result.Candidate.Gaps, rightErr.Error())
	}
	return result
}

func openRetainedShadowArm(ctx context.Context, source retainedOwnerShadowArm) (
	githubShadowCustodyArm, *os.Root, error) {
	return openRetainedShadowArmWithSmokeRefs(ctx, source, nil)
}

func openRetainedShadowArmWithSmokeRefs(ctx context.Context, source retainedOwnerShadowArm,
	smokeRefs *retainedHostSmokeFailureRefs,
) (githubShadowCustodyArm, *os.Root, error) {
	arm := githubShadowCustodyArm{Expected: source.Expected, Retained: githubShadowCustodyInput{
		Evidence:  protectedV3ShadowEvidence{Witness: source.Witness, Bundle: source.Bundle},
		Statement: source.CustodyStatement, Attestation: source.CustodyAttestation,
	}}
	plan := source.Expected.Plan
	if !shadowAttemptID.MatchString(plan.Identity.AttemptID) || !privateRetainedDirectory(
		source.Owner) {
		return arm, nil, fmt.Errorf(
			"independently scoped private owner root or expected attempt unavailable")
	}
	root, err := openNestedDir(source.Owner, plan.Identity.AttemptID)
	if err != nil {
		return arm, nil, fmt.Errorf("retained attempt directory unavailable")
	}
	if !privateRetainedDirectory(root) {
		root.Close()
		return arm, nil, fmt.Errorf("retained attempt directory is not private")
	}
	index, err := readRetainedOriginal(root, retainedIndexName)
	if err != nil {
		root.Close()
		return arm, nil, fmt.Errorf("retained final index unavailable: %w", err)
	}
	arm.Retained.Index = index
	arm.Retained.Evidence.joinOriginals = func(expected protectedV3Expected,
		witness protectedV3Witness) (protectedV3JoinedOriginals, error) {
		return joinRetainedOriginals(ctx, root, plan.Plan, index, expected, witness, smokeRefs)
	}
	return arm, root, nil
}

func privateRetainedDirectory(root *os.Root) bool {
	if root == nil {
		return false
	}
	info, err := root.Stat(".")
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid())
}

func readRetainedOriginal(root *os.Root, name string) ([]byte, error) {
	return readBoundedRetainedOriginal(root, name, retainedOriginalLimit)
}

func readBoundedRetainedOriginal(root *os.Root, name string, limit int64) ([]byte, error) {
	if !retainedOriginalFilename(name) {
		return nil, fmt.Errorf("invalid retained object name")
	}
	before, err := root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() > limit {
		return nil, fmt.Errorf("retained object is absent or not a bounded regular file")
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(before, opened) || opened.Size() != before.Size() {
		return nil, fmt.Errorf("retained object changed before read")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) != opened.Size() {
		return nil, fmt.Errorf("retained object changed or was unavailable during read")
	}
	return raw, nil
}

func retainedOriginalFilename(name string) bool {
	return fs.ValidPath(name) && name != "." && path.Base(name) == name && !strings.Contains(name,
		"\\")
}

func decodeRetainedOriginal(raw []byte, into any) bool {
	limits := strictjson.Limits{MaxInputBytes: retainedOriginalLimit, MaxDepth: 9,
		MaxArrayItems: 16_000,
		MaxObjectKeys: 20, MaxValues: 480_000, MaxStringBytes: 2048}
	if strictjson.Decode(raw, into, limits) != nil {
		return false
	}
	canonical, err := json.Marshal(into)
	return err == nil && bytes.Equal(append(canonical, '\n'), raw)
}

func joinRetainedOriginals(ctx context.Context, root *os.Root, planBytes, indexBytes []byte,
	expected protectedV3Expected, witness protectedV3Witness, smokeRefs *retainedHostSmokeFailureRefs,
) (protectedV3JoinedOriginals, error) {
	var index retainedIndexV1
	id := expected.gate.identity
	wantBinding := retainedIndexBinding{id.shadowIdentity, id.PlanSHA256, id.ContractSHA256, id.Target}
	if !decodeRetainedOriginal(indexBytes, &index) || !index.validOriginalSections() ||
		index.retainedIndexBinding != wantBinding || index.PlanFile != "plan.json" || len(
		index.Units) != len(expected.units) {
		return protectedV3JoinedOriginals{}, fmt.Errorf(
			"authenticated final index does not match the pinned attempt and exact coverage")
	}
	rawPlan, err := readRetainedOriginal(root, index.PlanFile)
	var plan testallplan.NestedPlan
	if err != nil || !bytes.Equal(rawPlan, planBytes) || providerWitnessDigest(rawPlan) !=
		id.PlanSHA256 ||
		strictjson.Decode(rawPlan, &plan, strictjson.DefaultLimits()) != nil {
		return protectedV3JoinedOriginals{}, fmt.Errorf(
			"retained original plan does not match the independent pin")
	}
	gaps := slices.Clone(plan.NestedInventory.Unresolved)
	v5 := index.Schema == retainedIndexV5Schema
	v4 := index.Schema == retainedIndexV4Schema || v5
	nativeIndex := v4 || index.Schema == retainedIndexV3Schema
	nativeVersion := "v3"
	var extensions []string
	if v4 {
		nativeVersion = "v4"
		if v5 {
			nativeVersion = "v5"
		}
		for _, family := range plan.NestedInventory.Families {
			if retainedV4EmptyExtension(family) {
				extensions = append(extensions, "unsupported empty family "+family.ID)
			}
		}
		gaps = append(gaps, extensions...)
	}
	var nativeFamily testallplan.ChildFamily
	for _, family := range plan.NestedInventory.Families {
		if len(family.Pending) != 0 {
			gaps = append(gaps, "pending coverage in "+family.ID)
		}
		if nativeIndex && family.ID == nestedNativeFamily &&
			family.ParentStep == "repo test script" && family.Protocol == "native-suites-only.v1" &&
			len(family.Environment) == 0 && id.Target == testallplan.FullPlatform {
			nativeFamily = family
		}
	}
	if !slices.Equal(index.InventoryGaps, gaps) {
		return protectedV3JoinedOriginals{}, fmt.Errorf(
			"authenticated final index has a different coverage declaration")
	}

	wrapper := make(map[string]testallplan.Obligation)
	for _, obligation := range testallplan.FullObligations() {
		wrapper[obligation.ID] = obligation
	}
	rows := make(map[protectedV3Key]retainedIndexUnit, len(index.Units))
	seenNames := make(map[string]bool)
	result := protectedV3JoinedOriginals{facts: make([]bool, len(witness.Facts)), artifacts: make(
		map[string][]byte),
		gaps: extensions}
	hasNested := false
	for _, row := range index.Units {
		key := protectedV3Key{row.Family, row.ID}
		unit, known := expected.units[key]
		disposition := testallplan.Required
		if row.Family == "" {
			disposition = wrapper[row.ID].Disposition
		}
		if _, duplicate := rows[key]; !known || duplicate || row.Target != unit.Target ||
			row.ResultMode != unit.Mode || row.Disposition != disposition {
			return protectedV3JoinedOriginals{}, fmt.Errorf(
				"authenticated index has a duplicate or unapproved unit")
		}
		rows[key] = row
		if nativeIndex && key == retainedNativeABIKey {
			if nativeFamily.ID == "" || !validRetainedNativeABI(row, unit) {
				return protectedV3JoinedOriginals{}, fmt.Errorf(
					"invalid %s native x64 ABI original references or unit", nativeVersion)
			}
			continue
		}
		if row.NativeABI != nil {
			return protectedV3JoinedOriginals{}, fmt.Errorf(
				"native x64 ABI originals are outside their v3 index row")
		}
		if index.CanonicalGo != nil && row.Family == canonicalGoFamily && row.ResultMode ==
			testallplan.ResultRun {
			if !validRetainedNamedGo(row) {
				return protectedV3JoinedOriginals{}, fmt.Errorf("invalid v2 named Go original reference")
			}
			if row.Terminal.Missing != "" || row.Conflict {
				result.gaps = append(result.gaps, fmt.Sprintf(
					"named Go original %q is unavailable or conflicting", row.ID))
			}
			continue
		}
		if row.Action != "" {
			return protectedV3JoinedOriginals{}, fmt.Errorf(
				"terminal action is outside the supported v2 named Go rows")
		}
		if row.Family != "" {
			hasNested = true
			if row.Terminal != (retainedOriginalRef{Missing: "nested-original-not-supported"}) ||
				row.ExitCode != nil || row.Log != nil || row.Smoke != nil || row.Conflict {
				return protectedV3JoinedOriginals{}, fmt.Errorf(
					"v1 nested index rows must declare unsupported originals")
			}
			continue
		}
		o := wrapper[row.ID]
		if !validIndexedWrapper(row, o) {
			return protectedV3JoinedOriginals{}, fmt.Errorf("invalid retained references for wrapper %q",
				row.ID)
		}
		for _, ref := range []*retainedOriginalRef{&row.Terminal, row.Log, row.Smoke} {
			if ref != nil && ref.Name != "" {
				if seenNames[ref.Name] {
					return protectedV3JoinedOriginals{}, fmt.Errorf(
						"original name is shared by multiple indexed references")
				}
				seenNames[ref.Name] = true
			}
		}
		if row.Conflict || row.Terminal.Missing != "" || row.Log != nil && row.Log.Missing != "" ||
			row.Smoke != nil && row.Smoke.Missing != "" {
			result.gaps = append(result.gaps, fmt.Sprintf(
				"wrapper %q has missing or conflicting originals", row.ID))
		}
	}
	if nativeIndex && rows[retainedNativeABIKey].NativeABI == nil {
		return protectedV3JoinedOriginals{}, fmt.Errorf(
			"authenticated %s index lacks its required native x64 ABI row", nativeVersion)
	}
	if hasNested {
		if v4 {
			result.gaps = append(result.gaps, nativeVersion+" index does not retain other nested terminals")
		} else if nativeIndex {
			result.gaps = append(result.gaps, "v3 index does not retain other nested originals")
		} else if index.CanonicalGo == nil {
			result.gaps = append(result.gaps, "v1 index does not retain nested originals")
		} else {
			result.gaps = append(result.gaps, "v2 index does not retain other nested originals")
		}
	}
	primary := index.PrimaryFailure
	if primary.NativeABI != nil {
		return protectedV3JoinedOriginals{}, fmt.Errorf(
			"native x64 ABI originals are outside their v3 index row")
	}
	if primary.ID == "" {
		if primary != (retainedIndexUnit{Terminal: retainedOriginalRef{Name: retainedPrimaryName,
			Missing: "primary-failure-not-delivered"}}) {
			return protectedV3JoinedOriginals{}, fmt.Errorf("invalid absent primary failure reference")
		}
	} else {
		row, known := rows[protectedV3Key{ID: primary.ID}]
		if !known || primary.Family != "" || primary.Target != row.Target || primary.ResultMode !=
			row.ResultMode ||
			primary.Disposition != testallplan.Required || row.Disposition != primary.Disposition ||
			primary.ExitCode == nil || *primary.ExitCode < 1 || *primary.ExitCode > 255 ||
			primary.Action != "" || primary.Log != nil || primary.Smoke != nil || primary.Terminal.Name !=
			retainedPrimaryName ||
			!primary.Terminal.valid() || row.ExitCode != nil && *row.ExitCode != *primary.ExitCode &&
			!primary.Conflict {
			return protectedV3JoinedOriginals{}, fmt.Errorf(
				"primary failure reference does not match the approved wrapper")
		}
		if primary.Conflict || primary.Terminal.Missing != "" {
			result.gaps = append(result.gaps, "primary failure original missing or conflicting")
		}
	}

	if smokeRefs != nil {
		row := rows[protectedV3Key{ID: protectedHostSmokeStep}]
		smokeRefs.logIndexed = row.Log != nil && row.Log.Name != "" && row.Log.SHA256 != ""
		smokeRefs.reportIndexed = row.Smoke != nil && row.Smoke.Name != "" && row.Smoke.SHA256 != ""
	}
	budget := 64 << 20
	readLimited := func(ref retainedOriginalRef, limit int64) ([]byte, bool) {
		if ref.StoredAs == "" || ctx.Err() != nil || budget <= 0 {
			return nil, false
		}
		raw, err := readBoundedRetainedOriginal(root, ref.StoredAs, limit)
		budget -= len(raw)
		return raw, err == nil && budget >= 0 && providerWitnessDigest(raw) == ref.SHA256
	}
	read := func(ref retainedOriginalRef) ([]byte, bool) {
		return readLimited(ref, retainedOriginalLimit)
	}
	if index.CanonicalGo != nil {
		joinRetainedGo(ctx, root, plan, id.PlanSHA256, *index.CanonicalGo, rows, witness, read, &result)
	}
	if nativeIndex {
		joinRetainedNativeABI(wantBinding, rows[retainedNativeABIKey], witness, read, &result)
	}
	for i, fact := range witness.Facts {
		if fact.Key.FamilyID != "" {
			continue
		}
		row := rows[fact.Key]
		o := wrapper[row.ID]
		if row.Conflict || fact.Exit == nil || row.ExitCode == nil || *fact.Exit != *row.ExitCode {
			result.gaps = append(result.gaps, fmt.Sprintf("wrapper %q has no exact retained terminal",
				fact.Key.ID))
			continue
		}
		raw, ok := read(row.Terminal)
		var record captureStep
		if !ok || !decodeRetainedOriginal(raw, &record) ||
			!retainedWrapperMatches(record, wantBinding, row, o) {
			result.gaps = append(result.gaps, fmt.Sprintf("wrapper %q has no exact retained terminal",
				fact.Key.ID))
			continue
		}
		smokeFailure := smokeRefs != nil && fact.Key.ID == protectedHostSmokeStep &&
			fact.Outcome == "failed" && *fact.Exit != 0
		if smokeFailure {
			smokeRefs.NumberedTerminal = &retainedHostSmokeTerminalRef{
				retainedHostSmokeObjectRef{row.Terminal.SHA256, len(raw)}, *fact.Exit,
			}
		}
		ref := row.Log
		if o.Artifact != "" {
			ref = row.Smoke
		}
		boundArtifact := ref != nil && fact.Artifact == ref.Name && fact.ArtifactSHA256 == ref.SHA256
		if boundArtifact && fact.Artifact != "" {
			log, logOK := read(*row.Log)
			artifact, artifactOK := log, logOK
			if o.Artifact != "" {
				artifact, artifactOK = read(*ref)
				artifactOK = artifactOK && diagnosticSmokeMatches(artifact,
					smokeEvidence{target: o.Target, file: o.Artifact, runtime: o.ResultMode ==
						testallplan.ResultRun})
			}
			if smokeFailure {
				if logOK {
					smokeRefs.Log = &retainedHostSmokeObjectRef{row.Log.SHA256, len(log)}
				}
				if artifactOK {
					smokeRefs.Report = &retainedHostSmokeObjectRef{ref.SHA256, len(artifact)}
				}
			}
			if logOK && artifactOK {
				result.artifacts[fact.Artifact] = artifact
				result.facts[i] = true
				continue
			}
		}
		if fact.Outcome == "failed" && *fact.Exit != 0 {
			if fact.Artifact == "" {
				result.facts[i] = true
				continue
			}
			result.terminalFailures = append(result.terminalFailures, protectedV3TerminalFailure{fact.Key,
				*fact.Exit})
		}
		result.gaps = append(result.gaps, fmt.Sprintf(
			"wrapper %q has no exact indexed witness artifact", fact.Key.ID))
	}
	if f := witness.RetainedFailure; f != nil && f.Key.FamilyID == "" {
		var record captureFailure
		if primary.ID == f.Key.ID && !primary.Conflict && f.Exit != nil && primary.ExitCode != nil &&
			*f.Exit == *primary.ExitCode && *f.Exit != 0 {
			raw, ok := read(primary.Terminal)
			result.retainedFailure = ok && decodeRetainedOriginal(raw, &record) &&
				record.captureIdentity == (captureIdentity{Identity: wantBinding.Identity,
					PlanSHA: wantBinding.PlanSHA256}) &&
				record.Step == primary.ID && record.ExitCode == *f.Exit
			if result.retainedFailure && smokeRefs != nil && f.Key.ID == protectedHostSmokeStep {
				smokeRefs.PrimaryFailure = &retainedHostSmokeTerminalRef{
					retainedHostSmokeObjectRef{primary.Terminal.SHA256, len(raw)}, *f.Exit,
				}
			}
		}
		if !result.retainedFailure {
			result.gaps = append(result.gaps,
				"authenticated retained failure has no exact indexed primary original")
		}
	}
	if v4 {
		joinRetainedNativeValidation(plan, wantBinding, nativeFamily, expected,
			rows[retainedNativeABIKey],
			*index.NativeValidation, read, &result)
	}
	if v5 {
		joinRetainedCGO(plan, wantBinding, *index.CGOOriginals, readLimited, &result)
	}
	return result, nil
}

func (ref retainedOriginalRef) valid() bool {
	if ref.Missing == "producer-reported-unavailable" {
		return ref.Name == "" && ref.SHA256 == "" && ref.StoredAs == ""
	}
	if !fs.ValidPath(ref.Name) || ref.Name == "." || strings.Contains(ref.Name, "\\") ||
		!protectedSHA256(ref.SHA256) {
		return false
	}
	switch ref.Missing {
	case "":
		return ref.StoredAs == "sha256-"+ref.SHA256
	case "original-not-delivered", "original-unreadable", "digest-mismatch", "smoke-report-mismatch",
		"stored-original-missing", "stored-original-unreadable", "stored-digest-mismatch":
		return ref.StoredAs == ""
	default:
		return false
	}
}

func validIndexedWrapper(row retainedIndexUnit, obligation testallplan.Obligation) bool {
	if row.ExitCode == nil {
		return row.Terminal == (retainedOriginalRef{Missing: "wrapper-terminal-not-delivered"}) &&
			row.Log == nil && row.Smoke == nil
	}
	return *row.ExitCode >= 0 && *row.ExitCode <= 255 &&
		retainedWrapperName.MatchString(row.Terminal.Name) && row.Terminal.valid() &&
		row.Log != nil && row.Log.valid() &&
		(row.Log.Name == "" || path.Dir(row.Log.Name) == "logs" &&
			strings.HasPrefix(path.Base(row.Log.Name), path.Base(row.Terminal.Name)[:2]+"-") &&
			len(path.Base(row.Log.Name)) >= 4) &&
		(obligation.Artifact == "" && row.Smoke == nil ||
			obligation.Artifact != "" && row.Smoke != nil && row.Smoke.valid() &&
				(row.Smoke.Name == "" || row.Smoke.Name == obligation.Artifact))
}

func retainedWrapperMatches(record captureStep, binding retainedIndexBinding,
	row retainedIndexUnit, o testallplan.Obligation,
) bool {
	matchesRef := func(got diagnosticEvidence, ref retainedOriginalRef) bool {
		if got.Status == "unavailable" {
			return got.Reason != "" && got.Path == "" && got.SHA256 == "" &&
				ref == (retainedOriginalRef{Missing: "producer-reported-unavailable"})
		}
		return got.Status == "bound" && got.Reason == "" && got.Path != "" &&
			got.Path == ref.Name && got.SHA256 == ref.SHA256
	}
	if record.Schema != captureTerminalSchema ||
		record.captureIdentity != (captureIdentity{Identity: binding.Identity,
			PlanSHA: binding.PlanSHA256}) ||
		record.Step != row.ID || record.ExitCode != *row.ExitCode ||
		record.Disposition != o.Disposition || record.ResultMode != o.ResultMode || !matchesRef(
		record.Log, *row.Log) {
		return false
	}
	if o.Artifact != "" {
		return record.Kind == "smoke-terminal" && record.Target == o.Target &&
			record.ExpectedRuntime != nil &&
			*record.ExpectedRuntime == (o.ResultMode == testallplan.ResultRun) && record.Smoke != nil &&
			matchesRef(*record.Smoke, *row.Smoke)
	}
	kind := "terminal"
	switch o.ID {
	case "repo test script":
		kind = "go-suite-terminal"
	case answer.TestAllAuditStep:
		kind = "audit-terminal"
	}
	return record.Kind == kind && record.Target == "" && record.ExpectedRuntime == nil &&
		record.Smoke == nil
}
