package model

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

type CheckedProgram struct {
	Funcs              []CheckedFunc
	Enums              []CheckedEnum
	Structs            []CheckedStruct
	UIStates           []CheckedUIState
	UIViews            []CheckedUIView
	Protocols          []CheckedProtocol
	FuncSigs           map[string]FuncSig
	Types              map[string]*TypeInfo
	GlobalsByModule    map[string]map[string]GlobalInfo
	GlobalDataByModule map[string][][]byte
	MainIndex          int
	MainName           string
	ReleaseABI         string
	ReleaseDescriptors []releasecontract.ReleaseDescriptorV1
	SurfaceApp         *StaticSurfaceAppConvention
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
	Name                    string
	Module                  string
	Decl                    *frontend.FuncDecl
	Imports                 map[string]string
	Locals                  map[string]LocalInfo
	ActorState              map[string]ActorStateField
	LocalSlots              int
	ParamSlots              int
	ReturnType              string
	ReturnOwnership         string
	ThrowsType              string
	Async                   bool
	ReturnSlots             int
	Effects                 []string
	TouchesMutableGlobals   bool
	ReleaseBindings         []releasecontract.ReleaseBindingV1
	LocalReleaseDescriptors map[string]*releasecontract.ReleaseDescriptorRefV1 `json:",omitempty"`
}

type ActorStateField struct {
	Name     string
	Slot     int
	TypeName string
	Mutable  bool
	Const    bool
	Init     int32
}

type LocalInfo struct {
	Base                          int
	SlotCount                     int
	TypeName                      string
	Mutable                       bool
	Const                         bool
	ActorField                    bool
	ActorFieldSlot                int
	ActorFieldInit                int32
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
}

type GlobalArrayBackingInfo struct {
	HeaderOffset int
	ElemType     string
	Len          int
}

type FuncSig struct {
	Generic                             bool
	GenericArity                        int
	Public                              bool
	ReleaseContractLocal                bool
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
	Effects                             []string
	TouchesMutableGlobals               bool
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
	TypeActorOpaque
)

const MaxActorStateSlots = 8

type FieldInfo struct {
	Name                    string
	TypeName                string
	Offset                  int
	SlotCount               int
	UserAssignable          bool
	FunctionTypeValue       bool
	FunctionTypeRef         frontend.TypeRef
	FunctionParamTypes      []string
	FunctionParamOwnership  []string
	FunctionReturnType      string
	FunctionReturnOwnership string
	FunctionThrowsType      string
	FunctionEffects         []string
}

type TypeInfo struct {
	Name              string
	Kind              TypeKind
	Public            bool
	Repr              string
	Fields            []FieldInfo
	FieldMap          map[string]FieldInfo
	SlotCount         int
	ElemType          string
	ArrayLen          int
	EnumCases         []EnumCaseInfo
	CaseMap           map[string]EnumCaseInfo
	RuntimeOwned      bool
	UserConstructible bool
	UserAssignable    bool
	ActorSendable     bool
	ActorOpaqueName   string
	ActorResultName   string
	TypeArguments     []string
	// MemoryRawKind identifies a compiler-owned type from the frozen Memory v1
	// source prelude. It is semantic metadata, not a runtime authentication
	// or capability marker.
	MemoryRawKind          string
	MemoryRawPhysicalSlots int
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
