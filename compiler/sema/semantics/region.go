package semantics

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	semanticsflow "tetra_language/compiler/sema/semantics/flow"
	semanticsregions "tetra_language/compiler/sema/semantics/regions"
)

const (
	regionNone                = semanticsregions.None
	regionUnknown             = semanticsregions.Unknown
	regionParamStart          = semanticsregions.ParamStart
	regionExplicitBorrowStart = semanticsregions.ExplicitBorrowStart
)

type branchScopeInfo struct {
	thenID int
	elseID int
}

type resourceFinalization struct {
	state          string
	pos            frontend.Position
	maybe          bool
	mayBeAvailable bool
	states         map[string]frontend.Position
}

type deferredDropReservation struct {
	ownerPath string
	pos       frontend.Position
}

type ownershipJoinConflict struct {
	leftLabel     string
	leftConsumed  bool
	leftPos       frontend.Position
	rightLabel    string
	rightConsumed bool
	rightPos      frontend.Position
}

type scopeInfo struct {
	nominalOptionalRootV4 *frontend.LetStmt
	returnType            string
	throwType             string

	localScopes     map[string]int
	localScopeSets  map[string]map[int]struct{}
	islandScopes    map[string]int
	ifScopes        map[*frontend.IfStmt]branchScopeInfo
	ifLetScopes     map[*frontend.IfLetStmt]branchScopeInfo
	whileScopes     map[*frontend.WhileStmt]int
	forScopes       map[*frontend.ForRangeStmt]int
	matchCaseScopes map[*frontend.MatchStmt][]int
	matchExprScopes map[*frontend.MatchExpr][]int
	catchExprScopes map[*frontend.CatchExpr][]int
	unsafeScopes    map[*frontend.UnsafeStmt]int
	deferScopes     map[*frontend.DeferStmt]int
	scopeStack      []int
	nextScopeID     int
}

func newScopeInfo() *scopeInfo {
	return &scopeInfo{
		localScopes:     make(map[string]int),
		localScopeSets:  make(map[string]map[int]struct{}),
		islandScopes:    make(map[string]int),
		ifScopes:        make(map[*frontend.IfStmt]branchScopeInfo),
		ifLetScopes:     make(map[*frontend.IfLetStmt]branchScopeInfo),
		whileScopes:     make(map[*frontend.WhileStmt]int),
		forScopes:       make(map[*frontend.ForRangeStmt]int),
		matchCaseScopes: make(map[*frontend.MatchStmt][]int),
		matchExprScopes: make(map[*frontend.MatchExpr][]int),
		catchExprScopes: make(map[*frontend.CatchExpr][]int),
		unsafeScopes:    make(map[*frontend.UnsafeStmt]int),
		deferScopes:     make(map[*frontend.DeferStmt]int),
	}
}

func (s *scopeInfo) currentScopeID() int {
	if len(s.scopeStack) == 0 {
		return regionNone
	}
	return s.scopeStack[len(s.scopeStack)-1]
}

func (s *scopeInfo) enterScope() int {
	id := s.nextScopeID
	s.nextScopeID++
	s.scopeStack = append(s.scopeStack, id)
	return id
}

func (s *scopeInfo) exitScope() {
	if len(s.scopeStack) == 0 {
		return
	}
	s.scopeStack = s.scopeStack[:len(s.scopeStack)-1]
}

type regionState struct {
	globalOwnedFrameV10 *globalOwnedFrameV10

	nominalOptionalRootV4 *frontend.LetStmt

	heapEnumFrameFactsV10c                  *heapEnumFrameFactsV10c
	instantiatedEnumCollectionSingletonsV12 map[string]*instantiatedEnumCollectionSingletonV12

	canonicalAggregateReleaseV1 bool
	inoutReleaseParams          []frontend.ParamDecl
	inoutReleaseExits           map[int]ReturnResourceSummary
	inoutReleaseWrites          map[int]ReturnResourceSummary
	localScopes                 map[string]int
	localScopeSets              map[string]map[int]struct{}
	islandScopes                map[string]int
	ifScopes                    map[*frontend.IfStmt]branchScopeInfo
	ifLetScopes                 map[*frontend.IfLetStmt]branchScopeInfo
	whileScopes                 map[*frontend.WhileStmt]int
	forScopes                   map[*frontend.ForRangeStmt]int
	matchCaseScopes             map[*frontend.MatchStmt][]int
	matchExprScopes             map[*frontend.MatchExpr][]int
	catchExprScopes             map[*frontend.CatchExpr][]int
	unsafeScopes                map[*frontend.UnsafeStmt]int
	deferScopes                 map[*frontend.DeferStmt]int
	islandNameByID              map[int]string
	regionVars                  map[string]int
	exprRegionTrees             map[frontend.Expr]map[string]int
	paramRegionIndex            map[int]int
	resourceParamIndex          map[int]int
	resourceParamPath           map[int]string
	borrowedParamRegion         map[int]string
	managedElementLoanRegions   map[int]bool
	managedElementBinding       frontend.Expr
	awaitInvalidatedBorrow      map[int]frontend.Position
	awaitInvalidatedPath        map[string]frontend.Position
	nextExplicitBorrow          int
	paramNames                  []string
	paramOwnership              []string
	unknownVars                 map[string]bool
	unknownConflicts            map[string]regionConflict
	reachable                   bool
	consumedVars                map[string]frontend.Position
	maybeConsumedVars           map[string]ownershipJoinConflict
	ownershipAliases            map[string]string
	borrowedPtrAliases          map[string]string
	ownedRegionSliceOwners      map[string]string
	ownedAllocationSlices       map[string]bool
	consumedResources           map[int]frontend.Position
	resourceVars                map[string]int
	unknownResources            map[int]bool
	finalizedResources          map[int]resourceFinalization
	pendingDeferredDrops        map[int]deferredDropReservation
	nextResourceID              int
	deferCaptureFrames          []map[string]frontend.Position
	deferredDropFrames          []map[int]deferredDropReservation
	activeScopes                []int
	activeIndex                 map[int]int
	unsafeDepth                 int
	loopDepth                   int
	loopFlowFrames              []loopFlowFrame
	throwType                   string
	allowThrowDepth             int
	allowThrowCall              *frontend.CallExpr
	allowCatchDepth             int
	allowCatchCall              *frontend.CallExpr
	async                       bool
	allowAwaitDepth             int
	allowAwaitCall              *frontend.CallExpr
	allowFutureStartCall        *frontend.CallExpr
	returnRegion                int
	returnRegionSet             bool
	returnRegionSummary         ReturnRegionSummary
	returnOwnerSummary          ReturnResourceSummary
	ownedSliceReturnSet         bool
	ownedSliceReturn            bool
	returnResourceParam         int
	returnResourcePath          string
	returnResourceSummary       ReturnResourceSummary
	returnResourceSet           bool
	returnResourceUnknown       bool
	throwResourceSummary        ReturnResourceSummary
	actorStateFields            map[string]ActorStateField

	ownedSliceAlternativeReturnV12 *ownedSliceAlternativeReturnV12
	ownedStringRecursionV16        *ownedStringRecursionV16
	ownedStringMatchLetV16         bool
	stringConcatExprsV12           map[*frontend.BinaryExpr]bool
	islandCollectionStoresV12      map[*frontend.AssignStmt]bool
	islandCollectionTakesV12       map[*frontend.IndexExpr]bool
	islandCollectionStoreValuesV12 map[*frontend.AssignStmt]frontend.Expr
	islandCollectionSlotSourcesV12 map[string]string
	islandCollectionSlotLeavesV12  map[string]string

	// aggregateDropOwners records, for a drop written against a whole
	// aggregate, the locals that own the allocations its owned fields took.
	// The alias chain that answers this is checker state, and the frontend AST
	// is a frozen wire contract, so the answer travels to lowering on the
	// checked function instead of on the statement.
	aggregateDropOwners map[*frontend.DropStmt][]string
	futureWaitTypes     map[*frontend.AwaitExpr]string
	// collectionTakeExprs records indexed reads that move owned element
	// authority out of a canonical collection. The frontend AST is a pinned
	// wire contract, so this checked fact stays beside the normal region state.
	collectionTakeExprs          map[*frontend.IndexExpr]bool
	nestedConsumedLengthExprsV12 map[*frontend.FieldAccessExpr]bool
	// aggregateRetiredSourcesV1 records the source expressions an aggregate
	// field or payload retired while its constructor was checked. The move
	// already proved the whole source available, so the later whole-value
	// check of the same statement must not read the retirement as a use.
	aggregateRetiredSourcesV1 map[frontend.Expr]bool
	// aggregateCollectionBirthCallsV1 records the core.collection_new calls
	// that fill a direct field of the struct literal declaring a local, and
	// aggregateCollectionBirthPathsV1 the field paths that own those
	// collections ("bag.items"). See aggregate_collection_birth_v1.go.
	aggregateCollectionBirthCallsV1 map[*frontend.CallExpr]bool
	aggregateCollectionBirthPathsV1 map[string]bool
	futureBackingLocals             map[string]*frontend.LetStmt

	// The field lent to the last call of a proved carrier writeback frame.
	managedBackingInoutPath  string
	managedBackingDirectory  string
	managedBackingScopedRead bool
	// The exact tail slot left vacant after this frame shortens the prefix.
	managedBackingTake *frontend.IndexExpr
	// The exact call that initializes the struct local currently being checked.
	managedBackingResultCall *frontend.CallExpr
	// explicitMemoryRuntimeV2 is CheckOptions.ExplicitMemoryRuntimeV2 on the
	// canonical lane. The aggregate collection rules (source retirement, the
	// frame boundary, the borrowed return source and the defer replay) apply
	// only with it, so the default lane's auto memory-runtime route keeps its
	// behavior.
	explicitMemoryRuntimeV2 bool
	sumPayloadMovesV3       *sumPayloadMoveFactsV3
	payloadViewsV4          *payloadViewProofV4

	consumeArgTemporariesV2 map[frontend.Expr]ConsumeArgTemporaryV2
	borrowArgFactsV2        *borrowArgFactsV2

	islandBorrowedAggregateV10 bool
}

// recordAggregateDropOwners remembers the owners a whole aggregate drop closes.
// Lowering reads them from the checked function, which is where the resolution
// lands once checking is done.
func (s *regionState) recordAggregateDropOwners(
	stmt *frontend.DropStmt,
	owners []string,
) {
	// A non-nil empty list records a drop of an enum or optional that holds
	// no live leaf: the root is consumed and nothing is released.
	if s == nil || stmt == nil || owners == nil {
		return
	}
	if s.aggregateDropOwners == nil {
		s.aggregateDropOwners = map[*frontend.DropStmt][]string{}
	}
	s.aggregateDropOwners[stmt] = owners
}

func (s *regionState) recordOwnedAllocationSliceReturn(owned bool) bool {
	if s == nil {
		return false
	}
	if !s.ownedSliceReturnSet {
		s.ownedSliceReturnSet = true
		s.ownedSliceReturn = owned
		return false
	}
	return s.ownedSliceReturn != owned
}

func newRegionState(scopes *scopeInfo) *regionState {
	var nominalOptionalRoot *frontend.LetStmt
	localScopes := make(map[string]int)
	localScopeSets := make(map[string]map[int]struct{})
	islandScopes := make(map[string]int)
	var ifScopes map[*frontend.IfStmt]branchScopeInfo
	var ifLetScopes map[*frontend.IfLetStmt]branchScopeInfo
	var whileScopes map[*frontend.WhileStmt]int
	var forScopes map[*frontend.ForRangeStmt]int
	var matchCaseScopes map[*frontend.MatchStmt][]int
	var matchExprScopes map[*frontend.MatchExpr][]int
	var catchExprScopes map[*frontend.CatchExpr][]int
	var unsafeScopes map[*frontend.UnsafeStmt]int
	var deferScopes map[*frontend.DeferStmt]int
	if scopes != nil {
		nominalOptionalRoot = scopes.nominalOptionalRootV4
		localScopes = scopes.localScopes
		localScopeSets = scopes.localScopeSets
		islandScopes = scopes.islandScopes
		ifScopes = scopes.ifScopes
		ifLetScopes = scopes.ifLetScopes
		whileScopes = scopes.whileScopes
		forScopes = scopes.forScopes
		matchCaseScopes = scopes.matchCaseScopes
		matchExprScopes = scopes.matchExprScopes
		catchExprScopes = scopes.catchExprScopes
		unsafeScopes = scopes.unsafeScopes
		deferScopes = scopes.deferScopes
	}
	islandNameByID := make(map[int]string, len(islandScopes))
	for name, id := range islandScopes {
		islandNameByID[id] = name
	}
	return &regionState{
		futureWaitTypes:                make(map[*frontend.AwaitExpr]string),
		nominalOptionalRootV4:          nominalOptionalRoot,
		localScopes:                    localScopes,
		localScopeSets:                 localScopeSets,
		islandScopes:                   islandScopes,
		ifScopes:                       ifScopes,
		ifLetScopes:                    ifLetScopes,
		whileScopes:                    whileScopes,
		forScopes:                      forScopes,
		matchCaseScopes:                matchCaseScopes,
		matchExprScopes:                matchExprScopes,
		catchExprScopes:                catchExprScopes,
		unsafeScopes:                   unsafeScopes,
		deferScopes:                    deferScopes,
		islandNameByID:                 islandNameByID,
		regionVars:                     make(map[string]int),
		exprRegionTrees:                make(map[frontend.Expr]map[string]int),
		paramRegionIndex:               make(map[int]int),
		resourceParamIndex:             make(map[int]int),
		resourceParamPath:              make(map[int]string),
		borrowedParamRegion:            make(map[int]string),
		awaitInvalidatedBorrow:         make(map[int]frontend.Position),
		awaitInvalidatedPath:           make(map[string]frontend.Position),
		nextExplicitBorrow:             regionExplicitBorrowStart,
		unknownConflicts:               make(map[string]regionConflict),
		unknownVars:                    make(map[string]bool),
		reachable:                      true,
		consumedVars:                   make(map[string]frontend.Position),
		maybeConsumedVars:              make(map[string]ownershipJoinConflict),
		ownershipAliases:               make(map[string]string),
		borrowedPtrAliases:             make(map[string]string),
		ownedRegionSliceOwners:         make(map[string]string),
		ownedAllocationSlices:          make(map[string]bool),
		collectionTakeExprs:            make(map[*frontend.IndexExpr]bool),
		nestedConsumedLengthExprsV12:   make(map[*frontend.FieldAccessExpr]bool),
		islandCollectionStoresV12:      make(map[*frontend.AssignStmt]bool),
		islandCollectionTakesV12:       make(map[*frontend.IndexExpr]bool),
		islandCollectionStoreValuesV12: make(map[*frontend.AssignStmt]frontend.Expr),
		islandCollectionSlotSourcesV12: make(map[string]string),
		islandCollectionSlotLeavesV12:  make(map[string]string),
		consumedResources:              make(map[int]frontend.Position),
		resourceVars:                   make(map[string]int),
		unknownResources:               make(map[int]bool),
		finalizedResources:             make(map[int]resourceFinalization),
		pendingDeferredDrops:           make(map[int]deferredDropReservation),
		nextResourceID:                 1,
		activeIndex:                    make(map[int]int),
	}
}

func (s *regionState) markConsumed(name string, pos frontend.Position) {
	if s == nil || name == "" {
		return
	}
	s.markConsumedDirect(name, pos)
	if source, ok := s.ownershipAliasSource(name); ok {
		s.markConsumedDirect(source, pos)
	}
}

func (s *regionState) markConsumedDirect(name string, pos frontend.Position) {
	if s == nil || name == "" {
		return
	}
	if id, ok := s.resourceID(name); ok {
		s.consumedResources[id] = pos
		return
	}
	delete(s.maybeConsumedVars, name)
	s.consumedVars[name] = pos
}

func (s *regionState) clearConsumed(name string) {
	if s == nil || name == "" {
		return
	}
	delete(s.consumedVars, name)
	delete(s.maybeConsumedVars, name)
	if source, ok := s.ownershipAliasSource(name); ok {
		delete(s.consumedVars, source)
		delete(s.maybeConsumedVars, source)
	}
}

func (s *regionState) clearConsumedTree(name string) {
	if s == nil || name == "" {
		return
	}
	s.clearConsumedTreeDirect(name)
}

func (s *regionState) clearConsumedTreeDirect(name string) {
	if s == nil || name == "" {
		return
	}
	queryName := name
	if source, ok := s.ownershipAliasSource(name); ok {
		queryName = source
	}
	for path := range s.consumedVars {
		target := path
		if source, ok := s.ownershipAliasSource(path); ok {
			target = source
		}
		if target == queryName || ownershipPathPrefix(queryName, target) {
			delete(s.consumedVars, path)
		}
	}
	for path := range s.maybeConsumedVars {
		target := path
		if source, ok := s.ownershipAliasSource(path); ok {
			target = source
		}
		if target == queryName || ownershipPathPrefix(queryName, target) {
			delete(s.maybeConsumedVars, path)
		}
	}
}

func (s *regionState) checkAssignableOwnershipPath(
	path string,
	pos frontend.Position,
) error {
	if s == nil || path == "" {
		return nil
	}
	parent := parentOwnershipPath(path)
	if parent == "" {
		return nil
	}
	return s.checkNotConsumed(parent, pos)
}

func (s *regionState) bindOwnershipAlias(name string, source string) {
	if s == nil || name == "" {
		return
	}
	if source == "" || source == name {
		delete(s.ownershipAliases, name)
		return
	}
	s.ownershipAliases[name] = source
}

func (s *regionState) bindBorrowedPtrAlias(name string, owner string) {
	if s == nil || name == "" {
		return
	}
	if owner == "" || owner == name {
		s.clearBorrowedPtrAliasTree(name)
		return
	}
	s.borrowedPtrAliases[name] = owner
}

func (s *regionState) clearBorrowedPtrAliasTree(name string) {
	if s == nil || name == "" {
		return
	}
	for path := range s.borrowedPtrAliases {
		if path == name || ownershipPathPrefix(name, path) {
			delete(s.borrowedPtrAliases, path)
		}
	}
}

func (s *regionState) bindOwnedRegionSliceOwner(name string, owner string) {
	if s == nil || name == "" {
		return
	}
	if owner == "" || owner == name {
		s.clearOwnedRegionSliceOwnerTree(name)
		return
	}
	owner = s.stableOwnedRegionSliceOwner(owner)
	s.ownedRegionSliceOwners[name] = owner
}

func (s *regionState) stableOwnedRegionSliceOwner(owner string) string {
	if owner == "" || owner == semanticsflow.AmbiguousOwnedRegionSliceOwner {
		return owner
	}
	if _, ok := ownedRegionSliceResourceID(owner); ok {
		return owner
	}
	if id, ok := s.resourceID(owner); ok {
		return ownedRegionSliceResourceToken(id)
	}
	return owner
}

func ownedRegionSliceResourceToken(id int) string {
	return fmt.Sprintf("%s%d", ownedRegionSliceResourceTokenPrefix, id)
}

func ownedRegionSliceResourceID(owner string) (int, bool) {
	if !strings.HasPrefix(owner, ownedRegionSliceResourceTokenPrefix) {
		return 0, false
	}
	var id int
	if _, err := fmt.Sscanf(
		strings.TrimPrefix(owner, ownedRegionSliceResourceTokenPrefix),
		"%d",
		&id,
	); err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

func ownedRegionSliceParamToken(index int, path string) string {
	return fmt.Sprintf("%s%d:%s", ownedRegionSliceParamTokenPrefix, index, path)
}

func ownedRegionSliceParamSource(owner string) (int, string, bool) {
	if !strings.HasPrefix(owner, ownedRegionSliceParamTokenPrefix) {
		return 0, "", false
	}
	value := strings.TrimPrefix(owner, ownedRegionSliceParamTokenPrefix)
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 {
		return 0, "", false
	}
	var index int
	if _, err := fmt.Sscanf(parts[0], "%d", &index); err != nil || index < 0 {
		return 0, "", false
	}
	return index, parts[1], true
}

func (s *regionState) ownedRegionSliceOwnerParamSource(
	owner string,
) (int, string, bool) {
	if index, path, ok := ownedRegionSliceParamSource(owner); ok {
		return index, path, true
	}
	resourceID, ok := ownedRegionSliceResourceID(owner)
	if !ok || s == nil {
		return 0, "", false
	}
	index, ok := s.resourceParamIndex[resourceID]
	if !ok || index < 0 {
		return 0, "", false
	}
	return index, s.resourceParamPath[resourceID], true
}

func (s *regionState) clearOwnedRegionSliceOwnerTree(name string) {
	if s == nil || name == "" {
		return
	}
	for path := range s.ownedRegionSliceOwners {
		if path == name || ownershipPathPrefix(name, path) {
			delete(s.ownedRegionSliceOwners, path)
		}
	}
}

func (s *regionState) ownedRegionSliceOwner(path string) (string, bool) {
	if s == nil || path == "" {
		return "", false
	}
	if source, ok := s.ownershipAliasSource(path); ok {
		path = source
	}
	for probe := path; probe != ""; probe = ownershipPathParent(probe) {
		owner, ok := s.ownedRegionSliceOwners[probe]
		if !ok || owner == "" {
			continue
		}
		if owner == semanticsflow.AmbiguousOwnedRegionSliceOwner {
			return owner, true
		}
		if _, stable := ownedRegionSliceResourceID(owner); stable {
			return owner, true
		}
		if probe == path {
			return owner, true
		}
		return owner + path[len(probe):], true
	}
	return "", false
}

func (s *regionState) markOwnedRegionSlicesConsumedByOwner(
	owner string,
	pos frontend.Position,
) {
	if s == nil || owner == "" {
		return
	}
	stableOwner := s.stableOwnedRegionSliceOwner(owner)
	for path, pathOwner := range s.ownedRegionSliceOwners {
		if pathOwner == semanticsflow.AmbiguousOwnedRegionSliceOwner ||
			pathOwner == stableOwner ||
			s.resourcePathsAlias(owner, pathOwner) {
			s.markConsumedDirect(path, pos)
		}
	}
}

func (s *regionState) markBorrowedSliceViewsConsumedByOwner(
	owner string,
	pos frontend.Position,
) {
	if s == nil || owner == "" {
		return
	}
	for path, regionID := range s.regionVars {
		borrowedOwner, borrowed := s.borrowedParamOwner(regionID)
		if !borrowed || borrowedOwner == "" {
			continue
		}
		if source, ok := s.ownershipAliasSource(borrowedOwner); ok {
			borrowedOwner = source
		}
		if !ownershipAccessPathsAlias(owner, borrowedOwner) &&
			!s.resourcePathsAlias(owner, borrowedOwner) {
			continue
		}
		s.markConsumedDirect(path, pos)
	}
}

func (s *regionState) liveOwnedRegionSliceForOwner(owner string) (string, bool) {
	if s == nil || owner == "" {
		return "", false
	}
	stableOwner := s.stableOwnedRegionSliceOwner(owner)
	paths := make([]string, 0, len(s.ownedRegionSliceOwners))
	for path := range s.ownedRegionSliceOwners {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		pathOwner := s.ownedRegionSliceOwners[path]
		if pathOwner == "" {
			continue
		}
		if pathOwner != semanticsflow.AmbiguousOwnedRegionSliceOwner &&
			pathOwner != stableOwner &&
			!s.resourcePathsAlias(owner, pathOwner) {
			continue
		}
		if _, _, _, _, consumed := s.consumedPath(path); consumed {
			continue
		}
		return path, true
	}
	return "", false
}

func (s *regionState) resourcePathsAlias(left string, right string) bool {
	if s == nil || left == "" || right == "" {
		return false
	}
	leftStable := s.stableOwnedRegionSliceOwner(left)
	rightStable := s.stableOwnedRegionSliceOwner(right)
	if _, ok := ownedRegionSliceResourceID(leftStable); ok {
		return leftStable == rightStable
	}
	if _, ok := ownedRegionSliceResourceID(rightStable); ok {
		return leftStable == rightStable
	}
	if strings.HasPrefix(leftStable, ownedRegionSliceParamTokenPrefix) ||
		strings.HasPrefix(rightStable, ownedRegionSliceParamTokenPrefix) {
		return leftStable == rightStable
	}
	left = s.canonicalResourcePath(left)
	right = s.canonicalResourcePath(right)
	if left == right {
		return true
	}
	leftID, leftOK := s.resourceID(left)
	rightID, rightOK := s.resourceID(right)
	return leftOK && rightOK && leftID == rightID
}

func (s *regionState) canonicalResourcePath(path string) string {
	if source, ok := s.ownershipAliasSource(path); ok && source != "" {
		return source
	}
	return path
}

func (s *regionState) borrowedPtrAliasOwner(name string) (string, bool) {
	if s == nil || name == "" {
		return "", false
	}
	owner, ok := s.borrowedPtrAliases[name]
	return owner, ok && owner != ""
}

func (s *regionState) borrowedPtrAliasOwnerInTree(name string) (string, bool) {
	if s == nil || name == "" {
		return "", false
	}
	if owner, ok := s.borrowedPtrAliasOwner(name); ok {
		return owner, true
	}
	paths := make([]string, 0, len(s.borrowedPtrAliases))
	for path := range s.borrowedPtrAliases {
		if ownershipPathPrefix(name, path) {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		if owner := s.borrowedPtrAliases[path]; owner != "" {
			return owner, true
		}
	}
	return "", false
}

func (s *regionState) checkNotConsumed(name string, pos frontend.Position) error {
	if s == nil || name == "" {
		return nil
	}
	if err := s.checkIslandReplacementViewUseV2(name, pos); err != nil {
		return err
	}
	if final, ok := s.resourceFinalization(name); ok &&
		!resourceFinalizationAllows(final, "closed") {
		return s.resourceFinalizationError(name, final, pos)
	}
	if consumedName, consumedAt, conflict, maybe, ok := s.consumedPath(name); ok {
		reportName := ownershipDiagnosticPath(name, consumedName)
		if s.canonicalAggregateReleaseV1 &&
			(s.ownedAllocationSlices[name] || s.ownedAllocationSlices[consumedName]) {
			return ownershipDiagnosticf(
				pos, "owned allocation '%s' is used after release "+
					"(cannot use consumed value '%s'; consumed at %s)",
				reportName, reportName, frontend.FormatPos(consumedAt),
			)
		}
		if maybe {
			return ownershipDiagnosticf(
				pos,
				("cannot use consumed value '%s': value '%s' may have been " +
					"consumed after ownership join (%s: %s, %s: %s)"),
				reportName,
				reportName,
				conflict.leftLabel,
				formatOwnershipJoinState(conflict.leftConsumed, conflict.leftPos),
				conflict.rightLabel,
				formatOwnershipJoinState(conflict.rightConsumed, conflict.rightPos),
			)
		}
		return ownershipDiagnosticf(
			pos,
			"cannot use consumed value '%s' (consumed at %s)",
			reportName,
			frontend.FormatPos(consumedAt),
		)
	}
	if source, ok := s.ownershipAliasSource(name); ok {
		if consumedName, consumedAt, conflict, maybe, ok := s.consumedPath(source); ok {
			reportName := ownershipDiagnosticPath(name, consumedName)
			if maybe {
				return ownershipDiagnosticf(
					pos,
					("cannot use consumed value '%s': value '%s' may have been " +
						"consumed after ownership join (%s: %s, %s: %s)"),
					reportName,
					reportName,
					conflict.leftLabel,
					formatOwnershipJoinState(conflict.leftConsumed, conflict.leftPos),
					conflict.rightLabel,
					formatOwnershipJoinState(conflict.rightConsumed, conflict.rightPos),
				)
			}
			return ownershipDiagnosticf(
				pos,
				"cannot use consumed value '%s' (consumed at %s)",
				reportName,
				frontend.FormatPos(consumedAt),
			)
		}
	}
	return nil
}

func (s *regionState) checkNoConsumedDescendants(
	name string,
	pos frontend.Position,
) error {
	if s == nil || name == "" {
		return nil
	}
	for _, consumedName := range s.sortedConsumedDescendantPaths(name, false) {
		consumedAt := s.consumedVars[consumedName]
		reportName := s.reportedOwnershipPath(consumedName)
		if conflict, maybe := s.maybeConsumedVars[consumedName]; maybe {
			return ownershipDiagnosticf(
				pos,
				("cannot use consumed value '%s': value '%s' may have been " +
					"consumed after ownership join (%s: %s, %s: %s)"),
				reportName,
				reportName,
				conflict.leftLabel,
				formatOwnershipJoinState(conflict.leftConsumed, conflict.leftPos),
				conflict.rightLabel,
				formatOwnershipJoinState(conflict.rightConsumed, conflict.rightPos),
			)
		}
		if conflict, maybe := s.maybeConsumedVars[reportName]; maybe {
			return ownershipDiagnosticf(
				pos,
				("cannot use consumed value '%s': value '%s' may have been " +
					"consumed after ownership join (%s: %s, %s: %s)"),
				reportName,
				reportName,
				conflict.leftLabel,
				formatOwnershipJoinState(conflict.leftConsumed, conflict.leftPos),
				conflict.rightLabel,
				formatOwnershipJoinState(conflict.rightConsumed, conflict.rightPos),
			)
		}
		return ownershipDiagnosticf(
			pos,
			"cannot use consumed value '%s' (consumed at %s)",
			reportName,
			frontend.FormatPos(consumedAt),
		)
	}
	return nil
}

func (s *regionState) checkNoConsumedProperDescendants(
	name string,
	pos frontend.Position,
) error {
	if s == nil || name == "" {
		return nil
	}
	for _, consumedName := range s.sortedConsumedDescendantPaths(name, true) {
		consumedAt := s.consumedVars[consumedName]
		reportName := s.reportedOwnershipPath(consumedName)
		if conflict, maybe := s.maybeConsumedVars[consumedName]; maybe {
			return ownershipDiagnosticf(
				pos,
				("cannot use consumed value '%s': value '%s' may have been " +
					"consumed after ownership join (%s: %s, %s: %s)"),
				reportName,
				reportName,
				conflict.leftLabel,
				formatOwnershipJoinState(conflict.leftConsumed, conflict.leftPos),
				conflict.rightLabel,
				formatOwnershipJoinState(conflict.rightConsumed, conflict.rightPos),
			)
		}
		if conflict, maybe := s.maybeConsumedVars[reportName]; maybe {
			return ownershipDiagnosticf(
				pos,
				("cannot use consumed value '%s': value '%s' may have been " +
					"consumed after ownership join (%s: %s, %s: %s)"),
				reportName,
				reportName,
				conflict.leftLabel,
				formatOwnershipJoinState(conflict.leftConsumed, conflict.leftPos),
				conflict.rightLabel,
				formatOwnershipJoinState(conflict.rightConsumed, conflict.rightPos),
			)
		}
		return ownershipDiagnosticf(
			pos,
			"cannot use consumed value '%s' (consumed at %s)",
			reportName,
			frontend.FormatPos(consumedAt),
		)
	}
	return nil
}

func (s *regionState) sortedConsumedDescendantPaths(
	name string,
	proper bool,
) []string {
	queryName := s.reportedOwnershipPath(name)
	paths := make([]string, 0, len(s.consumedVars))
	for consumedName := range s.consumedVars {
		reportName := s.reportedOwnershipPath(consumedName)
		if proper && reportName == queryName {
			continue
		}
		if reportName != queryName && !ownershipPathPrefix(queryName, reportName) {
			continue
		}
		paths = append(paths, consumedName)
	}
	sort.Slice(paths, func(i int, j int) bool {
		left := s.reportedOwnershipPath(paths[i])
		right := s.reportedOwnershipPath(paths[j])
		if left != right {
			return left < right
		}
		return paths[i] < paths[j]
	})
	return paths
}

func (s *regionState) reportedOwnershipPath(path string) string {
	if source, ok := s.ownershipAliasSource(path); ok {
		return source
	}
	return path
}

func (s *regionState) consumedPath(
	name string,
) (string, frontend.Position, ownershipJoinConflict, bool, bool) {
	for path := name; path != ""; path = ownershipPathParent(path) {
		if consumedAt, ok := s.consumedAt(path); ok {
			consumedName := path
			if source, alias := s.ownershipAliasSource(path); alias {
				consumedName = source
			}
			conflict, maybe := s.maybeConsumedVars[consumedName]
			if !maybe && consumedName != path {
				conflict, maybe = s.maybeConsumedVars[path]
			}
			return consumedName, consumedAt, conflict, maybe, true
		}
		if probePath, alias := s.ownershipAliasSource(path); alias {
			if consumedAt, ok := s.consumedAt(probePath); ok {
				conflict, maybe := s.maybeConsumedVars[probePath]
				return probePath, consumedAt, conflict, maybe, true
			}
		}
	}
	return "", frontend.Position{}, ownershipJoinConflict{}, false, false
}

func ownershipDiagnosticPath(queryPath string, consumedPath string) string {
	if queryPath != "" && consumedPath != "" &&
		containsSyntheticOwnershipSegment(consumedPath) &&
		!containsSyntheticOwnershipSegment(queryPath) {
		return queryPath
	}
	return consumedPath
}

func containsSyntheticOwnershipSegment(path string) bool {
	for _, segment := range strings.Split(path, ".") {
		if strings.HasPrefix(segment, "$") {
			return true
		}
	}
	return false
}

func (s *regionState) ownershipAliasSource(path string) (string, bool) {
	if s == nil || path == "" {
		return "", false
	}
	for probe := path; probe != ""; probe = ownershipPathParent(probe) {
		source, ok := s.ownershipAliases[probe]
		if !ok || source == "" {
			continue
		}
		if probe == path {
			return source, true
		}
		return source + path[len(probe):], true
	}
	return "", false
}

func parentOwnershipPath(path string) string {
	return ownershipPathParent(path)
}

func formatOwnershipJoinState(consumed bool, pos frontend.Position) string {
	if !consumed {
		return "available"
	}
	return fmt.Sprintf("consumed at %s", frontend.FormatPos(pos))
}

func (s *regionState) markResourceFinalized(
	name string,
	state string,
	pos frontend.Position,
) {
	if s == nil || name == "" || state == "" {
		return
	}
	id := s.ensureResource(name)
	s.finalizedResources[id] = resourceFinalization{state: state, pos: pos}
}

func (s *regionState) registerPendingDeferredDrop(
	name string,
	pos frontend.Position,
) error {
	if s == nil || name == "" {
		return nil
	}
	ownerPath := name
	if source, alias := s.ownershipAliasSource(name); alias && source != "" {
		ownerPath = source
	}
	id, ok := s.resourceID(ownerPath)
	if !ok {
		id = s.ensureResource(ownerPath)
	}
	if prior, pending := s.pendingDeferredDrops[id]; pending {
		return ownershipDiagnosticf(
			pos,
			"resource '%s' is already scheduled for drop by defer at %s",
			name,
			frontend.FormatPos(prior.pos),
		)
	}
	reservation := deferredDropReservation{ownerPath: ownerPath, pos: pos}
	s.pendingDeferredDrops[id] = reservation
	if len(s.deferredDropFrames) > 0 {
		frame := s.deferredDropFrames[len(s.deferredDropFrames)-1]
		frame[id] = reservation
	}
	return nil
}

func (s *regionState) pendingDeferredDrop(
	name string,
) (frontend.Position, bool) {
	if s == nil || name == "" {
		return frontend.Position{}, false
	}
	id, ok := s.resourceID(name)
	if !ok {
		if source, alias := s.ownershipAliasSource(name); alias {
			id, ok = s.resourceID(source)
		}
	}
	if !ok {
		return frontend.Position{}, false
	}
	reservation, pending := s.pendingDeferredDrops[id]
	return reservation.pos, pending
}

func (s *regionState) pendingDeferredDropForPath(
	path string,
) (string, frontend.Position, bool) {
	if s == nil || path == "" {
		return "", frontend.Position{}, false
	}
	paths := make([]string, 0, len(s.resourceVars))
	for resourcePath, id := range s.resourceVars {
		if resourcePath != path && !ownershipPathPrefix(path, resourcePath) {
			continue
		}
		if _, pending := s.pendingDeferredDrops[id]; pending {
			paths = append(paths, resourcePath)
		}
	}
	if len(paths) == 0 {
		return "", frontend.Position{}, false
	}
	sort.Strings(paths)
	selected := paths[0]
	reservation := s.pendingDeferredDrops[s.resourceVars[selected]]
	return selected, reservation.pos, true
}

func (s *regionState) markResourceFinalizedAliases(
	name string,
	state string,
	pos frontend.Position,
) {
	if s == nil || name == "" || state == "" {
		return
	}
	id, ok := s.resourceID(name)
	if !ok {
		id = s.ensureResource(name)
	}
	for _, aliasID := range s.resourceVars {
		if aliasID == id {
			s.finalizedResources[aliasID] = resourceFinalization{state: state, pos: pos}
		}
	}
}

func (s *regionState) clearResourceFinalized(name string) {
	if s == nil || name == "" {
		return
	}
	if id, ok := s.resourceID(name); ok {
		delete(s.finalizedResources, id)
		delete(s.pendingDeferredDrops, id)
	}
}

func (s *regionState) bindResource(name string, source string, isResource bool) {
	if s == nil || name == "" {
		return
	}
	if !isResource {
		delete(s.resourceVars, name)
		return
	}
	if source != "" {
		if id, ok := s.resourceID(source); ok {
			s.resourceVars[name] = id
			return
		}
	}
	s.resourceVars[name] = s.allocateResourceID()
}

func (s *regionState) bindTransferredResource(name string, source string) {
	if s == nil || name == "" {
		return
	}
	id := s.allocateResourceID()
	s.resourceVars[name] = id
	if sourceID, ok := s.resourceID(source); ok {
		if idx, idxOK := s.resourceParamIndex[sourceID]; idxOK {
			s.resourceParamIndex[id] = idx
		}
		if path, pathOK := s.resourceParamPath[sourceID]; pathOK {
			s.resourceParamPath[id] = path
		}
	}
}

func (s *regionState) bindUnknownResource(name string) {
	if s == nil || name == "" {
		return
	}
	id := s.allocateResourceID()
	s.resourceVars[name] = id
	s.unknownResources[id] = true
}

func (s *regionState) resourceUnknown(name string) bool {
	if s == nil || name == "" {
		return false
	}
	id, ok := s.resourceID(name)
	if !ok {
		return false
	}
	return s.unknownResources[id]
}

func (s *regionState) resourceFinalization(name string) (resourceFinalization, bool) {
	if s == nil || name == "" {
		return resourceFinalization{}, false
	}
	id, ok := s.resourceID(name)
	if !ok {
		return resourceFinalization{}, false
	}
	final, ok := s.finalizedResources[id]
	return final, ok
}

func (s *regionState) checkResourceNotFinalized(
	name string,
	pos frontend.Position,
) error {
	if s == nil || name == "" {
		return nil
	}
	final, ok := s.resourceFinalization(name)
	if !ok || resourceFinalizationAllows(final, "closed") {
		return nil
	}
	return s.resourceFinalizationError(name, final, pos)
}

func (s *regionState) checkResourceFinalizationAllowed(
	name string,
	pos frontend.Position,
	allowed ...string,
) error {
	if s == nil || name == "" {
		return nil
	}
	final, ok := s.resourceFinalization(name)
	if !ok {
		return nil
	}
	if resourceFinalizationAllows(final, allowed...) {
		return nil
	}
	return s.resourceFinalizationError(name, final, pos)
}

func (s *regionState) resourceFinalizationError(
	name string,
	final resourceFinalization,
	pos frontend.Position,
) error {
	if final.maybe {
		states := resourceFinalizationStates(final)
		if len(states) == 1 {
			state := states[0]
			return ownershipDiagnosticf(
				pos,
				"cannot use %s resource '%s': resource may have been %s after control-flow merge (%s)",
				state,
				name,
				state,
				formatResourceFinalizationPossibilities(final),
			)
		}
		return ownershipDiagnosticf(
			pos,
			"cannot use finalized resource '%s': ambiguous finalization state after control-flow merge (%s)",
			name,
			formatResourceFinalizationPossibilities(final),
		)
	}
	return ownershipDiagnosticf(
		pos,
		"cannot use %s resource '%s' (%s at %s)",
		final.state,
		name,
		final.state,
		frontend.FormatPos(final.pos),
	)
}

func resourceFinalizationAllows(final resourceFinalization, allowed ...string) bool {
	allowedStates := make(map[string]bool, len(allowed))
	for _, state := range allowed {
		allowedStates[state] = true
	}
	for state := range resourceFinalizationStatePositions(final) {
		if !allowedStates[state] {
			return false
		}
	}
	return true
}

func resourceFinalizationStates(final resourceFinalization) []string {
	statePositions := resourceFinalizationStatePositions(final)
	states := make([]string, 0, len(statePositions))
	for state := range statePositions {
		states = append(states, state)
	}
	sort.Strings(states)
	return states
}

func resourceFinalizationStatePositions(
	final resourceFinalization,
) map[string]frontend.Position {
	states := make(map[string]frontend.Position)
	if final.state != "" {
		states[final.state] = final.pos
	}
	for state, pos := range final.states {
		if existing, ok := states[state]; ok {
			states[state] = earliestPosition(existing, pos)
			continue
		}
		states[state] = pos
	}
	return states
}

func formatResourceFinalizationPossibilities(final resourceFinalization) string {
	parts := []string{}
	if final.mayBeAvailable {
		parts = append(parts, "available")
	}
	for _, state := range resourceFinalizationStates(final) {
		pos := resourceFinalizationStatePositions(final)[state]
		parts = append(parts, fmt.Sprintf("%s at %s", state, frontend.FormatPos(pos)))
	}
	return strings.Join(parts, ", ")
}

func (s *regionState) resourceID(name string) (int, bool) {
	if s == nil || name == "" {
		return 0, false
	}
	id, ok := s.resourceVars[name]
	return id, ok
}

func (s *regionState) ensureResource(name string) int {
	if id, ok := s.resourceID(name); ok {
		return id
	}
	id := s.allocateResourceID()
	s.resourceVars[name] = id
	return id
}

func (s *regionState) allocateResourceID() int {
	if s.nextResourceID <= 0 {
		s.nextResourceID = 1
	}
	id := s.nextResourceID
	s.nextResourceID++
	return id
}

func (s *regionState) consumedAt(name string) (frontend.Position, bool) {
	if s == nil || name == "" {
		return frontend.Position{}, false
	}
	if consumedAt, ok := s.consumedVars[name]; ok {
		return consumedAt, true
	}
	if id, ok := s.resourceID(name); ok {
		consumedAt, consumed := s.consumedResources[id]
		return consumedAt, consumed
	}
	return frontend.Position{}, false
}

func isResourceHandleType(typeName string) bool {
	switch typeName {
	case "actor", "island", "task.group", "task.i32", surfaceSurfaceTypeName,
		rawAllocatorTypeName, rawAllocationTypeName:
		return true
	default:
		return strings.HasPrefix(typeName, "task.i32.throws.")
	}
}

func typeContainsResourceHandle(typeName string, types map[string]*TypeInfo) bool {
	return typeContainsResourceHandleVisiting(typeName, types, map[string]bool{})
}

func typeContainsResourceHandleVisiting(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) bool {
	if typeName == surfaceFrameTypeName {
		return false
	}
	if isResourceHandleType(typeName) {
		return true
	}
	info, ok := types[typeName]
	if !ok {
		return false
	}
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if typeContainsResourceHandleVisiting(field.TypeName, types, visiting) {
				return true
			}
		}
	case TypeEnum:
		if visiting[typeName] {
			return false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for _, payload := range c.PayloadTypes {
				if typeContainsResourceHandleVisiting(payload, types, visiting) {
					return true
				}
			}
		}
	case TypeArray, TypeOptional:
		return typeContainsResourceHandleVisiting(info.ElemType, types, visiting)
	}
	return false
}

func (s *regionState) clearResourceTree(prefix string) {
	if s == nil || prefix == "" {
		return
	}
	delete(s.resourceVars, prefix)
	for name := range s.resourceVars {
		if resourcePathContains(prefix, name) {
			delete(s.resourceVars, name)
		}
	}
}

func (s *regionState) clearRegionTree(prefix string) {
	if s == nil || prefix == "" {
		return
	}
	delete(s.regionVars, prefix)
	delete(s.unknownVars, prefix)
	delete(s.unknownConflicts, prefix)
	s.clearOwnedRegionSliceOwnerTree(prefix)
	for name := range s.regionVars {
		if resourcePathContains(prefix, name) {
			delete(s.regionVars, name)
			delete(s.unknownVars, name)
			delete(s.unknownConflicts, name)
		}
	}
}

func (s *regionState) bindRegion(name string, regionID int) {
	if s == nil || name == "" {
		return
	}
	if regionID == regionNone {
		delete(s.regionVars, name)
		delete(s.unknownVars, name)
		delete(s.unknownConflicts, name)
		return
	}
	s.regionVars[name] = regionID
	delete(s.unknownVars, name)
	delete(s.unknownConflicts, name)
}

func (s *regionState) invalidateBorrowedRegionsAfterAwait(
	pos frontend.Position,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
) {
	if s == nil {
		return
	}
	if s.awaitInvalidatedBorrow == nil {
		s.awaitInvalidatedBorrow = make(map[int]frontend.Position)
	}
	if s.awaitInvalidatedPath == nil {
		s.awaitInvalidatedPath = make(map[string]frontend.Position)
	}
	for path, regionID := range s.regionVars {
		if _, borrowed := s.borrowedParamOwner(regionID); !borrowed {
			continue
		}
		if existing, exists := s.awaitInvalidatedBorrow[regionID]; exists {
			s.awaitInvalidatedBorrow[regionID] = earliestPosition(existing, pos)
		} else {
			s.awaitInvalidatedBorrow[regionID] = pos
		}
		s.recordAwaitInvalidatedPath(path, pos)
	}
	for path := range s.borrowedPtrAliases {
		s.recordAwaitInvalidatedPath(path, pos)
	}
	for path, owner := range s.ownedRegionSliceOwners {
		if s.pathBorrowedAcrossAwait(owner) {
			s.recordAwaitInvalidatedPath(path, pos)
		}
	}
	for name, info := range locals {
		if s.callableUnsafeAcrossAwait(info, types) {
			s.recordAwaitInvalidatedPath(name, pos)
		}
	}
}

func (s *regionState) recordAwaitInvalidatedPath(path string, pos frontend.Position) {
	if s == nil || path == "" {
		return
	}
	if s.awaitInvalidatedPath == nil {
		s.awaitInvalidatedPath = make(map[string]frontend.Position)
	}
	if existing, exists := s.awaitInvalidatedPath[path]; exists {
		s.awaitInvalidatedPath[path] = earliestPosition(existing, pos)
		return
	}
	s.awaitInvalidatedPath[path] = pos
}

func (s *regionState) pathBorrowedAcrossAwait(path string) bool {
	if s == nil || path == "" {
		return false
	}
	if source, ok := s.ownershipAliasSource(path); ok && source != "" &&
		source != path {
		if s.pathBorrowedAcrossAwait(source) {
			return true
		}
	}
	if _, borrowed := s.borrowedPtrAliasOwnerInTree(path); borrowed {
		return true
	}
	for probe := path; probe != ""; probe = ownershipPathParent(probe) {
		if regionID, ok := s.regionVars[probe]; ok {
			if _, borrowed := s.borrowedParamOwner(regionID); borrowed {
				return true
			}
		}
		if _, borrowed := s.borrowedPtrAliasOwner(probe); borrowed {
			return true
		}
	}
	return false
}

func (s *regionState) callableUnsafeAcrossAwait(
	info LocalInfo,
	types map[string]*TypeInfo,
) bool {
	if !info.FunctionTypeValue {
		return false
	}
	return s.callableCapturesUnsafeAcrossAwait(info.FunctionCaptures, types) ||
		s.callableCapturesUnsafeAcrossAwait(info.FunctionEscapeCaptures, types)
}

func (s *regionState) callableCapturesUnsafeAcrossAwait(
	captures []frontend.ClosureCapture,
	types map[string]*TypeInfo,
) bool {
	for _, capture := range captures {
		if capture.Mutable {
			return true
		}
		if s.pathBorrowedAcrossAwait(capture.Name) {
			return true
		}
		if typeMayContainPtr(capture.Type.Name, types) {
			return true
		}
		if typeContainsResourceHandle(capture.Type.Name, types) {
			return true
		}
	}
	return false
}

func (s *regionState) awaitInvalidatedPathPosition(
	path string,
) (frontend.Position, bool) {
	if s == nil || path == "" {
		return frontend.Position{}, false
	}
	if s.awaitInvalidatedPath == nil {
		return frontend.Position{}, false
	}
	var out frontend.Position
	found := false
	check := func(candidate string) {
		if candidate == "" {
			return
		}
		for invalidated, pos := range s.awaitInvalidatedPath {
			if awaitPathsOverlap(invalidated, candidate) {
				out = earliestPosition(out, pos)
				found = true
			}
		}
	}
	check(path)
	if source, ok := s.ownershipAliasSource(path); ok && source != "" &&
		source != path {
		check(source)
	}
	return out, found
}

func awaitPathsOverlap(left string, right string) bool {
	if left == "" || right == "" {
		return false
	}
	return left == right ||
		ownershipPathPrefix(left, right) ||
		ownershipPathPrefix(right, left)
}

func (s *regionState) checkAwaitInvalidatedPath(
	path string,
	name string,
	pos frontend.Position,
	callable bool,
) error {
	awaitAt, invalidated := s.awaitInvalidatedPathPosition(path)
	if !invalidated {
		return nil
	}
	if callable {
		if awaitAt.Line == 0 {
			return lifetimeDiagnosticf(
				pos,
				"callable capture cannot be used after await suspension",
			)
		}
		return lifetimeDiagnosticf(
			pos,
			"callable capture cannot be used after await suspension at %s",
			frontend.FormatPos(awaitAt),
		)
	}
	if name == "" {
		name = path
	}
	if name == "" {
		name = "<borrow>"
	}
	if awaitAt.Line == 0 {
		return lifetimeDiagnosticf(
			pos,
			"borrowed value '%s' cannot be used after await suspension",
			name,
		)
	}
	return lifetimeDiagnosticf(
		pos,
		"borrowed value '%s' cannot be used after await suspension at %s",
		name,
		frontend.FormatPos(awaitAt),
	)
}

func (s *regionState) checkBorrowedRegionAfterAwait(
	regionID int,
	name string,
	pos frontend.Position,
) error {
	if s == nil || regionID == regionNone || regionID == regionUnknown {
		return nil
	}
	if _, borrowed := s.borrowedParamOwner(regionID); !borrowed {
		return nil
	}
	awaitAt, invalidated := s.awaitInvalidatedBorrow[regionID]
	if !invalidated {
		return nil
	}
	if name == "" {
		name = "<borrow>"
	}
	if awaitAt.Line == 0 {
		return lifetimeDiagnosticf(
			pos,
			"borrowed view '%s' cannot be used after await suspension",
			name,
		)
	}
	return lifetimeDiagnosticf(
		pos,
		"borrowed view '%s' cannot be used after await suspension at %s",
		name,
		frontend.FormatPos(awaitAt),
	)
}

func (s *regionState) setExprRegionTree(expr frontend.Expr, tree map[string]int) {
	if s == nil || expr == nil {
		return
	}
	if len(tree) == 0 {
		delete(s.exprRegionTrees, expr)
		return
	}
	s.exprRegionTrees[expr] = copyRegionTree(tree)
}
