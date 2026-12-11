package model

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/runtime/runtimeabi"
)

type CheckedProgram struct {
	Funcs                     []CheckedFunc
	Enums                     []CheckedEnum
	Structs                   []CheckedStruct
	UIStates                  []CheckedUIState
	UIViews                   []CheckedUIView
	Protocols                 []CheckedProtocol
	FuncSigs                  map[string]FuncSig
	Types                     map[string]*TypeInfo
	GlobalsByModule           map[string]map[string]GlobalInfo
	GlobalDataByModule        map[string][][]byte
	MainIndex                 int
	MainName                  string
	ReleaseABI                string
	ReleaseDescriptors        []releasecontract.ReleaseDescriptorV1
	ActorSendableRegistry     ActorSendableRegistryV1
	SurfaceApp                *StaticSurfaceAppConvention
	SurfacePrivacyTemplatesV1 []SurfacePrivacyTemplateV1
	RenderIR                  *renderir.Module `json:",omitempty"`
}

type StaticSurfaceAppConvention struct {
	InitName           string
	UpdateName         string
	ViewName           string
	StateType          string
	ActionType         string
	StateSlots         int
	StateSchemaSHA256  string
	ActionSchemaSHA256 string
	Actions            []SurfaceActionConvention
}

type SurfaceActionConvention struct {
	Name         string
	Ordinal      int32
	PayloadSlots int
	IDHi         int32
	IDLo         int32
}

type CheckedFunc struct {
	CanonicalAggregateReleaseV1 bool
	Name                        string
	Module                      string
	Decl                        *frontend.FuncDecl
	Imports                     map[string]string
	Locals                      map[string]LocalInfo
	ActorState                  map[string]ActorStateField
	LocalSlots                  int
	ParamSlots                  int
	ReturnType                  string
	ReturnOwnership             string
	ThrowsType                  string
	Async                       bool
	ReturnSlots                 int
	Effects                     []string
	TouchesMutableGlobals       bool
	COperations                 map[*frontend.CallExpr]COperation
	ReleaseBindings             []releasecontract.ReleaseBindingV1
	ActorStateDescriptor        *ActorStateDescriptorV1
	// ExplicitMemoryRuntimeV2 is CheckOptions.ExplicitMemoryRuntimeV2: the
	// build explicitly selected the V2 memory runtime. The auto memory-runtime
	// route sets CanonicalAggregateReleaseV1 but never this.
	ExplicitMemoryRuntimeV2 bool
	// AggregateDropOwners names, for a drop written against a whole aggregate,
	// the locals that own the allocations its owned fields took, in field
	// declaration order. The frontend AST is a frozen wire contract, so the
	// checker reports this resolution beside it rather than on the statement.
	// A drop that closes a single allocation has no entry: DropStmt.OwnerPath
	// already describes it.
	AggregateDropOwners map[*frontend.DropStmt][]string
	// FutureWaitTypes records awaits on a value. Keep it out of the frozen AST.
	FutureWaitTypes map[*frontend.AwaitExpr]string `json:"-"`

	SumPayloadMatchMovesV3 map[*frontend.MatchCase]*OwnedSumPayloadArmV3
	SumPayloadIfLetMovesV3 map[*frontend.IfLetStmt]*OwnedSumPayloadArmV3

	ConsumeArgTemporariesV2 map[frontend.Expr]ConsumeArgTemporaryV2
	BorrowArgTemporariesV2  map[frontend.Expr]BorrowArgTemporaryV2
	InoutOwnedSlicesV2      map[int]bool
	SendTypedOwnedV2        SendTypedOwnedCallsV2

	// Private process-root construction facts, with no frontend wire fields.
	GlobalOwnedRootsV10      map[string]bool
	GlobalOwnedWritebacksV10 map[int]bool

	StringConcatExprsV12          map[*frontend.BinaryExpr]bool
	IslandCollectionStoresV12     map[*frontend.AssignStmt]bool
	IslandCollectionTakesV12      map[*frontend.IndexExpr]bool
	SurfaceTextTemplateOrdinalsV1 map[*frontend.CallExpr]uint32
}

// COperation keeps checked foreign operations separate from the frontend
// wire contract. A callback has a receiver; a named call has a symbol.
type COperation struct {
	Receiver frontend.Expr
	Symbol   string
	Args     []string
	Result   string
	Variadic bool
	Fixed    int
	Address  bool
}

type ActorStateDescriptorV1 = runtimeabi.ActorStateDescriptorV1
type ActorStateDescriptorFieldV1 = runtimeabi.ActorStateDescriptorFieldV1

type ActorStateField struct {
	Name      string
	Slot      int
	Slots     int
	TypeName  string
	Mutable   bool
	Const     bool
	Init      int32
	InitSlots []int32
}

type LocalInfo struct {
	Where                         []frontend.IntegerBound `json:",omitempty"`
	Base                          int
	SlotCount                     int
	TypeName                      string
	Mutable                       bool
	Const                         bool
	ActorField                    bool
	ActorFieldSlot                int
	ActorFieldInit                int32
	ActorFieldInitSlots           []int32
	FunctionValue                 string
	FunctionParamName             string
	GenericFunctionValue          bool
	FunctionCaptures              []frontend.ClosureCapture
	FunctionEscapeCaptures        []frontend.ClosureCapture
	FunctionTouchesMutableGlobals bool
	FunctionReturnSnapshotAlias   bool
	FunctionDirectSnapshotAlias   bool
	FunctionEscapeKind            CallableEscapeKind
	FunctionHandleValue           bool
	FunctionEnumPayload           bool
	FunctionTypeValue             bool
	ScopedClosure                 bool
	FunctionParamTypes            []string
	FunctionParamOwnership        []string
	FunctionReturnType            string
	FunctionReturnOwnership       string
	FunctionThrowsType            string
	FunctionEffects               []string
	FunctionFields                map[string]FunctionFieldInfo
	EnumPayloadFunctions          map[string]FunctionFieldInfo
	EnumPayloadFields             map[string]FunctionFieldInfo
	CallableContract              *CallableValueContractV1
	SurfaceFramePixelsSource      string
}

type FunctionFieldInfo struct {
	FunctionValue                 string
	FunctionParamName             string
	FunctionCaptures              []frontend.ClosureCapture
	FunctionEscapeCaptures        []frontend.ClosureCapture
	FunctionTouchesMutableGlobals bool
	FunctionReturnSnapshotAlias   bool
	FunctionDirectSnapshotAlias   bool
	FunctionEscapeKind            CallableEscapeKind
	FunctionHandleValue           bool
	FunctionParamTypes            []string
	FunctionParamOwnership        []string
	FunctionReturnType            string
	FunctionReturnOwnership       string
	FunctionThrowsType            string
	FunctionEffects               []string
	CallableContract              *CallableValueContractV1
}

const (
	FnPtrEnvSlotCount       = 8
	FnPtrSlotCount          = 1 + FnPtrEnvSlotCount
	CallableHandleSlotCount = 4
)

type CallableEscapeKind string

const (
	CallableEscapeLocalSnapshot CallableEscapeKind = "local-snapshot"
	CallableEscapeHeap          CallableEscapeKind = "heap"
	CallableEscapeGlobal        CallableEscapeKind = "global"
	CallableEscapeThread        CallableEscapeKind = "thread"
)

type GlobalInfo struct {
	DataIndex               int
	Extern                  string `json:",omitempty"`
	TypeName                string
	Mutable                 bool
	Const                   bool
	Public                  bool
	FunctionValue           string
	FunctionTypeValue       bool
	FunctionParamTypes      []string
	FunctionParamOwnership  []string
	FunctionReturnType      string
	FunctionReturnOwnership string
	FunctionThrowsType      string
	FunctionEffects         []string
	FunctionEscapeKind      CallableEscapeKind
	FunctionHandleValue     bool
	CallableContract        *CallableValueContractV1
	HasStringLiteralInit    bool
	StringLiteralInit       []byte
	ArrayBackings           []GlobalArrayBackingInfo
	ConstantTable           *ConstantTable
	ImportedI32             *int32 `json:",omitempty"`
}

type ConstantTable struct {
	Bytes []byte
	Count int
}

type GlobalArrayBackingInfo struct {
	HeaderOffset int
	ElemType     string
	Len          int
}

type FuncSig struct {
	ParamWhere                          [][]frontend.IntegerBound `json:",omitempty"`
	ReturnWhere                         []frontend.IntegerBound   `json:",omitempty"`
	Extern                              string                    `json:",omitempty"`
	Variadic                            bool                      `json:",omitempty"`
	ExportSymbol                        string                    `json:",omitempty"`
	Generic                             bool
	GenericArity                        int
	Public                              bool
	ReleaseContractLocal                bool
	HasScopedIsland                     bool `json:"-"`
	ReleaseLifecycleUnsupported         string
	HasNoAlloc                          bool
	HasNoBlock                          bool
	HasRealtime                         bool
	HasBudget                           bool
	Budget                              int32
	ParamNames                          []string
	ParamTypes                          []string
	ParamFunctionTypes                  []bool
	ParamFunctionParams                 [][]string
	ParamFunctionOwnership              [][]string
	ParamFunctionReturns                []string
	ParamFunctionReturnOwnership        []string
	ParamFunctionThrows                 []string
	ParamFunctionEffects                [][]string
	ParamOwnership                      []string
	ParamReleaseDescriptors             []*releasecontract.ReleaseDescriptorRefV1
	ParamSlots                          int
	ReturnType                          string
	ReturnOwnership                     string
	ReturnFunctionType                  bool
	ReturnFunctionParams                []string
	ReturnFunctionParamOwnership        []string
	ReturnFunctionReturn                string
	ReturnFunctionReturnOwnership       string
	ReturnFunctionThrows                string
	ReturnFunctionEffects               []string
	ReturnFunctionSymbol                string
	ReturnFunctionParamName             string
	ReturnFunctionCaptures              []frontend.ClosureCapture
	ReturnFunctionTouchesMutableGlobals bool
	ReturnFunctionEscapeKind            CallableEscapeKind
	ReturnFunctionHandleValue           bool
	ReturnFunctionFields                map[string]FunctionFieldInfo
	ReturnEnumPayloadFunctions          map[string]FunctionFieldInfo
	ReturnEnumPayloadFields             map[string]FunctionFieldInfo
	CallableContract                    *CallableValueContractV1
	ThrowsType                          string
	Async                               bool
	ReturnSlots                         int
	ReturnRegionParam                   int
	ReturnRegionSummary                 ReturnRegionSummary
	ReturnResourceParam                 int
	ReturnResourcePath                  string
	ReturnResourceSummary               ReturnResourceSummary
	ReturnOwnerSummary                  ReturnResourceSummary
	ReturnReleaseDescriptor             *releasecontract.ReleaseDescriptorRefV1
	ThrowResourceSummary                ReturnResourceSummary
	ThrowReleaseDescriptor              *releasecontract.ReleaseDescriptorRefV1
	InoutSliceOwnerSummary              map[int]ReturnResourceSummary
	ManagedBackingDirectory             string          `json:"-"` // local checked carrier field
	GlobalOwnedWritebacksV10            map[int]bool    `json:"-"`
	GlobalOwnedRootsV10                 map[string]bool `json:"-"`
	ActorTaskSourceAPISchema            string
	ActorTaskSourceAPIDigest            string
	ActorStateDescriptor                *ActorStateDescriptorV1
	SurfaceTextIntrinsicV1              *runtimeabi.SurfaceTextIntrinsicCertificateV1
	Privacy                             *FunctionPrivacySummaryV1
	Effects                             []string
	TouchesMutableGlobals               bool

	// OwnedStringAggregateResultV7 is the checked all-return leaf authority
	// proof. Its public projection is the authenticated release descriptor.
	OwnedStringAggregateResultV7 bool
}

type ResourceProvenance struct {
	ParamIndex int    `json:"param_index"`
	ParamPath  string `json:"param_path"`
}

type ReturnRegionSummary map[string]int

type ReturnResourceSummary map[string][]ResourceProvenance

type CheckedStruct struct {
	Name   string
	Module string
	Decl   *frontend.StructDecl
}

type CheckedEnum struct {
	Name   string
	Module string
	Decl   *frontend.EnumDecl
}

type CheckedProtocol struct {
	Name   string
	Module string
	Decl   *frontend.ProtocolDecl
}

type CheckedUIState struct {
	Name   string
	Module string
	Decl   *frontend.StateDecl
}

type CheckedUIView struct {
	Name   string
	Module string
	Decl   *frontend.ViewDecl
}

type TypeKind int

const (
	TypeI32 TypeKind = iota
	TypeI64
	TypeU8
	TypeBool
	TypePtr
	TypeSlice
	TypeStr
	TypeStruct
	TypeArray
	TypeIsland
	TypeCap
	TypeActor
	TypeEnum
	TypeOptional
	TypeU32
	TypeOpaque
	TypeI8
	TypeI16
	TypeU16
	TypeU64
	TypeF32
	TypeF64
	TypeChar
	TypeUnit
	TypeUnion
)

const (
	// MaxActorStateSlots is retained as a source compatibility constant only.
	// Zero means that full-v1 state is descriptor-sized rather than fixed-slot
	// capped. MaxActorStateBytesV1 is the actual checked resource boundary.
	MaxActorStateSlots   = 0
	MaxActorStateBytesV1 = runtimeabi.ActorStateMaxBytesV1
)

type FieldInfo struct {
	Name                    string
	TypeName                string
	Offset                  int
	SlotCount               int
	UserAssignable          bool
	Private                 bool
	FunctionTypeValue       bool
	FunctionTypeRef         frontend.TypeRef
	FunctionParamTypes      []string
	FunctionParamOwnership  []string
	FunctionReturnType      string
	FunctionReturnOwnership string
	FunctionThrowsType      string
	FunctionEffects         []string
}

// CollectionOwnedLeafLayoutV1 describes one independently owned allocation in
// a collection element record. ValueOffset is the byte offset of the leaf's
// two-slot slice header. TokenOffset and LiveOffset address compiler-owned
// metadata in the same record.
type CollectionOwnedLeafLayoutV1 struct {
	Path        string
	TypeName    string
	ValueOffset uint32
	TokenOffset uint32
	LiveOffset  uint32
	IslandV12   bool `json:",omitempty"`
}

// CollectionElementLayoutV1 is the checked linux-x64 backing layout for one
// collection element. ValueSlotOffsets contains one byte offset for each
// language value slot. Stride includes the compiler-owned token/live table.
type CollectionElementLayoutV1 struct {
	ValueBytes       uint32
	Alignment        uint32
	Stride           uint32
	ValueSlotOffsets []uint32
	OwnedLeaves      []CollectionOwnedLeafLayoutV1

	OptionalV4 *CollectionOptionalElementLayoutV4 `json:",omitempty"`
	NestedV7   *CollectionNestedElementV7         `json:",omitempty"`
	EnumV7     *CollectionEnumElementV7           `json:",omitempty"`
}

type TypeInfo struct {
	Name              string
	Kind              TypeKind
	Public            bool
	Repr              string
	Fields            []FieldInfo
	FieldMap          map[string]FieldInfo
	SlotCount         int
	ScalarBytes       int
	ScalarAlign       int
	ElemType          string
	ArrayLen          int
	Vector            bool `json:",omitempty"`
	CollectionValue   *CollectionElementLayoutV1
	CollectionElement *CollectionElementLayoutV1
	EnumCases         []EnumCaseInfo
	CaseMap           map[string]EnumCaseInfo
	RuntimeOwned      bool
	UserConstructible bool
	UserAssignable    bool
	ActorSendable     bool
	Opaque            bool
	CompilerOwned     bool
	Affine            bool
	// HiddenLifetimeParams counts compiler-created lifetime parameters that
	// are intentionally absent from source type arguments. Structured Task
	// handles use this field to keep the scope identity invariant without
	// exposing a forgeable source spelling.
	HiddenLifetimeParams int
	// ScopeSubordinate marks a value whose hidden lifetime must match the
	// lexical TaskScope that owns it.
	ScopeSubordinate    bool
	PhantomArgs         []string
	InvariantArgs       []string
	OwnerReturnSum      bool
	VisibleOnlyInModule string
	Dynamic             *DynamicProtocol
	DropMethod          string

	// OwnedStringAggregateV7 enables String leaf layouts in one explicit-v2
	// checked program. It grants no ownership and is absent from source ASTs.
	OwnedStringAggregateV7 bool
}

// DynamicProtocol describes an erased receiver. A table has one entry per
// method; each entry selects the checked concrete implementation.
type DynamicProtocol struct {
	Module          string
	Methods         map[string]DynamicMethod
	Implementations []string
	Mutable         bool
	ObjectSafe      bool
}

type DynamicMethod struct {
	Ordinal    int
	Name       string
	ParamNames []string
	ParamTypes []string
	ReturnType string
	Effects    []string
	InoutSelf  bool
}

type EnumCaseInfo struct {
	Name                      string
	Ordinal                   int32
	PayloadTypes              []string
	PayloadSlots              []int
	PayloadFunctionTypes      []bool
	PayloadFunctionRefs       []frontend.TypeRef
	PayloadFunctionParams     [][]string
	PayloadFunctionOwns       [][]string
	PayloadFunctionReturns    []string
	PayloadFunctionReturnOwns []string
	PayloadFunctionThrows     []string
	PayloadFunctionEffects    [][]string
	SlotCount                 int
}
