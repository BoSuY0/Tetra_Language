package allocplan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/jsonexact"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
)

// ScopeReleasePlan tracks initialized source values. Their Drop methods run
// before the allocation releases for the scope, while storage is still live.
// The live slot belongs to the function frame, separate from allocator tokens.
type ScopeReleasePlan struct {
	Drops []ScopeDrop
}

type ScopeDrop struct {
	Local    string
	LiveSlot int
}

func (plan ScopeReleasePlan) EmitReverse(emit func(ScopeDrop) error) error {
	for index := len(plan.Drops) - 1; index >= 0; index-- {
		if err := emit(plan.Drops[index]); err != nil {
			return err
		}
	}
	return nil
}

const (
	ReleasePlanSchemaV1       = "tetra.alloc-release-plan.v1"
	ReleasePlanDigestPrefixV1 = "alloc-release-plan:sha256:"
)

type ReleasePlanV1 struct {
	Schema             string                                     `json:"schema"`
	ID                 string                                     `json:"id"`
	Digest             string                                     `json:"digest"`
	FunctionID         string                                     `json:"function_id"`
	ActionID           string                                     `json:"action_id"`
	ActionSource       string                                     `json:"action_source,omitempty"`
	Role               plir.ReleaseUseRole                        `json:"role"`
	BindingID          string                                     `json:"binding_id"`
	BindingDigest      string                                     `json:"binding_digest"`
	DescriptorID       string                                     `json:"descriptor_id"`
	DescriptorAction   releasecontract.ReleaseActionV1            `json:"descriptor_action"`
	EarlyReleaseSafe   bool                                       `json:"early_release_safe"`
	GuardIDs           []string                                   `json:"guard_ids"`
	Tokens             []ReleaseTokenPlanV1                       `json:"tokens"`
	DropFlags          []releasecontract.ReleaseDropFlagBindingV1 `json:"drop_flags"`
	ActionFactIDs      []string                                   `json:"action_fact_ids"`
	SourceReleaseFacts []string                                   `json:"source_release_facts"`
}

type ReleaseTokenPlanV1 struct {
	LeafPath       string                                   `json:"leaf_path"`
	TokenOrdinal   uint32                                   `json:"token_ordinal"`
	TokenValueID   string                                   `json:"token_value_id"`
	AllocationKind releasecontract.ReleaseAllocationRefKind `json:"allocation_kind"`
	Allocation     *ReleaseAllocationLinkV1                 `json:"allocation,omitempty"`
}

type ReleaseAllocationLinkV1 struct {
	ValueID    string `json:"value_id"`
	PlanID     string `json:"plan_id"`
	SiteID     string `json:"site_id"`
	PlanDigest string `json:"plan_digest"`
}

func (release ReleasePlanV1) IRRefV1() ir.IRReleasePlanRefV1 {
	return ir.IRReleasePlanRefV1{
		PlanID: release.ID, PlanDigest: release.Digest,
		ActionID: release.ActionID, ActionSource: release.ActionSource,
		Role: string(release.Role), BindingID: release.BindingID,
		BindingDigest:    release.BindingDigest,
		DescriptorID:     release.DescriptorID,
		DescriptorAction: string(release.DescriptorAction.Kind),
		EarlyReleaseSafe: release.EarlyReleaseSafe,
	}
}

func FinalizeReleasePlanV1(in ReleasePlanV1) (ReleasePlanV1, error) {
	out := canonicalReleasePlanV1(in)
	out.Digest = ""
	if err := validateReleasePlanFields(out); err != nil {
		return ReleasePlanV1{}, err
	}
	digest, err := releasePlanDigestCanonical(out)
	if err != nil {
		return ReleasePlanV1{}, err
	}
	out.Digest = digest
	return out, nil
}

func ValidateReleasePlanV1(in ReleasePlanV1) error {
	out := canonicalReleasePlanV1(in)
	if err := validateReleasePlanFields(out); err != nil {
		return err
	}
	if !validDigest(out.Digest, ReleasePlanDigestPrefixV1) {
		return fmt.Errorf("allocplan release %q has invalid digest %q", out.ID, out.Digest)
	}
	declared := out.Digest
	out.Digest = ""
	want, err := releasePlanDigestCanonical(out)
	if err != nil {
		return err
	}
	if declared != want {
		return fmt.Errorf(
			"allocplan release %q digest mismatch: declared %q, computed %q",
			out.ID,
			declared,
			want,
		)
	}
	return nil
}

// CopyPrivatePlanStateFrom clones the private collection records. The compiler
// seal copies the rest of Plan separately and checks equality of the whole Plan.
func (out *Plan) CopyPrivatePlanStateFrom(in *Plan) {
	out.collectionFieldCleanupsV1 = slices.Clone(in.collectionFieldCleanupsV1)
	out.flatOptionalCapturesV4 = slices.Clone(in.flatOptionalCapturesV4)
	for i := range out.flatOptionalCapturesV4 {
		row := &out.flatOptionalCapturesV4[i]
		row.locals.Bindings = slices.Clone(row.locals.Bindings)
		row.locals.Tokens = slices.Clone(row.locals.Tokens)
		row.steps = slices.Clone(row.steps)
		for j := range row.terminalSlots {
			slots := &row.terminalSlots[j]
			slots.cells = maps.Clone(slots.cells)
			slots.members = maps.Clone(slots.members)
		}
	}
}

func ClonePlan(in *Plan) *Plan {
	if in == nil {
		return nil
	}
	out := *in
	out.CopyPrivatePlanStateFrom(in)
	out.IslandBorrowedParamsV10 = append(
		[]IslandBorrowedParamSourceV10(nil), in.IslandBorrowedParamsV10...,
	)
	out.ReleaseDescriptorPool = cloneReleaseDescriptorPool(
		in.ReleaseDescriptorPool,
	)
	if in.GuardedConsumeSourcesV2 != nil {
		out.GuardedConsumeSourcesV2 = make([]GuardedConsumeSourceV2, len(in.GuardedConsumeSourcesV2))
		for i, row := range in.GuardedConsumeSourcesV2 {
			out.GuardedConsumeSourcesV2[i] = row
			if row.ParamProof != nil {
				proof := *row.ParamProof
				proof.Leaves = slices.Clone(proof.Leaves)
				for j := range proof.Leaves {
					proof.Leaves[j].Guards = slices.Clone(proof.Leaves[j].Guards)
				}
				out.GuardedConsumeSourcesV2[i].ParamProof = &proof
			}
			if row.NamedNestedIslandV12 != nil {
				fact := *row.NamedNestedIslandV12
				out.GuardedConsumeSourcesV2[i].NamedNestedIslandV12 = &fact
			}
		}
	}
	if in.GuardedConsumePhysicalV2 != nil {
		out.GuardedConsumePhysicalV2 = make(
			[]GuardedConsumePhysicalV2, len(in.GuardedConsumePhysicalV2),
		)
		for i, row := range in.GuardedConsumePhysicalV2 {
			out.GuardedConsumePhysicalV2[i] = CloneGuardedConsumePhysicalV2(row)
		}
	}
	if len(in.GuardedConsumeViewCFGV3) != 0 {
		out.GuardedConsumeViewCFGV3 = make([]GuardedConsumeViewCFGV3, len(in.GuardedConsumeViewCFGV3))
		for i, row := range in.GuardedConsumeViewCFGV3 {
			out.GuardedConsumeViewCFGV3[i] = CloneGuardedConsumeViewCFGV3(row)
		}
	}
	if len(in.GuardedConsumeViewPhysicalV3) != 0 {
		out.GuardedConsumeViewPhysicalV3 = make(
			[]GuardedConsumeViewPhysicalV3,
			len(in.GuardedConsumeViewPhysicalV3),
		)
		for i, row := range in.GuardedConsumeViewPhysicalV3 {
			out.GuardedConsumeViewPhysicalV3[i] = CloneGuardedConsumeViewPhysicalV3(row)
		}
	}
	if in.LoopCurrentOwnerPhisV1 != nil {
		out.LoopCurrentOwnerPhisV1 = make([]LoopCurrentOwnerPhiPlanV1, len(in.LoopCurrentOwnerPhisV1))
		for i, row := range in.LoopCurrentOwnerPhisV1 {
			out.LoopCurrentOwnerPhisV1[i] = CloneLoopCurrentOwnerPhiPlanV1(row)
		}
	}
	if in.LoopCurrentOwnerPhysicalV1 != nil {
		out.LoopCurrentOwnerPhysicalV1 = make(
			[]LoopCurrentOwnerPhysicalV1,
			len(in.LoopCurrentOwnerPhysicalV1),
		)
		for i, row := range in.LoopCurrentOwnerPhysicalV1 {
			out.LoopCurrentOwnerPhysicalV1[i] = CloneLoopCurrentOwnerPhysicalV1(row)
		}
	}
	if in.Functions == nil {
		return &out
	}
	out.Functions = make([]FunctionPlan, len(in.Functions))
	for i, fn := range in.Functions {
		out.Functions[i] = fn
		if fn.ReleaseUnsupported != nil {
			marker := *fn.ReleaseUnsupported
			out.Functions[i].ReleaseUnsupported = &marker
		}
		if fn.Allocations != nil {
			out.Functions[i].Allocations = make([]Allocation, len(fn.Allocations))
			for j, allocation := range fn.Allocations {
				out.Functions[i].Allocations[j] = cloneAllocation(allocation)
			}
		}
		if fn.Releases != nil {
			out.Functions[i].Releases = make([]ReleasePlanV1, len(fn.Releases))
			for j, release := range fn.Releases {
				out.Functions[i].Releases[j] = cloneReleasePlanV1(release)
			}
		}
		if fn.ReleaseBindings != nil {
			out.Functions[i].ReleaseBindings = make(
				[]releasecontract.ReleaseBindingV1,
				len(fn.ReleaseBindings),
			)
			for j, binding := range fn.ReleaseBindings {
				out.Functions[i].ReleaseBindings[j] =
					releasecontract.CanonicalReleaseBindingV1(binding)
			}
		}
	}
	return &out
}

func cloneReleaseDescriptorPool(
	in releasecontract.ReleaseDescriptorPoolV1,
) releasecontract.ReleaseDescriptorPoolV1 {
	out := in
	if in.Descriptors == nil {
		return out
	}
	out.Descriptors = make([]releasecontract.ReleaseDescriptorV1, len(in.Descriptors))
	for i, descriptor := range in.Descriptors {
		out.Descriptors[i] = descriptor
		out.Descriptors[i].Guards = cloneReleaseGuards(descriptor.Guards)
		if descriptor.Children == nil {
			continue
		}
		out.Descriptors[i].Children = make(
			[]releasecontract.ReleaseChildV1,
			len(descriptor.Children),
		)
		for j, child := range descriptor.Children {
			out.Descriptors[i].Children[j] = child
			out.Descriptors[i].Children[j].Guards = cloneReleaseGuards(child.Guards)
			if child.Repeat != nil {
				repeat := *child.Repeat
				out.Descriptors[i].Children[j].Repeat = &repeat
			}
		}
	}
	return out
}

func cloneReleaseGuards(
	in []releasecontract.ReleaseGuardV1,
) []releasecontract.ReleaseGuardV1 {
	if in == nil {
		return nil
	}
	out := make([]releasecontract.ReleaseGuardV1, len(in))
	for i, guard := range in {
		out[i] = guard
		if guard.ExpectedOrdinal != nil {
			expected := *guard.ExpectedOrdinal
			out[i].ExpectedOrdinal = &expected
		}
	}
	return out
}

func cloneReleasePlanV1(in ReleasePlanV1) ReleasePlanV1 {
	out := in
	out.GuardIDs = cloneStrings(in.GuardIDs)
	out.ActionFactIDs = cloneStrings(in.ActionFactIDs)
	out.SourceReleaseFacts = cloneStrings(in.SourceReleaseFacts)
	if in.DropFlags != nil {
		out.DropFlags = make(
			[]releasecontract.ReleaseDropFlagBindingV1,
			len(in.DropFlags),
		)
		copy(out.DropFlags, in.DropFlags)
	}
	if in.Tokens != nil {
		out.Tokens = make([]ReleaseTokenPlanV1, len(in.Tokens))
		for i, token := range in.Tokens {
			out.Tokens[i] = token
			if token.Allocation != nil {
				allocation := *token.Allocation
				out.Tokens[i].Allocation = &allocation
			}
		}
	}
	return out
}

func cloneStrings(in []string) []string {
	if in == nil {
		return nil
	}
	return append([]string{}, in...)
}

func cloneAllocation(in Allocation) Allocation {
	out := in
	out.ReasonCodes = cloneStrings(in.ReasonCodes)
	out.HeapReasonCodes = cloneStrings(in.HeapReasonCodes)
	out.SourceFactIDs = cloneStrings(in.SourceFactIDs)
	out.ProofIDs = cloneStrings(in.ProofIDs)
	if in.MemoryBackend != nil {
		backend := *in.MemoryBackend
		if in.MemoryBackend.Operations != nil {
			backend.Operations = make(
				[]runtimeabi.MemoryBackendOperation,
				len(in.MemoryBackend.Operations),
			)
			copy(backend.Operations, in.MemoryBackend.Operations)
		}
		out.MemoryBackend = &backend
	}
	if in.Domain != nil {
		domain := *in.Domain
		out.Domain = &domain
	}
	return out
}

func canonicalReleasePlanV1(in ReleasePlanV1) ReleasePlanV1 {
	out := in
	out.Schema = strings.TrimSpace(in.Schema)
	out.ID = strings.TrimSpace(in.ID)
	out.Digest = strings.TrimSpace(in.Digest)
	out.FunctionID = strings.TrimSpace(in.FunctionID)
	out.ActionID = strings.TrimSpace(in.ActionID)
	out.ActionSource = strings.TrimSpace(in.ActionSource)
	out.BindingID = strings.TrimSpace(in.BindingID)
	out.BindingDigest = strings.TrimSpace(in.BindingDigest)
	out.DescriptorID = strings.TrimSpace(in.DescriptorID)
	out.DescriptorAction.RuntimeActionID = strings.TrimSpace(
		in.DescriptorAction.RuntimeActionID,
	)
	out.GuardIDs = canonicalStrings(in.GuardIDs)
	out.ActionFactIDs = canonicalStrings(in.ActionFactIDs)
	out.SourceReleaseFacts = canonicalStrings(in.SourceReleaseFacts)
	out.Tokens = make([]ReleaseTokenPlanV1, len(in.Tokens))
	for i, token := range in.Tokens {
		out.Tokens[i] = token
		out.Tokens[i].LeafPath = strings.TrimSpace(token.LeafPath)
		out.Tokens[i].TokenValueID = strings.TrimSpace(token.TokenValueID)
		if token.Allocation != nil {
			allocation := *token.Allocation
			allocation.ValueID = strings.TrimSpace(allocation.ValueID)
			allocation.PlanID = strings.TrimSpace(allocation.PlanID)
			allocation.SiteID = strings.TrimSpace(allocation.SiteID)
			allocation.PlanDigest = strings.TrimSpace(allocation.PlanDigest)
			out.Tokens[i].Allocation = &allocation
		}
	}
	sort.SliceStable(out.Tokens, func(i, j int) bool {
		if out.Tokens[i].TokenOrdinal != out.Tokens[j].TokenOrdinal {
			return out.Tokens[i].TokenOrdinal < out.Tokens[j].TokenOrdinal
		}
		return out.Tokens[i].LeafPath < out.Tokens[j].LeafPath
	})
	out.DropFlags = canonicalDropFlags(in.DropFlags)
	return out
}

func canonicalStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, value := range in {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func canonicalDropFlags(
	in []releasecontract.ReleaseDropFlagBindingV1,
) []releasecontract.ReleaseDropFlagBindingV1 {
	out := make([]releasecontract.ReleaseDropFlagBindingV1, len(in))
	for i, flag := range in {
		out[i] = flag
		out[i].ValuePath = strings.TrimSpace(flag.ValuePath)
		out[i].FlagID = strings.TrimSpace(flag.FlagID)
		out[i].StateValueID = strings.TrimSpace(flag.StateValueID)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ValuePath != out[j].ValuePath {
			return out[i].ValuePath < out[j].ValuePath
		}
		if out[i].FlagID != out[j].FlagID {
			return out[i].FlagID < out[j].FlagID
		}
		return out[i].Mode < out[j].Mode
	})
	return out
}

func validateReleasePlanFields(plan ReleasePlanV1) error {
	if plan.Schema != ReleasePlanSchemaV1 {
		return fmt.Errorf(
			"allocplan release schema %q, want %q",
			plan.Schema,
			ReleasePlanSchemaV1,
		)
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{name: "id", value: plan.ID},
		{name: "function_id", value: plan.FunctionID},
		{name: "action_id", value: plan.ActionID},
		{name: "binding_id", value: plan.BindingID},
		{name: "binding_digest", value: plan.BindingDigest},
		{name: "descriptor_id", value: plan.DescriptorID},
	} {
		if field.value == "" {
			return fmt.Errorf("allocplan release requires %s", field.name)
		}
	}
	if !validDigest(plan.BindingDigest, releasecontract.ReleaseBindingDigestPrefix) {
		return fmt.Errorf("allocplan release %q has invalid binding digest", plan.ID)
	}
	if !validDigest(plan.DescriptorID, releasecontract.ReleaseDescriptorDigestPrefix) {
		return fmt.Errorf("allocplan release %q has invalid descriptor ID", plan.ID)
	}
	if err := validateReleaseRole(plan.Role); err != nil {
		return fmt.Errorf("allocplan release %q: %w", plan.ID, err)
	}
	if err := validateReleaseDescriptorAction(plan.DescriptorAction); err != nil {
		return fmt.Errorf("allocplan release %q: %w", plan.ID, err)
	}
	if err := validateUniqueStrings("guard", plan.GuardIDs); err != nil {
		return fmt.Errorf("allocplan release %q: %w", plan.ID, err)
	}
	if len(plan.SourceReleaseFacts) == 0 {
		return fmt.Errorf("allocplan release %q has no source release facts", plan.ID)
	}
	if len(plan.ActionFactIDs) == 0 {
		return fmt.Errorf("allocplan release %q has no exact action facts", plan.ID)
	}
	if err := validateUniqueStrings("action fact", plan.ActionFactIDs); err != nil {
		return fmt.Errorf("allocplan release %q: %w", plan.ID, err)
	}
	if err := validateUniqueStrings("source fact", plan.SourceReleaseFacts); err != nil {
		return fmt.Errorf("allocplan release %q: %w", plan.ID, err)
	}
	if err := validateReleaseTokens(plan.Tokens); err != nil {
		return fmt.Errorf("allocplan release %q: %w", plan.ID, err)
	}
	return validateReleaseDropFlags(plan.DropFlags)
}

func validateReleaseRole(role plir.ReleaseUseRole) error {
	switch role {
	case plir.ReleaseUseProduce, plir.ReleaseUseConsume,
		plir.ReleaseUseTransfer, plir.ReleaseUseDrop:
		return nil
	default:
		return fmt.Errorf("unknown role %q", role)
	}
}

func validateReleaseDescriptorAction(action releasecontract.ReleaseActionV1) error {
	switch action.Kind {
	case releasecontract.ReleaseActionChildren,
		releasecontract.ReleaseActionAllocation,
		releasecontract.ReleaseActionIsland:
		if action.RuntimeActionID != "" {
			return fmt.Errorf("descriptor action %q must not name runtime action", action.Kind)
		}
		return nil
	case releasecontract.ReleaseActionRuntimeBuiltin:
		if action.RuntimeActionID == "" {
			return fmt.Errorf("runtime descriptor action requires runtime action ID")
		}
		return nil
	default:
		return fmt.Errorf("unknown descriptor action %q", action.Kind)
	}
}

func validateUniqueStrings(label string, values []string) error {
	seen := map[string]struct{}{}
	for _, value := range values {
		if value == "" {
			return fmt.Errorf("empty %s", label)
		}
		if _, duplicate := seen[value]; duplicate {
			return fmt.Errorf("duplicate %s %q", label, value)
		}
		seen[value] = struct{}{}
	}
	return nil
}

func validateReleaseTokens(tokens []ReleaseTokenPlanV1) error {
	seenValues := map[string]struct{}{}
	for index, token := range tokens {
		if token.TokenOrdinal != uint32(index) {
			return fmt.Errorf(
				"token ordinal %d, want %d",
				token.TokenOrdinal,
				index,
			)
		}
		if token.TokenValueID == "" {
			return fmt.Errorf("token %d requires token_value_id", index)
		}
		if _, duplicate := seenValues[token.TokenValueID]; duplicate {
			return fmt.Errorf("duplicate token_value_id %q", token.TokenValueID)
		}
		seenValues[token.TokenValueID] = struct{}{}
		switch token.AllocationKind {
		case releasecontract.ReleaseAllocationIntent:
			if err := validateReleaseAllocationLink(token.Allocation); err != nil {
				return fmt.Errorf("token %d allocation: %w", index, err)
			}
		case releasecontract.ReleaseAllocationInherited:
			if token.Allocation != nil {
				return fmt.Errorf(
					"inherited token %d must not fabricate allocation storage",
					index,
				)
			}
		default:
			return fmt.Errorf(
				"token %d has unknown allocation kind %q",
				index,
				token.AllocationKind,
			)
		}
	}
	return nil
}

func validateReleaseAllocationLink(link *ReleaseAllocationLinkV1) error {
	if link == nil {
		return fmt.Errorf("missing allocation-plan link")
	}
	if link.ValueID == "" || link.PlanID == "" || link.SiteID == "" {
		return fmt.Errorf("incomplete allocation-plan link")
	}
	if !validDigest(link.PlanDigest, "alloc-plan:sha256:") {
		return fmt.Errorf("invalid allocation plan digest %q", link.PlanDigest)
	}
	return nil
}

func validateReleaseDropFlags(
	flags []releasecontract.ReleaseDropFlagBindingV1,
) error {
	seen := map[string]struct{}{}
	for _, flag := range flags {
		key := flag.ValuePath + "\x00" + flag.FlagID
		if flag.FlagID == "" {
			return fmt.Errorf("release drop flag requires flag_id")
		}
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("duplicate release drop flag %q", flag.FlagID)
		}
		seen[key] = struct{}{}
		switch flag.Mode {
		case releasecontract.ReleaseDropFlagAlwaysSet,
			releasecontract.ReleaseDropFlagAlwaysClear:
			if flag.StateValueID != "" || flag.WordIndex != 0 || flag.BitIndex != 0 {
				return fmt.Errorf("constant drop flag %q has runtime state", flag.FlagID)
			}
		case releasecontract.ReleaseDropFlagBitset:
			if flag.StateValueID == "" || flag.BitIndex >= 64 {
				return fmt.Errorf("invalid bitset drop flag %q", flag.FlagID)
			}
		default:
			return fmt.Errorf("unknown drop flag mode %q", flag.Mode)
		}
	}
	return nil
}

func releasePlanDigestCanonical(plan ReleasePlanV1) (string, error) {
	sum, err := jsonexact.SHA256("", &plan)
	if err != nil {
		return "", fmt.Errorf("allocplan release digest: %w", err)
	}
	return ReleasePlanDigestPrefixV1 + hex.EncodeToString(sum[:]), nil
}

func validDigest(value string, prefix string) bool {
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	hexPart := strings.TrimPrefix(value, prefix)
	if len(hexPart) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(hexPart)
	return err == nil
}

func verifyReleaseContractPlan(plan *Plan) error {
	if plan == nil {
		return fmt.Errorf("allocplan verifier: missing plan")
	}
	if !planHasReleaseContract(plan) {
		return nil
	}
	if plan.ReleaseABI != releasecontract.ReleaseABIV1 {
		return fmt.Errorf(
			"allocplan verifier: release ABI %q, want %q",
			plan.ReleaseABI,
			releasecontract.ReleaseABIV1,
		)
	}
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(
		plan.ReleaseDescriptorPool,
	); err != nil {
		return fmt.Errorf("allocplan verifier: invalid release descriptor pool: %w", err)
	}
	descriptors := releaseDescriptorIndex(plan.ReleaseDescriptorPool)
	seenReleases := map[string]struct{}{}
	for _, fn := range plan.Functions {
		if err := verifyFunctionReleaseContract(
			fn,
			plan.ReleaseDescriptorPool,
			descriptors,
			seenReleases,
		); err != nil {
			return err
		}
	}
	return nil
}

func planHasReleaseContract(plan *Plan) bool {
	if plan == nil {
		return false
	}
	if plan.ReleaseABI != "" || plan.ReleaseDescriptorPool.Schema != "" ||
		len(plan.ReleaseDescriptorPool.Descriptors) != 0 {
		return true
	}
	for _, fn := range plan.Functions {
		if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 0 ||
			len(fn.Releases) != 0 {
			return true
		}
	}
	return false
}

func verifyFunctionReleaseContract(
	fn FunctionPlan,
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	seenReleases map[string]struct{},
) error {
	if err := plir.ValidateReleaseLifecycleUnsupportedV1(
		fn.ReleaseUnsupported,
	); err != nil {
		return fmt.Errorf(
			"allocplan verifier: %s invalid release lifecycle marker: %w",
			fn.Name,
			err,
		)
	}
	if fn.ReleaseUnsupported != nil &&
		(len(fn.ReleaseBindings) != 0 || len(fn.Releases) != 0) {
		return fmt.Errorf(
			("allocplan verifier: %s release lifecycle marker cannot coexist " +
				"with planned release actions"),
			fn.Name,
		)
	}
	bindings := make(
		map[string]releasecontract.ReleaseBindingV1,
		len(fn.ReleaseBindings),
	)
	for _, binding := range fn.ReleaseBindings {
		if _, duplicate := bindings[binding.ID]; duplicate {
			return fmt.Errorf(
				"allocplan verifier: %s duplicate release binding %q",
				fn.Name,
				binding.ID,
			)
		}
		if binding.FunctionID != fn.Name {
			return fmt.Errorf(
				"allocplan verifier: %s release binding %q names function %q",
				fn.Name,
				binding.ID,
				binding.FunctionID,
			)
		}
		if err := releasecontract.ValidateReleaseBindingV1(binding, pool); err != nil {
			return fmt.Errorf(
				"allocplan verifier: %s invalid release binding %q: %w",
				fn.Name,
				binding.ID,
				err,
			)
		}
		bindings[binding.ID] = releasecontract.CanonicalReleaseBindingV1(binding)
	}
	allocations := make(map[string]Allocation, len(fn.Allocations))
	for _, allocation := range fn.Allocations {
		allocations[allocation.ValueID] = allocation
	}
	for _, release := range fn.Releases {
		if _, duplicate := seenReleases[release.ID]; duplicate {
			return fmt.Errorf(
				"allocplan verifier: duplicate release plan ID %q",
				release.ID,
			)
		}
		seenReleases[release.ID] = struct{}{}
		if err := ValidateReleasePlanV1(release); err != nil {
			return fmt.Errorf(
				"allocplan verifier: %s invalid release plan %q: %w",
				fn.Name,
				release.ID,
				err,
			)
		}
		if err := verifyReleasePlanReferences(
			fn.Name,
			release,
			bindings,
			descriptors,
			allocations,
		); err != nil {
			return err
		}
	}
	return nil
}

func verifyReleasePlanReferences(
	functionID string,
	release ReleasePlanV1,
	bindings map[string]releasecontract.ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	allocations map[string]Allocation,
) error {
	if release.FunctionID != functionID {
		return fmt.Errorf(
			"allocplan verifier: %s release %q names function %q",
			functionID,
			release.ID,
			release.FunctionID,
		)
	}
	binding, exists := bindings[release.BindingID]
	if !exists {
		return fmt.Errorf(
			"allocplan verifier: %s release %q references unknown binding %q",
			functionID,
			release.ID,
			release.BindingID,
		)
	}
	descriptor, exists := descriptors[release.DescriptorID]
	if !exists {
		return fmt.Errorf(
			"allocplan verifier: %s release %q references unknown descriptor %q",
			functionID,
			release.ID,
			release.DescriptorID,
		)
	}
	if release.BindingDigest != binding.Digest ||
		release.DescriptorID != binding.DescriptorID {
		return fmt.Errorf(
			"allocplan verifier: %s release %q mismatches binding %q",
			functionID,
			release.ID,
			binding.ID,
		)
	}
	if release.DescriptorAction != descriptor.Action {
		return fmt.Errorf(
			"allocplan verifier: %s release %q descriptor action mismatch",
			functionID,
			release.ID,
		)
	}
	if release.EarlyReleaseSafe != descriptor.EarlyReleaseSafe {
		return fmt.Errorf(
			"allocplan verifier: %s release %q early-release safety mismatch",
			functionID,
			release.ID,
		)
	}
	expectedGuards := scopedReleaseDescriptorGuardIDs(
		release.DescriptorID,
		descriptors,
	)
	if !sameCanonicalStrings(release.GuardIDs, expectedGuards) {
		return fmt.Errorf(
			"allocplan verifier: %s release %q guard set mismatch descriptor",
			functionID,
			release.ID,
		)
	}
	if err := verifyReleaseTokenReferences(release, binding, allocations); err != nil {
		return fmt.Errorf(
			"allocplan verifier: %s release %q: %w",
			functionID,
			release.ID,
			err,
		)
	}
	if !sameReleaseDropFlags(release.DropFlags, binding.DropFlags) {
		return fmt.Errorf(
			"allocplan verifier: %s release %q drop flags mismatch binding %q",
			functionID,
			release.ID,
			binding.ID,
		)
	}
	sourceFacts := make(map[string]struct{}, len(release.SourceReleaseFacts))
	for _, factID := range release.SourceReleaseFacts {
		sourceFacts[factID] = struct{}{}
	}
	for _, factID := range release.ActionFactIDs {
		if _, exists := sourceFacts[factID]; !exists {
			return fmt.Errorf(
				"allocplan verifier: %s release %q action fact %q lacks source evidence",
				functionID,
				release.ID,
				factID,
			)
		}
	}
	return nil
}

func verifyReleaseTokenReferences(
	release ReleasePlanV1,
	binding releasecontract.ReleaseBindingV1,
	allocations map[string]Allocation,
) error {
	if len(release.Tokens) != len(binding.Tokens) {
		return fmt.Errorf(
			"token count %d, want %d from binding",
			len(release.Tokens),
			len(binding.Tokens),
		)
	}
	for index, token := range release.Tokens {
		bound := binding.Tokens[index]
		if token.LeafPath != bound.LeafPath ||
			token.TokenOrdinal != bound.TokenOrdinal ||
			token.TokenValueID != bound.TokenValueID ||
			token.AllocationKind != bound.Allocation.Kind {
			return fmt.Errorf("token %d mismatches binding", index)
		}
		if token.AllocationKind == releasecontract.ReleaseAllocationInherited {
			if token.Allocation != nil {
				return fmt.Errorf("inherited token %d fabricated allocation link", index)
			}
			continue
		}
		if token.Allocation == nil ||
			token.Allocation.ValueID != bound.Allocation.AllocationValueID {
			return fmt.Errorf("token %d allocation link mismatches binding", index)
		}
		allocation, exists := allocations[token.Allocation.ValueID]
		if !exists || token.Allocation.PlanID != allocation.ID ||
			token.Allocation.SiteID != allocation.SiteID ||
			token.Allocation.PlanDigest != allocation.PlanDigest {
			return fmt.Errorf("token %d allocation link is not an exact plan", index)
		}
	}
	return nil
}

func sameReleaseDropFlags(
	left []releasecontract.ReleaseDropFlagBindingV1,
	right []releasecontract.ReleaseDropFlagBindingV1,
) bool {
	left = canonicalDropFlags(left)
	right = canonicalDropFlags(right)
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func scopedReleaseDescriptorGuardIDs(
	descriptorID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) []string {
	seenDescriptors := map[string]struct{}{}
	guards := map[string]struct{}{}
	var visit func(string)
	visit = func(id string) {
		if _, seen := seenDescriptors[id]; seen {
			return
		}
		seenDescriptors[id] = struct{}{}
		descriptor, ok := descriptors[id]
		if !ok {
			return
		}
		for _, guard := range descriptor.Guards {
			guards[guard.ID] = struct{}{}
		}
		for _, child := range descriptor.Children {
			for _, guard := range child.Guards {
				guards[guard.ID] = struct{}{}
			}
			if child.DescriptorID != "" {
				visit(child.DescriptorID)
			}
		}
	}
	visit(descriptorID)
	out := make([]string, 0, len(guards))
	for guardID := range guards {
		out = append(out, guardID)
	}
	return canonicalStrings(out)
}
