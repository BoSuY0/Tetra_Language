package frontend

import (
	"strconv"
)

type Position struct {
	File string
	Line int
	Col  int
}

type FileAST struct {
	Path           string
	Src            []byte
	UnitDigest     [32]byte `json:"-"` // Source-free, verified portable module identity.
	Module         string
	InterfaceHash  string
	Interpolation  Position `json:",omitzero"`
	Imports        []ImportDecl
	Capsules       []*CapsuleDecl
	Enums          []*EnumDecl
	Structs        []*StructDecl
	States         []*StateDecl
	Views          []*ViewDecl
	Actors         []*ActorDecl
	Protocols      []*ProtocolDecl
	TypeAliases    []*TypeAliasDecl `json:",omitempty"`
	TargetGuards   []TargetGuard    `json:",omitempty"`
	GlobalAssembly []string         `json:",omitempty"`
	Extensions     []*ExtensionDecl
	Impls          []*ImplDecl
	Globals        []*GlobalDecl
	Funcs          []*FuncDecl
	Tests          []*TestDecl
}

type ImportDecl struct {
	At     Position
	Path   string
	Alias  string
	Items  []string
	Public bool
}

type Program struct {
	Capsules     []*CapsuleDecl
	Enums        []*EnumDecl
	Structs      []*StructDecl
	States       []*StateDecl
	Views        []*ViewDecl
	Actors       []*ActorDecl
	Protocols    []*ProtocolDecl
	TypeAliases  []*TypeAliasDecl `json:",omitempty"`
	TargetGuards []TargetGuard    `json:",omitempty"`
	Extensions   []*ExtensionDecl
	Impls        []*ImplDecl
	Funcs        []*FuncDecl
	Tests        []*TestDecl
}

type ActorDecl struct {
	At      Position
	Name    string
	Public  bool
	Fields  []StateFieldDecl
	Methods []*FuncDecl
}

type CapsuleDecl struct {
	At      Position
	Name    string
	Public  bool
	Entries []CapsuleEntryDecl
}

type CapsuleEntryDecl struct {
	At    Position
	Key   string
	Value Expr
}

type GlobalDecl struct {
	At      Position
	Name    string
	Extern  string `json:",omitempty"`
	Type    TypeRef
	Mutable bool
	Const   bool
	Public  bool
	Init    Expr
	Driver  DriverAttributes `json:",omitzero"`
}

type FuncDecl struct {
	Pos                  Position
	Name                 string
	Service              string `json:",omitempty"`
	Extern               string `json:",omitempty"`
	Variadic             bool   `json:",omitempty"`
	ExportName           string
	SurfaceTextIntrinsic string
	Driver               DriverAttributes `json:",omitzero"`
	Shader               ShaderAttributes `json:",omitzero"`
	Public               bool
	Synthetic            bool
	Closure              bool
	ContextualClosure    bool `json:",omitempty"`
	Async                bool
	ExtensionOf          string
	TypeParams           []string
	TypeParamBounds      []TypeParamBound
	ReturnType           TypeRef
	ReturnOwnership      string
	Throws               TypeRef
	HasThrows            bool
	Params               []ParamDecl
	Uses                 []string
	SemanticClauses      []SemanticClause
	Body                 []Stmt
}

type TestDecl struct {
	At        Position
	Name      string
	Body      []Stmt
	Benchmark bool
}

func (d *TestDecl) Pos() Position {
	return d.At
}

type Stmt interface {
	stmtNode()
	Pos() Position
}

type Expr interface {
	exprNode()
	Pos() Position
}

type ParamDecl struct {
	At        Position
	Name      string
	Type      TypeRef
	Ownership string
	Default   Expr                  `json:",omitempty"`
	Shader    ShaderParamAttributes `json:",omitzero"`
}

type TypeParamBound struct {
	At    Position
	Name  string
	Bound TypeRef
}

type SemanticClause struct {
	At    Position
	Name  string
	Value Expr
}

type TypeRefKind int

const (
	TypeRefNamed TypeRefKind = iota
	TypeRefSlice
	TypeRefArray
	TypeRefOptional
	TypeRefFunction
	TypeRefRawPointer
	TypeRefDynamic
	TypeRefTuple
	TypeRefCFunction
	TypeRefVector
)

type TypeRef struct {
	Where           []IntegerBound `json:",omitempty"`
	At              Position
	Kind            TypeRefKind
	Name            string
	TypeArgs        []TypeRef
	Elem            *TypeRef
	Len             int
	Params          []TypeRef
	ParamOwnership  []string
	Return          *TypeRef
	ReturnOwnership string
	Throws          *TypeRef
	Uses            []string
	Variadic        bool `json:",omitempty"`
}

const (
	StructReprDefault = "tetra"
	StructReprC       = "C"
)

type StructDecl struct {
	At         Position
	Name       string
	TypeParams []string
	Repr       string
	Public     bool
	Union      bool
	Fields     []FieldDecl
}

type FieldDecl struct {
	At     Position
	Name   string
	Type   TypeRef
	Public bool `json:",omitempty"`
}

type StateDecl struct {
	At     Position
	Name   string
	Public bool
	Fields []StateFieldDecl
}

type StateFieldDecl struct {
	At      Position
	Name    string
	Type    TypeRef
	Mutable bool
	Const   bool
	Init    Expr
}

type ViewDecl struct {
	At            Position
	Name          string
	Public        bool
	StateName     TypeRef
	Bindings      []ViewBindingDecl
	Events        []ViewEventDecl
	Commands      []ViewCommandDecl
	Styles        []ViewStyleDecl
	Accessibility []ViewAccessibilityDecl
}

type ViewBindingDecl struct {
	At    Position
	Name  string
	Type  TypeRef
	Value Expr
}

type ViewEventDecl struct {
	At      Position
	Name    string
	Command string
}

type ViewCommandDecl struct {
	At   Position
	Name string
	Body []Stmt
}

type ViewStyleDecl struct {
	At    Position
	Name  string
	Type  TypeRef
	Value Expr
}

type ViewAccessibilityDecl struct {
	At    Position
	Name  string
	Type  TypeRef
	Value Expr
}

type EnumDecl struct {
	At         Position
	Name       string
	Public     bool
	Repr       string
	TypeParams []string
	Cases      []EnumCaseDecl
}

type EnumCaseDecl struct {
	At         Position
	Name       string
	Payload    []TypeRef
	HasPayload bool
}

type ExtensionDecl struct {
	At              Position
	Target          TypeRef
	Public          bool
	Methods         []*FuncDecl
	TypeParams      []string
	TypeParamBounds []TypeParamBound
}

type ProtocolDecl struct {
	At              Position
	Name            string
	Public          bool
	Requirements    []FuncSigDecl
	AssociatedTypes []AssociatedTypeDecl
}

type AssociatedTypeDecl struct {
	At   Position
	Name string
	Type TypeRef
}

type ImplDecl struct {
	At              Position
	Type            TypeRef
	Protocol        TypeRef
	TypeParams      []string
	TypeParamBounds []TypeParamBound
	AssociatedTypes []AssociatedTypeDecl
}

type FuncSigDecl struct {
	At              Position
	Name            string
	TypeParams      []string
	Async           bool
	ReturnType      TypeRef
	ReturnOwnership string
	Throws          TypeRef
	HasThrows       bool
	Params          []ParamDecl
	Uses            []string
	DefaultBody     []Stmt
	HasDefault      bool
}

type PrintStmt struct {
	At    Position
	Value Expr
}

func (s *PrintStmt) stmtNode() {}

func (s *PrintStmt) Pos() Position {
	return s.At
}

type ReturnStmt struct {
	At    Position
	Value Expr
}

func (s *ReturnStmt) stmtNode() {}

func (s *ReturnStmt) Pos() Position {
	return s.At
}

type ThrowStmt struct {
	At    Position
	Value Expr
}

func (s *ThrowStmt) stmtNode() {}

func (s *ThrowStmt) Pos() Position {
	return s.At
}

type DeferStmt struct {
	At   Position
	Body []Stmt
}

func (s *DeferStmt) stmtNode() {}

func (s *DeferStmt) Pos() Position {
	return s.At
}

type LetStmt struct {
	At      Position
	Name    string
	Type    TypeRef
	Mutable bool
	Const   bool
	Value   Expr
}

func (s *LetStmt) stmtNode() {}

func (s *LetStmt) Pos() Position {
	return s.At
}

type AssignStmt struct {
	At            Position
	Target        Expr
	Value         Expr
	Op            TokenType
	CompoundValue Expr
}

func (s *AssignStmt) stmtNode() {}

func (s *AssignStmt) Pos() Position {
	return s.At
}

type IfStmt struct {
	At       Position
	Cond     Expr
	Then     []Stmt
	Else     []Stmt
	Comptime bool `json:",omitempty"`
}

func (s *IfStmt) stmtNode() {}

func (s *IfStmt) Pos() Position {
	return s.At
}

type IfLetStmt struct {
	At         Position
	Name       string
	Pattern    Expr
	Value      Expr
	ValueLocal string
	Then       []Stmt
	Else       []Stmt
}

func (s *IfLetStmt) stmtNode() {}

func (s *IfLetStmt) Pos() Position {
	return s.At
}

type WhileStmt struct {
	At   Position
	Cond Expr
	Body []Stmt
}

func (s *WhileStmt) stmtNode() {}

func (s *WhileStmt) Pos() Position {
	return s.At
}

type BreakStmt struct {
	At Position
}

func (s *BreakStmt) stmtNode() {}

func (s *BreakStmt) Pos() Position {
	return s.At
}

type ContinueStmt struct {
	At Position
}

func (s *ContinueStmt) stmtNode() {}

func (s *ContinueStmt) Pos() Position {
	return s.At
}

type ForRangeStmt struct {
	At            Position
	Name          string
	Start         Expr
	End           Expr
	Iterable      Expr
	IterableLocal string
	IndexLocal    string
	EndLocal      string
	Body          []Stmt
}

func (s *ForRangeStmt) stmtNode() {}

func (s *ForRangeStmt) Pos() Position {
	return s.At
}

type MatchStmt struct {
	At             Position
	Value          Expr
	ScrutineeLocal string
	Cases          []MatchCase
}

func (s *MatchStmt) stmtNode() {}

func (s *MatchStmt) Pos() Position {
	return s.At
}

type MatchCase struct {
	At              Position
	Pattern         Expr
	Guard           Expr
	Default         bool
	Body            []Stmt
	RequiresPayload bool
	PayloadArity    int
}

func (c *MatchCase) Pos() Position {
	return c.At
}

type MatchExpr struct {
	At             Position
	Value          Expr
	ScrutineeLocal string
	ResultLocal    string
	ResultType     string
	Cases          []MatchExprCase
}

func (e *MatchExpr) exprNode() {}

func (e *MatchExpr) Pos() Position {
	return e.At
}

type MatchExprCase struct {
	At              Position
	Pattern         Expr
	Guard           Expr
	Default         bool
	Value           Expr
	RequiresPayload bool
	PayloadArity    int
}

type CatchExpr struct {
	At          Position
	Call        Expr
	ErrorLocal  string
	ResultLocal string
	ErrorType   string
	ResultType  string
	Cases       []CatchExprCase
}

func (e *CatchExpr) exprNode() {}

func (e *CatchExpr) Pos() Position {
	return e.At
}

type CatchExprCase struct {
	At              Position
	Pattern         Expr
	Guard           Expr
	Default         bool
	Value           Expr
	RequiresPayload bool
	PayloadArity    int
}

type FreeStmt struct {
	At        Position
	Value     Expr
	Implicit  bool
	OwnerPath string
}

type DropStmt struct {
	At        Position
	Value     Expr
	OwnerPath string
}

func (s *DropStmt) stmtNode() {}

func (s *DropStmt) Pos() Position {
	return s.At
}

func (s *FreeStmt) stmtNode() {}

func (s *FreeStmt) Pos() Position {
	return s.At
}

type UnsafeStmt struct {
	At   Position
	Body []Stmt
}

func (s *UnsafeStmt) stmtNode() {}

func (s *UnsafeStmt) Pos() Position {
	return s.At
}

type IslandStmt struct {
	At   Position
	Size Expr
	Name string
	Body []Stmt
}

func (s *IslandStmt) stmtNode() {}

func (s *IslandStmt) Pos() Position {
	return s.At
}

type ExprStmt struct {
	At   Position
	Expr Expr
}

type ExpectStmt struct {
	At   Position
	Cond Expr
}

func (s *ExpectStmt) stmtNode() {}

func (s *ExpectStmt) Pos() Position {
	return s.At
}

func (s *ExprStmt) stmtNode() {}

func (s *ExprStmt) Pos() Position {
	return s.At
}

type NumberExpr struct {
	At      Position
	Literal IntegerLiteralV1
}

type FloatExpr struct {
	At       Position
	Bits     uint64
	F32      bool
	Explicit bool   `json:",omitempty"`
	Spelling string `json:"-"`
}

func (e *FloatExpr) exprNode() {}

func (e *FloatExpr) Pos() Position { return e.At }

type CharExpr struct {
	At    Position
	Value rune
}

func (e *CharExpr) exprNode() {}

func (e *CharExpr) Pos() Position { return e.At }

type UnitExpr struct {
	At Position
}

func (e *UnitExpr) exprNode() {}

func (e *UnitExpr) Pos() Position { return e.At }

func (e *NumberExpr) exprNode() {}

func (e *NumberExpr) Pos() Position {
	return e.At
}

// IntegerLiteralSuffixV1 records a source integer type without narrowing the magnitude.
type IntegerLiteralSuffixV1 uint8

const (
	IntegerLiteralSuffixNone IntegerLiteralSuffixV1 = iota
	IntegerLiteralSuffixI64
	IntegerLiteralSuffixU32
	IntegerLiteralSuffixI8
	IntegerLiteralSuffixI16
	IntegerLiteralSuffixI32
	IntegerLiteralSuffixU8
	IntegerLiteralSuffixU16
	IntegerLiteralSuffixU64
	IntegerLiteralSuffixISize
	IntegerLiteralSuffixUSize
)

var integerSuffixNames = [...]string{
	"", "i64", "u32", "i8", "i16", "i32", "u8", "u16", "u64", "isize", "usize",
}

func (s IntegerLiteralSuffixV1) String() string {
	if int(s) >= len(integerSuffixNames) {
		return ""
	}
	return integerSuffixNames[s]
}

// IntegerLiteralV1 is the target-independent integer literal AST. The source
// spelling is retained only so diagnostics can quote it; semantic and cache
// identities must use SemanticIdentity instead.
type IntegerLiteralV1 struct {
	BaseU8                             uint8
	MagnitudeU64                       uint64
	Suffix                             IntegerLiteralSuffixV1
	OriginalSpellingForDiagnosticsOnly string
}

type IntegerLiteralSemanticIdentityV1 struct {
	MagnitudeU64 uint64
	Suffix       IntegerLiteralSuffixV1
}

func (l IntegerLiteralV1) SemanticIdentity() IntegerLiteralSemanticIdentityV1 {
	return IntegerLiteralSemanticIdentityV1{
		MagnitudeU64: l.MagnitudeU64,
		Suffix:       l.Suffix,
	}
}

func (l IntegerLiteralV1) CanonicalSpelling() string {
	base := int(l.BaseU8)
	prefix := ""
	switch base {
	case 2:
		prefix = "0b"
	case 16:
		prefix = "0x"
	default:
		base = 10
	}
	return prefix + strconv.FormatUint(l.MagnitudeU64, base) + l.Suffix.String()
}

func NewDecimalNumberExpr(at Position, magnitude uint64) *NumberExpr {
	return &NumberExpr{
		At: at,
		Literal: IntegerLiteralV1{
			BaseU8:       10,
			MagnitudeU64: magnitude,
		},
	}
}

func (e *NumberExpr) Int32Value() (int32, bool) {
	if e == nil || e.Literal.Suffix != IntegerLiteralSuffixNone ||
		e.Literal.MagnitudeU64 > uint64(^uint32(0)>>1) {
		return 0, false
	}
	return int32(e.Literal.MagnitudeU64), true
}

func (e *NumberExpr) Int64Value() (int64, bool) {
	if e == nil || e.Literal.Suffix != IntegerLiteralSuffixNone ||
		e.Literal.MagnitudeU64 > uint64(^uint64(0)>>1) {
		return 0, false
	}
	return int64(e.Literal.MagnitudeU64), true
}

func (e *NumberExpr) IsUnsuffixedMagnitude(magnitude uint64) bool {
	return e != nil && e.Literal.Suffix == IntegerLiteralSuffixNone &&
		e.Literal.MagnitudeU64 == magnitude
}

type BoolLitExpr struct {
	At    Position
	Value bool
}

func (e *BoolLitExpr) exprNode() {}

func (e *BoolLitExpr) Pos() Position {
	return e.At
}

type NoneLitExpr struct {
	At Position
}

func (e *NoneLitExpr) exprNode() {}

func (e *NoneLitExpr) Pos() Position {
	return e.At
}

type SomePatternExpr struct {
	At   Position
	Name string
}

func (e *SomePatternExpr) exprNode() {}

func (e *SomePatternExpr) Pos() Position {
	return e.At
}

type EnumCasePatternExpr struct {
	At           Position
	TypeName     string
	CaseName     string
	Bindings     []string
	HasPayload   bool
	EnumType     string
	EnumOrdinal  int32
	PayloadSlots []int
}

func (e *EnumCasePatternExpr) exprNode() {}

func (e *EnumCasePatternExpr) Pos() Position {
	return e.At
}

type IdentExpr struct {
	At   Position
	Name string
}

func (e *IdentExpr) exprNode() {}

func (e *IdentExpr) Pos() Position {
	return e.At
}

type BinaryExpr struct {
	At    Position
	Op    TokenType
	Left  Expr
	Right Expr
}

func (e *BinaryExpr) exprNode() {}

func (e *BinaryExpr) Pos() Position {
	return e.At
}

type UnaryExpr struct {
	At Position
	Op TokenType
	X  Expr
}

func (e *UnaryExpr) exprNode() {}

func (e *UnaryExpr) Pos() Position {
	return e.At
}

type TryExpr struct {
	At Position
	X  Expr
}

func (e *TryExpr) exprNode() {}

func (e *TryExpr) Pos() Position {
	return e.At
}

type AwaitExpr struct {
	At Position
	X  Expr
}

func (e *AwaitExpr) exprNode() {}

func (e *AwaitExpr) Pos() Position {
	return e.At
}

type CallExpr struct {
	At           Position
	Name         string
	TypeArgs     []TypeRef
	Args         []Expr
	ArgLabels    []string
	ResolvedType string
}

// CastCall is the internal name for 'as'. Its one type argument is the
// destination, and its one value argument is the operand.
const CastCall = "<as>"

const AddressOfCall = "<address-of>"

// TypeMemberCall marks type arguments that apply to a static receiver.
const TypeMemberCall = "<type-member>."

func (e *CallExpr) exprNode() {}

func (e *CallExpr) Pos() Position {
	return e.At
}

type ClosureExpr struct {
	At       Position
	Name     string
	Decl     *FuncDecl
	Captures []ClosureCapture
}

func (e *ClosureExpr) exprNode() {}

func (e *ClosureExpr) Pos() Position {
	return e.At
}

type ClosureCapture struct {
	At      Position
	Name    string
	Type    TypeRef
	Mutable bool
}

type StructLitExpr struct {
	At     Position
	Type   TypeRef
	Fields []StructFieldInit
}

func (e *StructLitExpr) exprNode() {}

func (e *StructLitExpr) Pos() Position {
	return e.At
}

type StructFieldInit struct {
	At    Position
	Name  string
	Value Expr
}

type StringLitExpr struct {
	At    Position
	Value []byte
}

func (e *StringLitExpr) exprNode() {}

func (e *StringLitExpr) Pos() Position {
	return e.At
}

type FieldAccessExpr struct {
	At          Position
	Base        Expr
	Field       string
	EnumType    string
	EnumOrdinal int32
}

func (e *FieldAccessExpr) exprNode() {}

func (e *FieldAccessExpr) Pos() Position {
	return e.At
}

type IndexExpr struct {
	At    Position
	Base  Expr
	Index Expr
}

func (e *IndexExpr) exprNode() {}

func (e *IndexExpr) Pos() Position {
	return e.At
}

func FormatPos(pos Position) string {
	if pos.File != "" {
		return pos.File + ":" + itoa(pos.Line) + ":" + itoa(pos.Col)
	}
	return "line " + itoa(pos.Line) + ":" + itoa(pos.Col)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := false
	if v < 0 {
		neg = true
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
