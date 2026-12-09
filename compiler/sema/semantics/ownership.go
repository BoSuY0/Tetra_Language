package semantics

import (
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	semanticsflow "tetra_language/compiler/sema/semantics/flow"
)

func initialReturnResourceParam(returnType string, types map[string]*TypeInfo) int {
	if typeContainsResourceHandle(returnType, types) {
		return regionUnknown
	}
	return regionNone
}

func cloneReturnRegionSummary(in ReturnRegionSummary) ReturnRegionSummary {
	return semanticsflow.CloneReturnRegionSummary(in)
}

func returnRegionSummariesEqual(a, b ReturnRegionSummary) bool {
	return semanticsflow.ReturnRegionSummariesEqual(a, b)
}

func cloneReturnResourceSummary(in ReturnResourceSummary) ReturnResourceSummary {
	return semanticsflow.CloneReturnResourceSummary(in)
}

func returnResourceSummariesEqual(a, b ReturnResourceSummary) bool {
	return semanticsflow.ReturnResourceSummariesEqual(a, b)
}

func inoutSliceOwnerSummaryForState(
	params []frontend.ParamDecl,
	types map[string]*TypeInfo,
	state *regionState,
) map[int]ReturnResourceSummary {
	out := map[int]ReturnResourceSummary{}
	if state == nil {
		return out
	}
	for paramIndex, param := range params {
		if param.Ownership != "inout" {
			continue
		}
		leaves := ownedRegionSliceLeafPaths(
			param.Type.Name,
			types,
			"",
			map[string]bool{},
		)
		if len(leaves) == 0 {
			continue
		}
		summary := ReturnResourceSummary{}
		for _, leaf := range leaves {
			owner, found := state.ownedRegionSliceOwner(
				joinResourcePath(param.Name, leaf),
			)
			provenance := ResourceProvenance{ParamIndex: regionNone}
			if found && owner != "" {
				if sourceIndex, sourcePath, ok :=
					state.ownedRegionSliceOwnerParamSource(owner); ok {
					provenance = ResourceProvenance{
						ParamIndex: sourceIndex,
						ParamPath:  sourcePath,
					}
				} else {
					provenance.ParamIndex = regionUnknown
				}
			}
			summary[leaf] = []ResourceProvenance{provenance}
		}
		out[paramIndex] = summary
	}
	return out
}

func cloneInoutSliceOwnerSummary(
	in map[int]ReturnResourceSummary,
) map[int]ReturnResourceSummary {
	if len(in) == 0 {
		return map[int]ReturnResourceSummary{}
	}
	out := make(map[int]ReturnResourceSummary, len(in))
	for paramIndex, summary := range in {
		out[paramIndex] = cloneReturnResourceSummary(summary)
	}
	return out
}

func bindConsentTokenMoveOwnershipV1(
	fn *frontend.FuncDecl,
	policy functionClausePolicy,
) error {
	if fn == nil || policy.consentParam == "" {
		return nil
	}
	for i := range fn.Params {
		param := &fn.Params[i]
		if param.Name != policy.consentParam {
			continue
		}
		if param.Type.Name != "consent.token" {
			return privacyDiagnosticf(
				param.At,
				"semantic clause 'consent' parameter '%s' must have type consent.token",
				param.Name,
			)
		}
		switch param.Ownership {
		case "", "consume":
			param.Ownership = "consume"
			return nil
		default:
			return privacyDiagnosticf(
				param.At,
				("consent token parameter '%s' is move-only and must use consume " +
					"ownership"),
				param.Name,
			)
		}
	}
	return privacyDiagnosticf(
		fn.Pos,
		"semantic clause 'consent' references unknown parameter '%s'",
		policy.consentParam,
	)
}

type flowSnapshot struct {
	reachable              bool
	consumedVars           map[string]frontend.Position
	maybeConsumedVars      map[string]ownershipJoinConflict
	ownershipAliases       map[string]string
	borrowedPtrAliases     map[string]string
	ownedRegionSliceOwners map[string]string
	ownedAllocationSlices  map[string]bool
	unknownVars            map[string]bool
	unknownConflicts       map[string]regionConflict
	awaitInvalidatedBorrow map[int]frontend.Position
	awaitInvalidatedPath   map[string]frontend.Position
	consumedResources      map[int]frontend.Position
	resourceVars           map[string]int
	unknownResources       map[int]bool
	finalizedResources     map[int]resourceFinalization
	deferCaptureFrames     []map[string]frontend.Position
}

type loopFlowExit struct {
	label string
	vars  map[string]int
	flow  flowSnapshot
	taint map[string]bool
}

type loopFlowFrame struct {
	breaks    []loopFlowExit
	continues []loopFlowExit
}

func snapshotFlow(state *regionState) flowSnapshot {
	return flowSnapshot{
		reachable:              state.reachable,
		consumedVars:           copyConsumedVars(state.consumedVars),
		maybeConsumedVars:      copyOwnershipJoinConflicts(state.maybeConsumedVars),
		ownershipAliases:       copyStringMap(state.ownershipAliases),
		borrowedPtrAliases:     copyStringMap(state.borrowedPtrAliases),
		ownedRegionSliceOwners: copyStringMap(state.ownedRegionSliceOwners),
		ownedAllocationSlices:  copyBoolMap(state.ownedAllocationSlices),
		unknownVars:            copyBoolMap(state.unknownVars),
		unknownConflicts:       copyRegionConflictMap(state.unknownConflicts),
		awaitInvalidatedBorrow: copyPositionByIntMap(state.awaitInvalidatedBorrow),
		awaitInvalidatedPath:   copyPositionByStringMap(state.awaitInvalidatedPath),
		consumedResources:      copyConsumedResources(state.consumedResources),
		resourceVars:           copyResourceVars(state.resourceVars),
		unknownResources:       copyUnknownResources(state.unknownResources),
		finalizedResources:     copyFinalizedResources(state.finalizedResources),
		deferCaptureFrames:     copyDeferCaptureFrames(state.deferCaptureFrames),
	}
}

func restoreFlow(state *regionState, snap flowSnapshot) {
	state.reachable = snap.reachable
	state.consumedVars = copyConsumedVars(snap.consumedVars)
	state.maybeConsumedVars = copyOwnershipJoinConflicts(snap.maybeConsumedVars)
	state.ownershipAliases = copyStringMap(snap.ownershipAliases)
	state.borrowedPtrAliases = copyStringMap(snap.borrowedPtrAliases)
	state.ownedRegionSliceOwners = copyStringMap(snap.ownedRegionSliceOwners)
	state.ownedAllocationSlices = copyBoolMap(snap.ownedAllocationSlices)
	state.unknownVars = copyBoolMap(snap.unknownVars)
	state.unknownConflicts = copyRegionConflictMap(snap.unknownConflicts)
	state.awaitInvalidatedBorrow = copyPositionByIntMap(snap.awaitInvalidatedBorrow)
	state.awaitInvalidatedPath = copyPositionByStringMap(snap.awaitInvalidatedPath)
	state.consumedResources = copyConsumedResources(snap.consumedResources)
	state.resourceVars = copyResourceVars(snap.resourceVars)
	state.unknownResources = copyUnknownResources(snap.unknownResources)
	state.finalizedResources = copyFinalizedResources(snap.finalizedResources)
	state.deferCaptureFrames = copyDeferCaptureFrames(snap.deferCaptureFrames)
}

func mergeFlow(state *regionState, a, b flowSnapshot) {
	mergeFlowWithLabels(state, a, b, "left", "right")
}

func mergeFlowWithLabels(
	state *regionState,
	a, b flowSnapshot,
	leftLabel, rightLabel string,
) {
	joined := semanticsflow.JoinWithLabels(
		canonicalFlowStateFromSnapshot(state, nil, a),
		canonicalFlowStateFromSnapshot(state, nil, b),
		leftLabel,
		rightLabel,
		flowJoinOptions(state),
	)
	restoreFlow(state, flowSnapshotFromCanonical(joined))
}

func canonicalFlowStateFromSnapshot(
	state *regionState,
	vars map[string]int,
	snap flowSnapshot,
) semanticsflow.FlowState {
	flow := semanticsflow.NewReachableState()
	flow.Reachable = snap.reachable
	flow.Availability = canonicalAvailabilityMap(snap)
	flow.OwnershipAliases = copyStringMap(snap.ownershipAliases)
	flow.BorrowedPointerOwners = copyStringMap(snap.borrowedPtrAliases)
	flow.RegionBindings = canonicalRegionBindings(vars)
	flow.RegionConflicts = canonicalRegionConflicts(snap.unknownConflicts)
	flow.ResourceIdentities = canonicalResourceIdentities(state, snap)
	flow.ResourceAvailability = canonicalResourceAvailability(snap.consumedResources)
	flow.ResourceFinalization = canonicalResourceFinalizations(snap.finalizedResources)
	flow.OwnedRegionSliceOwners = copyStringMap(snap.ownedRegionSliceOwners)
	flow.OwnedAllocationSlices = copyBoolMap(snap.ownedAllocationSlices)
	flow.AwaitInvalidatedBorrows = copyPositionByIntMap(snap.awaitInvalidatedBorrow)
	flow.AwaitInvalidatedPaths = copyPositionByStringMap(snap.awaitInvalidatedPath)
	flow.PendingDeferCaptures = copyDeferCaptureFrames(snap.deferCaptureFrames)
	return flow
}

func restoreCanonicalFlowState(state *regionState, flow semanticsflow.FlowState) {
	if state == nil {
		return
	}
	snap := flowSnapshotFromCanonical(flow)
	restoreFlow(state, snap)
	state.regionVars = regionVarsFromCanonical(flow.RegionBindings)
	state.unknownVars = unknownVarsFromCanonical(flow.RegionBindings)
	state.unknownConflicts = regionConflictsFromCanonical(flow.RegionConflicts)
	restoreResourceProvenanceFromCanonical(state, flow.ResourceIdentities)
}

func flowSnapshotFromCanonical(flow semanticsflow.FlowState) flowSnapshot {
	consumed, maybe := consumedVarsFromCanonical(flow.Availability)
	return flowSnapshot{
		reachable:              flow.Reachable,
		consumedVars:           consumed,
		maybeConsumedVars:      maybe,
		ownershipAliases:       copyStringMap(flow.OwnershipAliases),
		borrowedPtrAliases:     copyStringMap(flow.BorrowedPointerOwners),
		ownedRegionSliceOwners: copyStringMap(flow.OwnedRegionSliceOwners),
		ownedAllocationSlices:  copyBoolMap(flow.OwnedAllocationSlices),
		unknownVars:            unknownVarsFromCanonical(flow.RegionBindings),
		unknownConflicts:       regionConflictsFromCanonical(flow.RegionConflicts),
		awaitInvalidatedBorrow: copyPositionByIntMap(flow.AwaitInvalidatedBorrows),
		awaitInvalidatedPath:   copyPositionByStringMap(flow.AwaitInvalidatedPaths),
		consumedResources: consumedResourcesFromCanonical(
			flow.ResourceAvailability,
		),
		resourceVars:     resourceVarsFromCanonical(flow.ResourceIdentities),
		unknownResources: unknownResourcesFromCanonical(flow.ResourceIdentities),
		finalizedResources: resourceFinalizationsFromCanonical(
			flow.ResourceFinalization,
		),
		deferCaptureFrames: copyDeferCaptureFrames(flow.PendingDeferCaptures),
	}
}

func flowJoinOptions(state *regionState) semanticsflow.JoinOptions {
	return semanticsflow.JoinOptions{
		AllocateResourceID: func(merge semanticsflow.ResourceMerge) int {
			if state == nil {
				return 0
			}
			return state.allocateResourceID()
		},
	}
}

func canonicalAvailabilityMap(snap flowSnapshot) map[string]semanticsflow.Availability {
	out := map[string]semanticsflow.Availability{}
	names := make(map[string]struct{})
	for name := range snap.consumedVars {
		names[name] = struct{}{}
	}
	for name := range snap.maybeConsumedVars {
		names[name] = struct{}{}
	}
	for name := range names {
		if conflict, ok := snap.maybeConsumedVars[name]; ok {
			out[name] = semanticsflow.Availability{
				Kind:          semanticsflow.AvailabilityMaybeConsumed,
				Pos:           ownershipJoinConflictPosition(conflict),
				LeftLabel:     conflict.leftLabel,
				LeftConsumed:  conflict.leftConsumed,
				LeftPos:       conflict.leftPos,
				RightLabel:    conflict.rightLabel,
				RightConsumed: conflict.rightConsumed,
				RightPos:      conflict.rightPos,
			}
			continue
		}
		out[name] = semanticsflow.Availability{
			Kind: semanticsflow.AvailabilityConsumed,
			Pos:  snap.consumedVars[name],
		}
	}
	return out
}

func consumedVarsFromCanonical(
	availability map[string]semanticsflow.Availability,
) (map[string]frontend.Position, map[string]ownershipJoinConflict) {
	consumed := make(map[string]frontend.Position)
	maybe := make(map[string]ownershipJoinConflict)
	for name, state := range availability {
		switch state.Kind {
		case semanticsflow.AvailabilityConsumed:
			consumed[name] = state.Pos
		case semanticsflow.AvailabilityMaybeConsumed:
			pos := state.Pos
			if pos.Line == 0 {
				pos = earliestPosition(state.LeftPos, state.RightPos)
			}
			consumed[name] = pos
			maybe[name] = ownershipJoinConflict{
				leftLabel:     state.LeftLabel,
				leftConsumed:  state.LeftConsumed,
				leftPos:       state.LeftPos,
				rightLabel:    state.RightLabel,
				rightConsumed: state.RightConsumed,
				rightPos:      state.RightPos,
			}
		}
	}
	return consumed, maybe
}

func canonicalRegionBindings(
	vars map[string]int,
) map[string]semanticsflow.RegionBinding {
	out := map[string]semanticsflow.RegionBinding{}
	for name, regionID := range vars {
		switch regionID {
		case regionNone:
			continue
		case regionUnknown:
			out[name] = semanticsflow.RegionBinding{Kind: semanticsflow.RegionUnknown}
		default:
			out[name] = semanticsflow.RegionBinding{
				Kind:     semanticsflow.RegionExact,
				RegionID: regionID,
			}
		}
	}
	return out
}

func regionVarsFromCanonical(
	bindings map[string]semanticsflow.RegionBinding,
) map[string]int {
	out := make(map[string]int)
	for name, binding := range bindings {
		switch binding.Kind {
		case semanticsflow.RegionExact:
			out[name] = binding.RegionID
		case semanticsflow.RegionUnknown:
			out[name] = regionUnknown
		}
	}
	return out
}

func unknownVarsFromCanonical(
	bindings map[string]semanticsflow.RegionBinding,
) map[string]bool {
	out := make(map[string]bool)
	for name, binding := range bindings {
		if binding.Kind == semanticsflow.RegionUnknown {
			out[name] = true
		}
	}
	return out
}

func canonicalRegionConflicts(
	conflicts map[string]regionConflict,
) map[string]semanticsflow.RegionConflict {
	out := map[string]semanticsflow.RegionConflict{}
	for name, conflict := range conflicts {
		out[name] = semanticsflow.RegionConflict{
			LeftLabel:   conflict.leftLabel,
			LeftKind:    canonicalRegionKind(conflict.leftRegion),
			LeftRegion:  conflict.leftRegion,
			RightLabel:  conflict.rightLabel,
			RightKind:   canonicalRegionKind(conflict.rightRegion),
			RightRegion: conflict.rightRegion,
		}
	}
	return out
}

func regionConflictsFromCanonical(
	conflicts map[string]semanticsflow.RegionConflict,
) map[string]regionConflict {
	out := map[string]regionConflict{}
	for name, conflict := range conflicts {
		out[name] = regionConflict{
			leftLabel: conflict.LeftLabel,
			leftRegion: regionIDFromCanonicalConflict(
				conflict.LeftKind,
				conflict.LeftRegion,
			),
			rightLabel: conflict.RightLabel,
			rightRegion: regionIDFromCanonicalConflict(
				conflict.RightKind,
				conflict.RightRegion,
			),
		}
	}
	return out
}

func canonicalRegionKind(regionID int) semanticsflow.RegionBindingKind {
	switch regionID {
	case regionNone:
		return semanticsflow.RegionNone
	case regionUnknown:
		return semanticsflow.RegionUnknown
	default:
		return semanticsflow.RegionExact
	}
}

func regionIDFromCanonicalConflict(
	kind semanticsflow.RegionBindingKind,
	regionID int,
) int {
	switch kind {
	case semanticsflow.RegionExact:
		return regionID
	case semanticsflow.RegionUnknown:
		return regionUnknown
	default:
		return regionNone
	}
}

func canonicalResourceIdentities(
	state *regionState,
	snap flowSnapshot,
) map[string]semanticsflow.ResourceIdentity {
	out := map[string]semanticsflow.ResourceIdentity{}
	for name, id := range snap.resourceVars {
		identity := semanticsflow.ResourceIdentity{
			ID:      id,
			Unknown: snap.unknownResources[id],
		}
		if state != nil {
			if index, ok := state.resourceParamIndex[id]; ok {
				identity.HasParam = true
				identity.ParamIndex = index
				identity.ParamPath = state.resourceParamPath[id]
			}
		}
		out[name] = identity
	}
	return out
}

func resourceVarsFromCanonical(
	identities map[string]semanticsflow.ResourceIdentity,
) map[string]int {
	out := make(map[string]int)
	for name, identity := range identities {
		if identity.ID != 0 {
			out[name] = identity.ID
		}
	}
	return out
}

func unknownResourcesFromCanonical(
	identities map[string]semanticsflow.ResourceIdentity,
) map[int]bool {
	out := make(map[int]bool)
	for _, identity := range identities {
		if identity.ID != 0 && identity.Unknown {
			out[identity.ID] = true
		}
	}
	return out
}

func restoreResourceProvenanceFromCanonical(
	state *regionState,
	identities map[string]semanticsflow.ResourceIdentity,
) {
	if state == nil {
		return
	}
	for _, identity := range identities {
		if identity.ID == 0 || !identity.HasParam {
			continue
		}
		state.resourceParamIndex[identity.ID] = identity.ParamIndex
		state.resourceParamPath[identity.ID] = identity.ParamPath
	}
}

func canonicalResourceAvailability(
	consumed map[int]frontend.Position,
) map[int]semanticsflow.Availability {
	out := map[int]semanticsflow.Availability{}
	for id, pos := range consumed {
		out[id] = semanticsflow.Availability{
			Kind: semanticsflow.AvailabilityConsumed,
			Pos:  pos,
		}
	}
	return out
}

func consumedResourcesFromCanonical(
	availability map[int]semanticsflow.Availability,
) map[int]frontend.Position {
	out := make(map[int]frontend.Position)
	for id, state := range availability {
		switch state.Kind {
		case semanticsflow.AvailabilityConsumed:
			out[id] = state.Pos
		case semanticsflow.AvailabilityMaybeConsumed:
			out[id] = state.Pos
		}
	}
	return out
}

func canonicalResourceFinalizations(
	finalized map[int]resourceFinalization,
) map[int]semanticsflow.ResourceFinalization {
	out := map[int]semanticsflow.ResourceFinalization{}
	for id, final := range finalized {
		kind := semanticsflow.FinalizationExact
		if final.maybe {
			kind = semanticsflow.FinalizationMaybe
		}
		out[id] = semanticsflow.ResourceFinalization{
			Kind:           kind,
			State:          final.state,
			Pos:            final.pos,
			MayBeAvailable: final.mayBeAvailable,
			States:         copyPositionMap(final.states),
		}
	}
	return out
}

func resourceFinalizationsFromCanonical(
	finalized map[int]semanticsflow.ResourceFinalization,
) map[int]resourceFinalization {
	out := make(map[int]resourceFinalization)
	for id, final := range finalized {
		if final.Kind == semanticsflow.FinalizationLive {
			continue
		}
		out[id] = resourceFinalization{
			state:          final.State,
			pos:            final.Pos,
			maybe:          final.Kind == semanticsflow.FinalizationMaybe,
			mayBeAvailable: final.MayBeAvailable,
			states:         copyPositionMap(final.States),
		}
	}
	return out
}

func copyPositionMap(src map[string]frontend.Position) map[string]frontend.Position {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]frontend.Position, len(src))
	for key, pos := range src {
		dst[key] = pos
	}
	return dst
}

func copyDeferCaptureFrames(
	src []map[string]frontend.Position,
) []map[string]frontend.Position {
	if len(src) == 0 {
		return nil
	}
	dst := make([]map[string]frontend.Position, len(src))
	for i := range src {
		dst[i] = copyDeferCaptureFrame(src[i])
	}
	return dst
}

func copyDeferCaptureFrame(
	src map[string]frontend.Position,
) map[string]frontend.Position {
	dst := make(map[string]frontend.Position, len(src))
	for key, pos := range src {
		dst[key] = pos
	}
	return dst
}

func pushLoopFlowFrame(state *regionState) {
	if state == nil {
		return
	}
	state.loopFlowFrames = append(state.loopFlowFrames, loopFlowFrame{})
}

func popLoopFlowFrame(state *regionState) loopFlowFrame {
	if state == nil || len(state.loopFlowFrames) == 0 {
		return loopFlowFrame{}
	}
	frame := state.loopFlowFrames[len(state.loopFlowFrames)-1]
	state.loopFlowFrames = state.loopFlowFrames[:len(state.loopFlowFrames)-1]
	return frame
}

func recordLoopFlowExit(
	state *regionState,
	label string,
	analysis *functionAnalysisState,
) {
	if state == nil || len(state.loopFlowFrames) == 0 {
		return
	}
	exit := loopFlowExit{
		label: label,
		vars:  copyRegionVars(state.regionVars),
		flow:  snapshotFlow(state),
	}
	if analysis != nil {
		exit.taint = analysis.copySecretTaint()
	}
	frame := &state.loopFlowFrames[len(state.loopFlowFrames)-1]
	if label == "break" {
		frame.breaks = append(frame.breaks, exit)
		return
	}
	frame.continues = append(frame.continues, exit)
}

func clearInactiveLocalFlowExits(state *regionState, exits []loopFlowExit) {
	if state == nil {
		return
	}
	for i := range exits {
		clearInactiveLocalFlowExit(state, &exits[i])
	}
}

func clearInactiveLocalFlowExit(state *regionState, exit *loopFlowExit) {
	if state == nil || exit == nil {
		return
	}
	trimInactiveDeferCaptureFrames(state, &exit.flow)
	for name := range state.localScopes {
		if state.localNameActive(name) {
			continue
		}
		clearLocalFlowSnapshotTree(name, exit.vars, &exit.flow)
	}
}

func trimInactiveDeferCaptureFrames(state *regionState, flow *flowSnapshot) {
	if state == nil || flow == nil {
		return
	}
	active := len(state.deferCaptureFrames)
	if len(flow.deferCaptureFrames) <= active {
		return
	}
	flow.deferCaptureFrames = copyDeferCaptureFrames(flow.deferCaptureFrames[:active])
}

func clearLocalFlowSnapshotTree(name string, vars map[string]int, flow *flowSnapshot) {
	if name == "" || flow == nil {
		return
	}
	for path := range vars {
		if scopedLocalPath(name, path) {
			delete(vars, path)
		}
	}
	for path := range flow.consumedVars {
		if scopedLocalPath(name, path) {
			delete(flow.consumedVars, path)
		}
	}
	for path := range flow.maybeConsumedVars {
		if scopedLocalPath(name, path) {
			delete(flow.maybeConsumedVars, path)
		}
	}
	for path := range flow.unknownVars {
		if scopedLocalPath(name, path) {
			delete(flow.unknownVars, path)
		}
	}
	for path := range flow.unknownConflicts {
		if scopedLocalPath(name, path) {
			delete(flow.unknownConflicts, path)
		}
	}
	for path, source := range flow.ownershipAliases {
		if scopedLocalPath(name, path) || scopedLocalPath(name, source) {
			delete(flow.ownershipAliases, path)
		}
	}
	for path, owner := range flow.borrowedPtrAliases {
		if scopedLocalPath(name, path) || scopedLocalPath(name, owner) {
			delete(flow.borrowedPtrAliases, path)
		}
	}
	for path, owner := range flow.ownedRegionSliceOwners {
		if scopedLocalPath(name, path) || scopedLocalPath(name, owner) {
			delete(flow.ownedRegionSliceOwners, path)
		}
	}
	for path := range flow.ownedAllocationSlices {
		if scopedLocalPath(name, path) {
			delete(flow.ownedAllocationSlices, path)
		}
	}
	removedResourceIDs := map[int]struct{}{}
	for path, id := range flow.resourceVars {
		if scopedLocalPath(name, path) {
			if id != 0 {
				removedResourceIDs[id] = struct{}{}
			}
			delete(flow.resourceVars, path)
		}
	}
	pruneFlowSnapshotResourceIDs(flow, removedResourceIDs)
}

func pruneFlowSnapshotResourceIDs(flow *flowSnapshot, ids map[int]struct{}) {
	if flow == nil || len(ids) == 0 {
		return
	}
	for id := range ids {
		if flowSnapshotResourceIDReferenced(flow, id) {
			continue
		}
		delete(flow.consumedResources, id)
		delete(flow.unknownResources, id)
		delete(flow.finalizedResources, id)
	}
}

func flowSnapshotResourceIDReferenced(flow *flowSnapshot, id int) bool {
	if flow == nil || id == 0 {
		return false
	}
	for _, resourceID := range flow.resourceVars {
		if resourceID == id {
			return true
		}
	}
	for _, owner := range flow.ownedRegionSliceOwners {
		if ownerID, ok := ownedRegionSliceResourceID(owner); ok && ownerID == id {
			return true
		}
	}
	return false
}

func mergeLoopFlowExits(
	state *regionState,
	analysis *functionAnalysisState,
	exits []loopFlowExit,
) {
	if len(exits) == 0 {
		return
	}
	mergedVars := copyRegionVars(exits[0].vars)
	mergedFlow := exits[0].flow
	mergedTaint := cloneBoolMap(exits[0].taint)
	labels := []string{exits[0].label}
	for _, exit := range exits[1:] {
		leftLabel := strings.Join(labels, "/")
		mergeControlFlowWithLabels(
			state,
			analysis,
			mergedVars,
			mergedFlow,
			mergedTaint,
			exit.vars,
			exit.flow,
			exit.taint,
			leftLabel,
			exit.label,
		)
		mergedVars = copyRegionVars(state.regionVars)
		mergedFlow = snapshotFlow(state)
		if analysis != nil {
			mergedTaint = analysis.copySecretTaint()
		}
		labels = append(labels, exit.label)
	}
	state.regionVars = mergedVars
	restoreFlow(state, mergedFlow)
	if analysis != nil {
		analysis.restoreSecretTaint(mergedTaint)
	}
}

func canonicalLoopFlowExits(
	state *regionState,
	exits []loopFlowExit,
) semanticsflow.FlowState {
	if len(exits) == 0 {
		return semanticsflow.FlowState{Reachable: false}
	}
	merged := canonicalFlowStateFromSnapshot(state, exits[0].vars, exits[0].flow)
	merged.SecretTaint = cloneBoolMap(exits[0].taint)
	if len(exits) == 1 {
		return labelSingleLoopExitAvailability(merged, exits[0].label)
	}
	labels := []string{exits[0].label}
	for _, exit := range exits[1:] {
		right := canonicalFlowStateFromSnapshot(state, exit.vars, exit.flow)
		right.SecretTaint = cloneBoolMap(exit.taint)
		merged = semanticsflow.JoinWithLabels(
			merged,
			right,
			strings.Join(labels, "/"),
			exit.label,
			flowJoinOptions(state),
		)
		labels = append(labels, exit.label)
	}
	return merged
}

func labelSingleLoopExitAvailability(
	state semanticsflow.FlowState,
	label string,
) semanticsflow.FlowState {
	if label == "" {
		return state
	}
	for name, availability := range state.Availability {
		if availability.Kind != semanticsflow.AvailabilityConsumed {
			continue
		}
		state.Availability[name] = semanticsflow.Availability{
			Kind:          semanticsflow.AvailabilityMaybeConsumed,
			Pos:           availability.Pos,
			LeftLabel:     "",
			LeftConsumed:  false,
			RightLabel:    label,
			RightConsumed: true,
			RightPos:      availability.Pos,
		}
	}
	return state
}

func mergeControlFlowWithLabels(
	state *regionState,
	analysis *functionAnalysisState,
	leftVars map[string]int,
	leftFlow flowSnapshot,
	leftTaint map[string]bool,
	rightVars map[string]int,
	rightFlow flowSnapshot,
	rightTaint map[string]bool,
	leftLabel string,
	rightLabel string,
) {
	switch {
	case !leftFlow.reachable && !rightFlow.reachable:
		state.regionVars = copyRegionVars(leftVars)
		restoreFlow(state, leftFlow)
		state.reachable = false
		analysis.restoreSecretTaint(mergeSecretTaintMaps(leftTaint, rightTaint))
	case !leftFlow.reachable:
		state.regionVars = copyRegionVars(rightVars)
		restoreFlow(state, rightFlow)
		analysis.restoreSecretTaint(rightTaint)
	case !rightFlow.reachable:
		state.regionVars = copyRegionVars(leftVars)
		restoreFlow(state, leftFlow)
		analysis.restoreSecretTaint(leftTaint)
	default:
		joined := semanticsflow.JoinWithLabels(
			canonicalFlowStateFromSnapshot(state, leftVars, leftFlow),
			canonicalFlowStateFromSnapshot(state, rightVars, rightFlow),
			leftLabel,
			rightLabel,
			flowJoinOptions(state),
		)
		restoreCanonicalFlowState(state, joined)
		analysis.restoreSecretTaint(mergeSecretTaintMaps(leftTaint, rightTaint))
		recordMergeConflicts(state, leftVars, rightVars, leftLabel, rightLabel)
	}
}

func mergeExpressionFlowWithLabels(
	state *regionState,
	leftVars map[string]int,
	leftFlow flowSnapshot,
	rightVars map[string]int,
	rightFlow flowSnapshot,
	leftLabel string,
	rightLabel string,
) (map[string]int, flowSnapshot) {
	joined := semanticsflow.JoinWithLabels(
		canonicalFlowStateFromSnapshot(state, leftVars, leftFlow),
		canonicalFlowStateFromSnapshot(state, rightVars, rightFlow),
		leftLabel,
		rightLabel,
		flowJoinOptions(state),
	)
	restoreCanonicalFlowState(state, joined)
	recordMergeConflicts(state, leftVars, rightVars, leftLabel, rightLabel)
	return copyRegionVars(state.regionVars), snapshotFlow(state)
}

type resourceSourceResult struct {
	name      string
	known     bool
	ambiguous bool
	unknown   bool
}

func bindResourceFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if !isResourceHandleType(typeName) {
		state.bindResource(name, "", false)
		return nil
	}
	if typeName == surfaceSurfaceTypeName {
		if owner, ok := surfaceConstructedHandleOwnerPathExpr(expr); ok {
			if _, exists := state.resourceID(owner); exists {
				state.bindResource(name, owner, true)
				return nil
			}
		}
	}
	source, err := resourceSourceForExpr(expr, funcs, module, imports, state)
	if err != nil {
		return err
	}
	if source.ambiguous {
		return ownershipDiagnosticf(
			expr.Pos(),
			"resource expression mixes resource provenance",
		)
	}
	if source.unknown {
		state.bindUnknownResource(name)
		return nil
	}
	sourceName := ""
	if source.known {
		sourceName = source.name
		if _, consumed := state.consumedAt(sourceName); consumed {
			state.bindTransferredResource(name, sourceName)
			return nil
		}
	}
	state.bindResource(name, sourceName, true)
	return nil
}

func bindResourceTreeFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || name == "" {
		return nil
	}
	if handled, err := bindIslandCollectionTakeV12(name, expr, state); handled {
		return err
	}
	state.clearResourceTree(name)
	if !typeContainsResourceHandle(typeName, types) {
		state.bindResource(name, "", false)
		return nil
	}
	if isResourceHandleType(typeName) {
		return bindResourceFromExpr(name, typeName, expr, funcs, module, imports, state)
	}
	if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(typeName, types, nil) {
		if value, ok := expr.(*frontend.FieldAccessExpr); ok && value.EnumType == typeName {
			info := types[typeName]
			if info != nil && info.Kind == TypeEnum {
				variant, found := info.CaseMap[value.Field]
				if found && variant.Ordinal == value.EnumOrdinal && len(variant.PayloadTypes) == 0 {
					// A checked payloadless case creates no resource provenance.
					return nil
				}
			}
		}
	}
	if info, ok := types[typeName]; ok && info.Kind == TypeOptional {
		if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(info.ElemType, types, nil) {
			if _, none := expr.(*frontend.NoneLitExpr); none {
				return nil
			}
			inject := false
			switch value := expr.(type) {
			case *frontend.StructLitExpr:
				inject = true // The checked optional coercion proved the payload type.
			case *frontend.CallExpr:
				resolved, err := resolveCheckedCallName(value.Name, funcs, module, imports, value.At)
				if err != nil {
					return err
				}
				inject = funcs[resolved].ReturnType == info.ElemType
				if !inject {
					enumType, _, found, err := resolveEnumCaseConstructorCall(
						value, types, module, imports)
					if err != nil {
						return err
					}
					inject = found && enumType == info.ElemType
				}
			}
			if inject {
				return bindResourceTreeFromExpr(resourceElementPath(name), info.ElemType,
					expr, funcs, types, module, imports, state)
			}
		}
		if sourcePrefix, ok := resourcePathForExpr(expr); ok &&
			resourceTreeHasPath(sourcePrefix, info.ElemType, types, state) {
			copyResourceTreeFromPath(
				resourceElementPath(name),
				sourcePrefix,
				info.ElemType,
				types,
				state,
			)
			return nil
		}
	}
	if sourcePrefix, ok := resourcePathForExpr(expr); ok {
		copyResourceTreeFromPath(name, sourcePrefix, typeName, types, state)
		return nil
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		return bindResourceTreeFromExpr(name, typeName, e.X, funcs, types, module, imports, state)
	case *frontend.AwaitExpr:
		return bindResourceTreeFromExpr(name, typeName, e.X, funcs, types, module, imports, state)
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			copyResourceTreeFromPath(name, e.ResultLocal, typeName, types, state)
			return nil
		}
	case *frontend.StructLitExpr:
		info, ok := types[typeName]
		if !ok || info.Kind != TypeStruct {
			markResourceTreeUnknown(name, typeName, types, state)
			return nil
		}
		byName := make(map[string]frontend.Expr, len(e.Fields))
		for _, field := range e.Fields {
			byName[field.Name] = field.Value
		}
		for _, field := range info.Fields {
			value := byName[field.Name]
			if value == nil {
				continue
			}
			if err := bindResourceTreeFromExpr(
				resourceFieldPath(name, field.Name),
				field.TypeName,
				value,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		}
		return nil
	case *frontend.CallExpr:
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct && e.Name == typeName {
			for i, field := range info.Fields {
				if i >= len(e.Args) {
					break
				}
				if err := bindResourceTreeFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					e.Args[i],
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		resolved, err := resolveCheckedCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			return err
		}
		if resolved == "core.recv_typed" || isFreshSystemReceiveResourceReturn(resolved) ||
			resolved == "core.memrt_allocator" || resolved == "core.allocate_raw" {
			bindFreshResourceTree(name, typeName, types, state)
			return nil
		}
		enumType, caseInfo, ok, err := resolveEnumCaseConstructorCall(e, types, module, imports)
		if err != nil {
			return err
		}
		if ok && enumType == typeName {
			for i, arg := range e.Args {
				if i >= len(caseInfo.PayloadTypes) {
					break
				}
				if err := bindResourceTreeFromExpr(
					resourceEnumPayloadPath(name, caseInfo.Ordinal, i),
					caseInfo.PayloadTypes[i],
					arg,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		sig, ok := funcs[resolved]
		if !ok {
			return nil
		}
		if handled, err := bindResourceTreeFromCallSummary(
			name,
			typeName,
			e,
			sig,
			funcs,
			types,
			module,
			imports,
			state,
		); handled || err != nil {
			return err
		}
	}
	markResourceTreeUnknown(name, typeName, types, state)
	return nil
}

func bindOwnedRegionSliceOwnerFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || name == "" {
		return nil
	}
	if index, ok := expr.(*frontend.IndexExpr); ok {
		if owner, _, elem, proved := borrowedManagedElement(index, locals, types, state); proved &&
			(typeName == elem || typeName == elem+"?") {
			state.clearOwnedRegionSliceOwnerTree(name)
			for _, leaf := range ownedRegionSliceLeafPaths(typeName, types, "", map[string]bool{}) {
				state.bindOwnedRegionSliceOwner(joinResourcePath(name, leaf), owner)
			}
			return nil
		}
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				e.ResultLocal,
				typeName,
				types,
				state,
			)
			return nil
		}
	case *frontend.CatchExpr:
		if e.ResultLocal != "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				e.ResultLocal,
				typeName,
				types,
				state,
			)
			return nil
		}
	case *frontend.TryExpr:
		return bindOwnedRegionSliceOwnerFromExpr(
			name,
			typeName,
			e.X,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	case *frontend.AwaitExpr:
		return bindOwnedRegionSliceOwnerFromExpr(
			name,
			typeName,
			e.X,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		handled, err := bindOwnedRegionSliceTreeFromCallSummary(
			name,
			typeName,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if handled || err != nil {
			return err
		}
		owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
			call,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if handled {
			if unknown || len(owners) > 1 {
				return ownershipDiagnosticf(
					call.At,
					("function-valued borrowed return has multiple possible " +
						"island owners; use a direct call with return provenance " +
						"or copy the result"),
				)
			}
			state.clearOwnedRegionSliceOwnerTree(name)
			if len(owners) == 1 {
				for _, leaf := range ownedRegionSliceLeafPaths(
					typeName,
					types,
					"",
					map[string]bool{},
				) {
					state.bindOwnedRegionSliceOwner(
						joinResourcePath(name, leaf),
						owners[0],
					)
				}
			}
			return nil
		}
	}
	info, ok := types[typeName]
	if !ok {
		state.clearOwnedRegionSliceOwnerTree(name)
		return nil
	}
	switch info.Kind {
	case TypeSlice:
		owner, err := ownedRegionSliceOwnerForBindingExpr(
			expr,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if owner == "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			return nil
		}
		state.bindOwnedRegionSliceOwner(name, owner)
		return nil
	case TypeStruct:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				sourcePrefix,
				typeName,
				types,
				state,
			)
			return nil
		}
		if lit, ok := expr.(*frontend.StructLitExpr); ok {
			byName := make(map[string]frontend.Expr, len(lit.Fields))
			for _, field := range lit.Fields {
				byName[field.Name] = field.Value
			}
			for _, field := range info.Fields {
				value := byName[field.Name]
				if value == nil {
					continue
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		if call, ok := expr.(*frontend.CallExpr); ok && call.Name == typeName {
			for i, field := range info.Fields {
				if i >= len(call.Args) {
					break
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					call.Args[i],
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
		}
	case TypeEnum:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				sourcePrefix,
				typeName,
				types,
				state,
			)
			return nil
		}
		call, ok := expr.(*frontend.CallExpr)
		if !ok {
			return nil
		}
		enumType, caseInfo, found, err := resolveEnumCaseConstructorCall(
			call,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if !found || enumType != typeName {
			return nil
		}
		for i, arg := range call.Args {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			if err := bindOwnedRegionSliceOwnerFromExpr(
				resourceEnumPayloadPath(name, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				arg,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		}
	case TypeOptional:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			sourceElem := resourceElementPath(sourcePrefix)
			_, nested := state.ownedRegionSliceOwners[sourceElem]
			for _, leaf := range regionLeafPaths(typeName, types, "") {
				if _, found := state.ownedRegionSliceOwners[joinResourcePath(sourcePrefix, leaf)]; found {
					nested = true
					break
				}
			}
			if nested {
				copyOwnedRegionSliceOwnerTreeFromPath(
					name,
					sourcePrefix,
					typeName,
					types,
					state,
				)
				return nil
			}
		}
		return bindOwnedRegionSliceOwnerFromExpr(
			resourceElementPath(name),
			info.ElemType,
			expr,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	default:
		state.clearOwnedRegionSliceOwnerTree(name)
	}
	return nil
}

func bindOwnedRegionSliceTreeFromCallSummary(
	dst string,
	typeName string,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (bool, error) {
	if call == nil || state == nil {
		return false, nil
	}
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		return false, nil
	}
	if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		return false, nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return false, nil
	}
	sig, ok := funcs[resolved]
	if !ok || sig.ReturnType != typeName || sig.ReturnOwnership != "borrow" {
		return false, nil
	}
	if len(sig.ReturnOwnerSummary) > 0 {
		state.clearOwnedRegionSliceOwnerTree(dst)
		leaves := make([]string, 0, len(sig.ReturnOwnerSummary))
		for leaf := range sig.ReturnOwnerSummary {
			leaves = append(leaves, leaf)
		}
		sort.Strings(leaves)
		for _, leaf := range leaves {
			owners := []string{}
			unknown := false
			for _, provenance := range sig.ReturnOwnerSummary[leaf] {
				switch provenance.ParamIndex {
				case SummaryParamNone:
					continue
				case SummaryParamUnknown:
					unknown = true
					continue
				}
				if provenance.ParamIndex < 0 ||
					provenance.ParamIndex >= len(call.Args) {
					unknown = true
					continue
				}
				arg := call.Args[provenance.ParamIndex]
				owner := ""
				if provenance.ParamPath != "" {
					if path, ok := resourcePathForExpr(arg); ok {
						owner, _ = state.ownedRegionSliceOwner(
							joinResourcePath(path, provenance.ParamPath),
						)
					}
				} else {
					owner = ownedRegionSliceOwnerForExprWithCalls(
						arg,
						state,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					)
				}
				if owner == "" &&
					provenance.ParamIndex < len(sig.ParamTypes) &&
					resourceSummaryPathNamesHandle(
						sig.ParamTypes[provenance.ParamIndex],
						provenance.ParamPath,
						types,
					) {
					if path, ok := resourcePathForExpr(arg); ok {
						owner = joinResourcePath(path, provenance.ParamPath)
					}
				}
				if owner == "" {
					continue
				}
				duplicate := false
				for _, existing := range owners {
					if state.resourcePathsAlias(existing, owner) {
						duplicate = true
						break
					}
				}
				if !duplicate {
					owners = append(owners, owner)
				}
			}
			owner := ""
			if unknown || len(owners) > 1 {
				owner = semanticsflow.AmbiguousOwnedRegionSliceOwner
			} else if len(owners) == 1 {
				owner = owners[0]
			}
			if owner != "" {
				state.bindOwnedRegionSliceOwner(joinResourcePath(dst, leaf), owner)
			}
		}
		return true, nil
	}
	summary := make(ReturnRegionSummary, len(sig.ReturnRegionSummary)+1)
	for leaf, paramIndex := range sig.ReturnRegionSummary {
		summary[leaf] = paramIndex
	}
	if len(summary) == 0 && sig.ReturnRegionParam >= 0 {
		summary[""] = sig.ReturnRegionParam
	}
	if len(summary) == 0 {
		return false, nil
	}
	state.clearOwnedRegionSliceOwnerTree(dst)
	leaves := make([]string, 0, len(summary))
	for leaf := range summary {
		leaves = append(leaves, leaf)
	}
	sort.Strings(leaves)
	for _, leaf := range leaves {
		paramIndex := summary[leaf]
		if paramIndex < 0 || paramIndex >= len(call.Args) {
			continue
		}
		owner := ownedRegionSliceOwnerForExprWithCalls(
			call.Args[paramIndex],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if owner == "" && paramIndex < len(sig.ParamTypes) {
			owner = aggregateOwnedRegionSliceOwnerForExpr(
				call.Args[paramIndex],
				sig.ParamTypes[paramIndex],
				types,
				state,
			)
		}
		if owner != "" {
			dstLeaves := []string{leaf}
			if leaf == "" {
				dstLeaves = regionLeafPaths(typeName, types, "")
				if len(dstLeaves) == 0 {
					dstLeaves = []string{""}
				}
			}
			for _, dstLeaf := range dstLeaves {
				state.bindOwnedRegionSliceOwner(joinResourcePath(dst, dstLeaf), owner)
			}
		}
	}
	return true, nil
}

func resourceSummaryPathNamesHandle(
	typeName string,
	path string,
	types map[string]*TypeInfo,
) bool {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		if leaf == path {
			return true
		}
	}
	return false
}
