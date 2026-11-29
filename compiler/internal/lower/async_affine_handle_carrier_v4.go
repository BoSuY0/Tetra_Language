package lower

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// The D4-P8 pure terminal plan of async_task_typed_carriers_successor_v4.md
// sections 7 and 8 for one sets 12-17 certificate: the legacy task.i32,
// actor, or task.group carrier and its AffineProofV4 claim. Creating or
// moving a carrier never births a resource; failure, cancellation, an
// unobserved result, and caller unwind run the exact legacy drop. The plan
// emits no code, selects no runtime, and has no production caller.
const AsyncAffineHandlePlanSchemaV4 = "tetra.async-affine-handle-carrier-plan.v4"

type AsyncAffineStepKindV4 string

const (
	// AsyncAffineStepInstallClaimV4 moves the legacy right into the carrier
	// and installs its one claim. It births nothing.
	AsyncAffineStepInstallClaimV4    AsyncAffineStepKindV4 = "install_claim"
	AsyncAffineStepWriteCarrierV4    AsyncAffineStepKindV4 = "write_carrier"
	AsyncAffineStepWriteErrorV4      AsyncAffineStepKindV4 = "write_error"
	AsyncAffineStepCommitOutcomeV4   AsyncAffineStepKindV4 = "commit_outcome"
	AsyncAffineStepClaimV4           AsyncAffineStepKindV4 = "claim"
	AsyncAffineStepExcludeReadersV4  AsyncAffineStepKindV4 = "exclude_readers"
	AsyncAffineStepValidateV4        AsyncAffineStepKindV4 = "validate_carrier"
	AsyncAffineStepReadErrorV4       AsyncAffineStepKindV4 = "read_error"
	AsyncAffineStepClearSourceV4     AsyncAffineStepKindV4 = "clear_source_claim"
	AsyncAffineStepCommitMoveV4      AsyncAffineStepKindV4 = "commit_move"
	AsyncAffineStepLegacyDropV4      AsyncAffineStepKindV4 = "legacy_drop"
	AsyncAffineStepReleaseEnvelopeV4 AsyncAffineStepKindV4 = "release_result_envelope"
	AsyncAffineStepReleaseFrameV4    AsyncAffineStepKindV4 = "release_frame"

	AsyncAffinePlanSideProducerV4 = "producer"
	AsyncAffinePlanSideConsumerV4 = "consumer"

	// AsyncAffineGuardPresentV4 runs a drop only when the optional or enum
	// carrier holds its leaf. AsyncAffineGuardOwnedV4 runs a frame drop only
	// when the frame still owns the right, that is, it was not moved.
	AsyncAffineGuardPresentV4 = "present"
	AsyncAffineGuardOwnedV4   = "owned"

	AsyncAffineLeafResultV4 = "result"
)

type AsyncAffineOutcomeV4 string

const (
	AsyncAffineOutcomeNoneV4               AsyncAffineOutcomeV4 = ""
	AsyncAffineOutcomeSuccessV4            AsyncAffineOutcomeV4 = "success"
	AsyncAffineOutcomeSourceFailedV4       AsyncAffineOutcomeV4 = "source_failed"
	AsyncAffineOutcomeConstructionFailedV4 AsyncAffineOutcomeV4 = "construction_failed"
	AsyncAffineOutcomeCancelledV4          AsyncAffineOutcomeV4 = "cancelled"
)

// AsyncAffineProducerPathsV4 and AsyncAffineConsumerPathsV4 name every
// terminal path in plan order.
var (
	AsyncAffineProducerPathsV4 = []string{
		"success",
		"source_failed",
		"construction_failed",
		"cancel_before_publication",
		"cancel_after_candidate_commit",
	}
	AsyncAffineConsumerPathsV4 = []string{
		"join_success",
		"join_failed",
		"join_cancelled",
		"unobserved",
		"caller_unwind",
	}
)

// AsyncAffinePlanLeafV4 is one affine leaf the plan may move or drop.
type AsyncAffinePlanLeafV4 struct {
	Name         string                           `json:"name"`
	Kind         runtimeabi.AsyncAffineKindV4     `json:"kind"`
	Wrapper      runtimeabi.AsyncAffineWrapperV4  `json:"wrapper"`
	LayoutDigest string                           `json:"layout_digest"`
	Drop         []runtimeabi.AsyncAffineDropOpV4 `json:"drop"`
}

type AsyncAffinePlanStepV4 struct {
	Kind     AsyncAffineStepKindV4          `json:"kind"`
	Leaf     string                         `json:"leaf,omitempty"`
	Op       runtimeabi.AsyncAffineDropOpV4 `json:"op,omitempty"`
	Guard    string                         `json:"guard,omitempty"`
	Outcome  AsyncAffineOutcomeV4           `json:"outcome,omitempty"`
	Births   int                            `json:"births"`
	Moves    int                            `json:"moves"`
	Releases int                            `json:"releases"`
}

type AsyncAffinePlanPathV4 struct {
	Name    string                  `json:"name"`
	Side    string                  `json:"side"`
	Site    string                  `json:"site,omitempty"`
	Outcome AsyncAffineOutcomeV4    `json:"outcome,omitempty"`
	Steps   []AsyncAffinePlanStepV4 `json:"steps"`
}

type AsyncAffineHandlePlanV4 struct {
	Schema            string                  `json:"schema"`
	Status            string                  `json:"status"`
	Selection         string                  `json:"selection"`
	FunctionID        string                  `json:"function_id"`
	CarrierContract   string                  `json:"carrier_contract"`
	CertificateDigest string                  `json:"certificate_digest"`
	Throwing          bool                    `json:"throwing"`
	Leaves            []AsyncAffinePlanLeafV4 `json:"leaves"`
	Paths             []AsyncAffinePlanPathV4 `json:"paths"`
	Digest            string                  `json:"digest"`
}

// PlanAsyncAffineHandleCarrierV4 derives every terminal path of one P8
// certificate. The caller must have validated the certificate against
// checked source.
func PlanAsyncAffineHandleCarrierV4(
	certificate semantics.AsyncAffineHandleLifetimeCertificateV4,
) (AsyncAffineHandlePlanV4, error) {
	none := AsyncAffineHandlePlanV4{}
	if certificate.Schema != semantics.AsyncAffineHandleLifetimeSchemaV4 ||
		certificate.Status != runtimeabi.AsyncAffineHandleStatusV4 ||
		certificate.Selection != runtimeabi.AsyncAffineHandleSelectionV4 ||
		certificate.CarrierContract != runtimeabi.AsyncAffineHandleContractDigestV4() ||
		certificate.Digest == "" || certificate.FunctionID == "" {
		return none, fmt.Errorf(
			"async affine plan v4: certificate is not an unselected sets 12-17 certificate")
	}
	plan := AsyncAffineHandlePlanV4{
		Schema:            AsyncAffineHandlePlanSchemaV4,
		Status:            runtimeabi.AsyncAffineHandleStatusV4,
		Selection:         runtimeabi.AsyncAffineHandleSelectionV4,
		FunctionID:        certificate.FunctionID,
		CarrierContract:   certificate.CarrierContract,
		CertificateDigest: certificate.Digest,
		Throwing:          certificate.Throwing(),
	}
	result, err := asyncAffinePlanLeafV4(AsyncAffineLeafResultV4, certificate.Result)
	if err != nil {
		return none, err
	}
	plan.Leaves = append(plan.Leaves, result)
	var frame []AsyncAffinePlanLeafV4
	for _, value := range certificate.AffineFrameValues() {
		leaf, err := asyncAffinePlanLeafV4("frame:"+value.Name, *value.Layout)
		if err != nil {
			return none, err
		}
		plan.Leaves = append(plan.Leaves, leaf)
		frame = append(frame, leaf)
	}
	var sites []AsyncAffinePlanLeafV4
	for _, site := range certificate.AwaitSites {
		if site.NodeID == "" {
			return none, fmt.Errorf("async affine plan v4: await site has no node id")
		}
		leaf, err := asyncAffinePlanLeafV4("site:"+site.NodeID, site.Result)
		if err != nil {
			return none, err
		}
		if (site.Error != nil) != plan.Throwing {
			return none, fmt.Errorf("async affine plan v4: await site %s error carrier "+
				"does not match the certified Task", site.NodeID)
		}
		plan.Leaves = append(plan.Leaves, leaf)
		sites = append(sites, leaf)
	}
	plan.Paths = asyncAffineProducerPathsV4(result, frame, plan.Throwing)
	for index, site := range certificate.AwaitSites {
		plan.Paths = append(plan.Paths,
			asyncAffineConsumerPathsV4(site.NodeID, sites[index], site.Error != nil)...)
	}
	plan.Digest, err = asyncAffinePlanDigestV4(plan)
	if err != nil {
		return none, err
	}
	return plan, nil
}

func asyncAffinePlanLeafV4(
	name string,
	layout runtimeabi.AsyncAffineCarrierLayoutV4,
) (AsyncAffinePlanLeafV4, error) {
	if err := runtimeabi.ValidateAsyncAffineCarrierLayoutV4(layout); err != nil {
		return AsyncAffinePlanLeafV4{}, fmt.Errorf("async affine plan v4: %s: %w", name, err)
	}
	drop, err := runtimeabi.AsyncAffineLegacyDropV4(layout.Kind)
	if err != nil {
		return AsyncAffinePlanLeafV4{}, fmt.Errorf("async affine plan v4: %s: %w", name, err)
	}
	return AsyncAffinePlanLeafV4{
		Name:         name,
		Kind:         layout.Kind,
		Wrapper:      layout.Wrapper,
		LayoutDigest: layout.Digest,
		Drop:         drop,
	}, nil
}

func asyncAffinePresentGuardV4(leaf AsyncAffinePlanLeafV4) string {
	if leaf.Wrapper == runtimeabi.AsyncAffineWrapperOptionalV4 ||
		leaf.Wrapper == runtimeabi.AsyncAffineWrapperEnumV4 {
		return AsyncAffineGuardPresentV4
	}
	return ""
}

func asyncAffineStepV4(kind AsyncAffineStepKindV4) AsyncAffinePlanStepV4 {
	return AsyncAffinePlanStepV4{Kind: kind}
}

// asyncAffineDropStepsV4 expands the exact legacy drop of one leaf. The last
// operation releases the right once.
func asyncAffineDropStepsV4(leaf AsyncAffinePlanLeafV4, guard string) []AsyncAffinePlanStepV4 {
	steps := make([]AsyncAffinePlanStepV4, 0, len(leaf.Drop))
	for index, op := range leaf.Drop {
		step := AsyncAffinePlanStepV4{
			Kind:  AsyncAffineStepLegacyDropV4,
			Leaf:  leaf.Name,
			Op:    op,
			Guard: guard,
		}
		if index == len(leaf.Drop)-1 {
			step.Releases = 1
		}
		steps = append(steps, step)
	}
	return steps
}

// asyncAffineFrameDropsV4 drops every frame right the frame still owns, in
// reverse frame order.
func asyncAffineFrameDropsV4(frame []AsyncAffinePlanLeafV4) []AsyncAffinePlanStepV4 {
	var steps []AsyncAffinePlanStepV4
	for index := len(frame) - 1; index >= 0; index-- {
		steps = append(steps, asyncAffineDropStepsV4(frame[index], AsyncAffineGuardOwnedV4)...)
	}
	return steps
}

func asyncAffineProducerPathsV4(
	result AsyncAffinePlanLeafV4,
	frame []AsyncAffinePlanLeafV4,
	throwing bool,
) []AsyncAffinePlanPathV4 {
	install := AsyncAffinePlanStepV4{
		Kind:  AsyncAffineStepInstallClaimV4,
		Leaf:  result.Name,
		Guard: asyncAffinePresentGuardV4(result),
		Moves: 1,
	}
	commit := func(outcome AsyncAffineOutcomeV4) AsyncAffinePlanStepV4 {
		return AsyncAffinePlanStepV4{Kind: AsyncAffineStepCommitOutcomeV4, Outcome: outcome}
	}
	path := func(name string, outcome AsyncAffineOutcomeV4,
		parts ...[]AsyncAffinePlanStepV4) AsyncAffinePlanPathV4 {
		out := AsyncAffinePlanPathV4{
			Name:    name,
			Side:    AsyncAffinePlanSideProducerV4,
			Outcome: outcome,
		}
		for _, part := range parts {
			out.Steps = append(out.Steps, part...)
		}
		out.Steps = append(out.Steps, asyncAffineStepV4(AsyncAffineStepReleaseFrameV4))
		return out
	}
	exclude := []AsyncAffinePlanStepV4{asyncAffineStepV4(AsyncAffineStepExcludeReadersV4)}
	drops := asyncAffineFrameDropsV4(frame)
	paths := []AsyncAffinePlanPathV4{path("success", AsyncAffineOutcomeSuccessV4,
		[]AsyncAffinePlanStepV4{install, asyncAffineStepV4(AsyncAffineStepWriteCarrierV4)},
		exclude, drops, []AsyncAffinePlanStepV4{commit(AsyncAffineOutcomeSuccessV4)})}
	if throwing {
		paths = append(paths, path("source_failed", AsyncAffineOutcomeSourceFailedV4,
			exclude, drops, []AsyncAffinePlanStepV4{
				asyncAffineStepV4(AsyncAffineStepWriteErrorV4),
				commit(AsyncAffineOutcomeSourceFailedV4),
			}))
	}
	paths = append(paths,
		path("construction_failed", AsyncAffineOutcomeConstructionFailedV4, exclude, drops,
			[]AsyncAffinePlanStepV4{commit(AsyncAffineOutcomeConstructionFailedV4)}),
		path("cancel_before_publication", AsyncAffineOutcomeCancelledV4, exclude, drops,
			[]AsyncAffinePlanStepV4{commit(AsyncAffineOutcomeCancelledV4)}),
		path("cancel_after_candidate_commit", AsyncAffineOutcomeCancelledV4,
			[]AsyncAffinePlanStepV4{install, asyncAffineStepV4(AsyncAffineStepWriteCarrierV4)},
			exclude, asyncAffineDropStepsV4(result, asyncAffinePresentGuardV4(result)), drops,
			[]AsyncAffinePlanStepV4{commit(AsyncAffineOutcomeCancelledV4)}),
	)
	return paths
}

func asyncAffineConsumerPathsV4(
	site string,
	leaf AsyncAffinePlanLeafV4,
	throwing bool,
) []AsyncAffinePlanPathV4 {
	path := func(name string, steps ...AsyncAffinePlanStepV4) AsyncAffinePlanPathV4 {
		return AsyncAffinePlanPathV4{
			Name:  name,
			Side:  AsyncAffinePlanSideConsumerV4,
			Site:  site,
			Steps: steps,
		}
	}
	claim := asyncAffineStepV4(AsyncAffineStepClaimV4)
	exclude := asyncAffineStepV4(AsyncAffineStepExcludeReadersV4)
	envelope := asyncAffineStepV4(AsyncAffineStepReleaseEnvelopeV4)
	guard := asyncAffinePresentGuardV4(leaf)
	paths := []AsyncAffinePlanPathV4{path("join_success", claim, exclude,
		AsyncAffinePlanStepV4{Kind: AsyncAffineStepValidateV4, Leaf: leaf.Name},
		AsyncAffinePlanStepV4{Kind: AsyncAffineStepClearSourceV4, Leaf: leaf.Name, Guard: guard},
		AsyncAffinePlanStepV4{Kind: AsyncAffineStepCommitMoveV4, Leaf: leaf.Name, Guard: guard,
			Moves: 1},
		envelope)}
	if throwing {
		paths = append(paths, path("join_failed", claim, exclude,
			asyncAffineStepV4(AsyncAffineStepReadErrorV4), envelope))
	}
	paths = append(paths, path("join_cancelled", claim, exclude, envelope))
	unobserved := append([]AsyncAffinePlanStepV4{claim, exclude},
		asyncAffineDropStepsV4(leaf, guard)...)
	paths = append(paths, path("unobserved", append(unobserved, envelope)...))
	unwind := append([]AsyncAffinePlanStepV4{exclude}, asyncAffineDropStepsV4(leaf, guard)...)
	paths = append(paths, path("caller_unwind",
		append(unwind, asyncAffineStepV4(AsyncAffineStepReleaseFrameV4))...))
	return paths
}

// ValidateAsyncAffineHandlePlanV4 checks every path invariant and then the
// exact rebuild from the certificate.
func ValidateAsyncAffineHandlePlanV4(
	certificate semantics.AsyncAffineHandleLifetimeCertificateV4,
	plan AsyncAffineHandlePlanV4,
) error {
	if plan.Schema != AsyncAffineHandlePlanSchemaV4 ||
		plan.Status != runtimeabi.AsyncAffineHandleStatusV4 ||
		plan.Selection != runtimeabi.AsyncAffineHandleSelectionV4 {
		return fmt.Errorf("async affine plan v4: schema, status, or selection mismatch")
	}
	digest, err := asyncAffinePlanDigestV4(plan)
	if err != nil {
		return err
	}
	if plan.Digest != digest {
		return fmt.Errorf("async affine plan v4: plan digest mismatch")
	}
	leaves := map[string]AsyncAffinePlanLeafV4{}
	for _, leaf := range plan.Leaves {
		drop, err := runtimeabi.AsyncAffineLegacyDropV4(leaf.Kind)
		if err != nil || !reflect.DeepEqual(drop, leaf.Drop) || leaves[leaf.Name].Name != "" {
			return fmt.Errorf("async affine plan v4: leaf %s is not one exact legacy drop",
				leaf.Name)
		}
		leaves[leaf.Name] = leaf
	}
	for _, path := range plan.Paths {
		if err := asyncAffineValidatePathV4(plan, leaves, path); err != nil {
			return fmt.Errorf("async affine plan v4: %s %s %s: %w",
				path.Side, path.Site, path.Name, err)
		}
	}
	rebuilt, err := PlanAsyncAffineHandleCarrierV4(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, rebuilt) {
		return fmt.Errorf("async affine plan v4: plan does not match the certificate")
	}
	return nil
}

func asyncAffineValidatePathV4(
	plan AsyncAffineHandlePlanV4,
	leaves map[string]AsyncAffinePlanLeafV4,
	path AsyncAffinePlanPathV4,
) error {
	index := map[AsyncAffineStepKindV4][]int{}
	moves, releases, commits := 0, 0, 0
	dropped := map[string]int{}
	firstDrop := -1
	for position := 0; position < len(path.Steps); position++ {
		step := path.Steps[position]
		index[step.Kind] = append(index[step.Kind], position)
		if step.Births != 0 {
			return fmt.Errorf("step %s births %d: a carrier move births nothing", step.Kind,
				step.Births)
		}
		moves += step.Moves
		releases += step.Releases
		wantMove := step.Kind == AsyncAffineStepInstallClaimV4 ||
			step.Kind == AsyncAffineStepCommitMoveV4
		if step.Moves != 0 && (!wantMove || step.Moves != 1) || wantMove && step.Moves != 1 {
			return fmt.Errorf("step %s moves %d", step.Kind, step.Moves)
		}
		if step.Kind == AsyncAffineStepCommitOutcomeV4 {
			commits++
			if step.Outcome != path.Outcome || step.Outcome == AsyncAffineOutcomeNoneV4 {
				return fmt.Errorf("commit outcome %q on path outcome %q", step.Outcome,
					path.Outcome)
			}
		} else if step.Outcome != AsyncAffineOutcomeNoneV4 {
			return fmt.Errorf("step %s names an outcome", step.Kind)
		}
		if step.Kind != AsyncAffineStepLegacyDropV4 {
			if step.Releases != 0 || step.Op != "" {
				return fmt.Errorf("step %s releases or names a drop op", step.Kind)
			}
			if err := asyncAffineValidateLeafRefV4(leaves, path, step); err != nil {
				return err
			}
			continue
		}
		leaf, ok := leaves[step.Leaf]
		if !ok || dropped[step.Leaf] != 0 {
			return fmt.Errorf("leaf %q is unknown or dropped twice", step.Leaf)
		}
		dropped[step.Leaf]++
		if firstDrop < 0 {
			firstDrop = position
		}
		if position+len(leaf.Drop) > len(path.Steps) {
			return fmt.Errorf("leaf %s drop is truncated", leaf.Name)
		}
		for offset, op := range leaf.Drop {
			got := path.Steps[position+offset]
			want := asyncAffineDropStepsV4(leaf, asyncAffineDropGuardV4(leaf))[offset]
			if !reflect.DeepEqual(got, want) || got.Op != op {
				return fmt.Errorf("leaf %s drop step %d is %+v, want %+v", leaf.Name, offset,
					got, want)
			}
		}
		releases += 1 - step.Releases
		position += len(leaf.Drop) - 1
	}
	last := len(path.Steps) - 1
	before := func(first, second AsyncAffineStepKindV4) bool {
		a, b := index[first], index[second]
		return len(a) == 1 && len(b) == 1 && a[0] < b[0]
	}
	once := func(kind AsyncAffineStepKindV4) bool { return len(index[kind]) == 1 }
	excludeBeforeDrops := firstDrop < 0 ||
		(once(AsyncAffineStepExcludeReadersV4) && index[AsyncAffineStepExcludeReadersV4][0] <
			firstDrop)
	if !excludeBeforeDrops || releases != len(dropped) {
		return fmt.Errorf("readers are not excluded before drops or a drop releases twice")
	}
	if path.Side == AsyncAffinePlanSideProducerV4 {
		frame := index[AsyncAffineStepReleaseFrameV4]
		if path.Site != "" || commits != 1 || len(frame) != 1 || frame[0] != last ||
			len(index[AsyncAffineStepClaimV4]) != 0 ||
			len(index[AsyncAffineStepCommitMoveV4]) != 0 {
			return fmt.Errorf("producer does not commit once and release its frame last")
		}
		commit := index[AsyncAffineStepCommitOutcomeV4][0]
		for leaf := range leaves {
			if asyncAffineFrameLeafV4(leaf) && dropped[leaf] == 0 {
				return fmt.Errorf("frame leaf %s has no guarded drop", leaf)
			}
			if !asyncAffineFrameLeafV4(leaf) && leaf != AsyncAffineLeafResultV4 &&
				dropped[leaf] != 0 {
				return fmt.Errorf("producer drops await leaf %s", leaf)
			}
		}
		install := len(index[AsyncAffineStepInstallClaimV4])
		write := len(index[AsyncAffineStepWriteCarrierV4])
		switch path.Name {
		case "success":
			if path.Outcome != AsyncAffineOutcomeSuccessV4 || moves != 1 || install != 1 ||
				!before(AsyncAffineStepInstallClaimV4, AsyncAffineStepWriteCarrierV4) ||
				!before(AsyncAffineStepWriteCarrierV4, AsyncAffineStepExcludeReadersV4) ||
				index[AsyncAffineStepWriteCarrierV4][0] > commit ||
				dropped[AsyncAffineLeafResultV4] != 0 ||
				len(index[AsyncAffineStepWriteErrorV4]) != 0 {
				return fmt.Errorf("success does not move the right once without a drop")
			}
		case "source_failed", "construction_failed", "cancel_before_publication":
			want := map[string]AsyncAffineOutcomeV4{
				"source_failed":             AsyncAffineOutcomeSourceFailedV4,
				"construction_failed":       AsyncAffineOutcomeConstructionFailedV4,
				"cancel_before_publication": AsyncAffineOutcomeCancelledV4,
			}[path.Name]
			errors := len(index[AsyncAffineStepWriteErrorV4])
			if path.Outcome != want || moves != 0 || install != 0 || write != 0 ||
				dropped[AsyncAffineLeafResultV4] != 0 ||
				(path.Name == "source_failed") != (errors == 1) || errors > 1 ||
				(path.Name == "source_failed" && !plan.Throwing) ||
				(errors == 1 && index[AsyncAffineStepWriteErrorV4][0] > commit) {
				return fmt.Errorf("failure path publishes a carrier or the wrong error")
			}
		case "cancel_after_candidate_commit":
			if path.Outcome != AsyncAffineOutcomeCancelledV4 || moves != 1 || install != 1 ||
				write != 1 || dropped[AsyncAffineLeafResultV4] != 1 ||
				!before(AsyncAffineStepWriteCarrierV4, AsyncAffineStepExcludeReadersV4) ||
				len(index[AsyncAffineStepWriteErrorV4]) != 0 {
				return fmt.Errorf("late cancel does not drop the active carrier once")
			}
		default:
			return fmt.Errorf("unknown producer path")
		}
		if firstDrop >= 0 && firstDrop > commit {
			return fmt.Errorf("producer drops after it commits")
		}
		return nil
	}
	if path.Side != AsyncAffinePlanSideConsumerV4 || path.Site == "" || commits != 0 ||
		path.Outcome != AsyncAffineOutcomeNoneV4 ||
		len(index[AsyncAffineStepInstallClaimV4]) != 0 ||
		len(index[AsyncAffineStepWriteCarrierV4]) != 0 ||
		len(index[AsyncAffineStepWriteErrorV4]) != 0 {
		return fmt.Errorf("consumer path writes or commits a producer outcome")
	}
	site := "site:" + path.Site
	for leaf := range dropped {
		if leaf != site {
			return fmt.Errorf("consumer drops leaf %s outside its site", leaf)
		}
	}
	envelope := index[AsyncAffineStepReleaseEnvelopeV4]
	enveloped := len(envelope) == 1 && envelope[0] == last &&
		len(index[AsyncAffineStepReleaseFrameV4]) == 0 &&
		before(AsyncAffineStepClaimV4, AsyncAffineStepExcludeReadersV4)
	plain := len(index[AsyncAffineStepValidateV4]) == 0 &&
		len(index[AsyncAffineStepClearSourceV4]) == 0 && moves == 0
	switch path.Name {
	case "join_success":
		if !enveloped || moves != 1 || len(dropped) != 0 ||
			!before(AsyncAffineStepExcludeReadersV4, AsyncAffineStepValidateV4) ||
			!before(AsyncAffineStepValidateV4, AsyncAffineStepClearSourceV4) ||
			!before(AsyncAffineStepClearSourceV4, AsyncAffineStepCommitMoveV4) ||
			len(index[AsyncAffineStepReadErrorV4]) != 0 {
			return fmt.Errorf("join does not clear the source claim before one move")
		}
	case "join_failed":
		if !enveloped || !plain || len(dropped) != 0 || !plan.Throwing ||
			!before(AsyncAffineStepExcludeReadersV4, AsyncAffineStepReadErrorV4) {
			return fmt.Errorf("failed join moves or drops a right")
		}
	case "join_cancelled":
		if !enveloped || !plain || len(dropped) != 0 || len(path.Steps) != 3 {
			return fmt.Errorf("cancelled join touches the dropped carrier")
		}
	case "unobserved":
		if !enveloped || !plain || dropped[site] != 1 ||
			len(index[AsyncAffineStepReadErrorV4]) != 0 {
			return fmt.Errorf("unobserved result is not dropped once by its owner")
		}
	case "caller_unwind":
		frame := index[AsyncAffineStepReleaseFrameV4]
		if !plain || dropped[site] != 1 || len(frame) != 1 || frame[0] != last ||
			len(envelope) != 0 || len(index[AsyncAffineStepClaimV4]) != 0 ||
			len(index[AsyncAffineStepReadErrorV4]) != 0 {
			return fmt.Errorf("caller unwind does not drop its claim once")
		}
	default:
		return fmt.Errorf("unknown consumer path")
	}
	return nil
}

func asyncAffineValidateLeafRefV4(
	leaves map[string]AsyncAffinePlanLeafV4,
	path AsyncAffinePlanPathV4,
	step AsyncAffinePlanStepV4,
) error {
	switch step.Kind {
	case AsyncAffineStepInstallClaimV4:
		leaf, ok := leaves[step.Leaf]
		if !ok || step.Leaf != AsyncAffineLeafResultV4 ||
			step.Guard != asyncAffinePresentGuardV4(leaf) {
			return fmt.Errorf("install claim on leaf %q guard %q", step.Leaf, step.Guard)
		}
	case AsyncAffineStepValidateV4, AsyncAffineStepClearSourceV4, AsyncAffineStepCommitMoveV4:
		leaf, ok := leaves[step.Leaf]
		guard := asyncAffinePresentGuardV4(leaf)
		if step.Kind == AsyncAffineStepValidateV4 {
			guard = ""
		}
		if !ok || step.Leaf != "site:"+path.Site || step.Guard != guard {
			return fmt.Errorf("step %s on leaf %q guard %q", step.Kind, step.Leaf, step.Guard)
		}
	default:
		if step.Leaf != "" || step.Guard != "" {
			return fmt.Errorf("step %s names a leaf or guard", step.Kind)
		}
	}
	return nil
}

func asyncAffineFrameLeafV4(name string) bool {
	return len(name) > len("frame:") && name[:len("frame:")] == "frame:"
}

func asyncAffineDropGuardV4(leaf AsyncAffinePlanLeafV4) string {
	if asyncAffineFrameLeafV4(leaf.Name) {
		return AsyncAffineGuardOwnedV4
	}
	return asyncAffinePresentGuardV4(leaf)
}

func asyncAffinePlanDigestV4(plan AsyncAffineHandlePlanV4) (string, error) {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("async affine plan v4: encode plan: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-affine-plan:sha256:" + hex.EncodeToString(sum[:]), nil
}
