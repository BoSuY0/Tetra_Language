package frontend

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ---- ast.go ----

type Position struct {
	File string
	Line int
	Col  int
}

type FileAST struct {
	Path           string
	Src            []byte
	Module         string
	InterfaceHash  string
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
	Extern               string `json:",omitempty"`
	Variadic             bool   `json:",omitempty"`
	ExportName           string
	SurfaceTextIntrinsic string
	Driver               DriverAttributes `json:",omitzero"`
	Public               bool
	Synthetic            bool
	Closure              bool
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
)

type TypeRef struct {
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
	At   Position
	Cond Expr
	Then []Stmt
	Else []Stmt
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

func (e *FloatExpr) exprNode()     {}
func (e *FloatExpr) Pos() Position { return e.At }

type CharExpr struct {
	At    Position
	Value rune
}

func (e *CharExpr) exprNode()     {}
func (e *CharExpr) Pos() Position { return e.At }

type UnitExpr struct {
	At Position
}

func (e *UnitExpr) exprNode()     {}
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

// ---- diagnostics.go ----

const DiagnosticCodeParse = "TETRA0001"
const DiagnosticCodeSurfaceTextSealedV1 = "TETRA2704"

type Diagnostic struct {
	Code     string
	Message  string
	File     string
	Line     int
	Column   int
	Severity string
	Hint     string
}

type DiagnosticError struct {
	Info Diagnostic
}

func (e *DiagnosticError) Error() string {
	if e.Info.Line > 0 && e.Info.Column > 0 {
		pos := Position{File: e.Info.File, Line: e.Info.Line, Col: e.Info.Column}
		return FormatPos(pos) + ": " + e.Info.Message
	}
	return e.Info.Message
}

func (e *DiagnosticError) Diagnostic() Diagnostic {
	info := e.Info
	if info.Code == "" {
		info.Code = DiagnosticCodeParse
	}
	if info.Severity == "" {
		info.Severity = "error"
	}
	return info
}

func DiagnosticForError(err error) (Diagnostic, bool) {
	var provider interface {
		Diagnostic() Diagnostic
	}
	if errors.As(err, &provider) {
		return provider.Diagnostic(), true
	}
	return Diagnostic{}, false
}

func diagnosticErrorf(pos Position, format string, args ...interface{}) error {
	msg := fmt.Sprintf(format, args...)
	return &DiagnosticError{Info: Diagnostic{
		Code:     DiagnosticCodeParse,
		Message:  msg,
		File:     pos.File,
		Line:     pos.Line,
		Column:   pos.Col,
		Severity: "error",
		Hint:     hintForDiagnosticMessage(msg),
	}}
}

func diagnosticCodeErrorf(code string, pos Position, format string, args ...interface{}) error {
	msg := fmt.Sprintf(format, args...)
	return &DiagnosticError{Info: Diagnostic{
		Code: code, Message: msg, File: pos.File, Line: pos.Line, Column: pos.Col,
		Severity: "error", Hint: hintForDiagnosticMessage(msg),
	}}
}

func hintForDiagnosticMessage(msg string) string {
	switch {
	case strings.Contains(msg, "planned feature"):
		return ("Use the supported v1.0 syntax surface, or keep this source " +
			"behind a later-release feature gate.")
	case strings.Contains(msg, "capsule requires at least one metadata entry"):
		return ("Add at least one metadata entry inside the capsule block, for " +
			"example: id: \"tetra://app\".")
	case strings.Contains(msg, "expected indented block after ':'"):
		return "Indent the block under the preceding ':' with spaces."
	case strings.Contains(msg, "tabs are not supported in Flow indentation"):
		return "Replace tabs with spaces in Flow-indented blocks."
	case strings.Contains(msg, "invalid UTF-8 encoding"):
		return "Save the source as UTF-8 before parsing."
	case strings.Contains(msg, "inline comments are not supported"):
		return "Move the comment to its own line before formatting."
	case strings.HasPrefix(msg, "expected "):
		return "Check the nearby syntax and token order."
	default:
		return ""
	}
}

// ---- flow.go ----

var errFlowTab = errors.New("tabs are not supported in Flow indentation")

type flowBridgeOptions struct {
	rewriteFuncKeyword bool
	rewriteLetKeyword  bool
	wrapIfWhileCond    bool
	locations          *flowSourceLocations
	rawSource          []byte
}

func canonicalizeFlowSyntax(
	src []byte,
	rawSource []byte,
	filename string,
	locations *flowSourceLocations,
) ([]byte, error) {
	return bridgeFlowSyntax(src, filename, flowBridgeOptions{
		locations: locations,
		rawSource: rawSource,
	})
}

// NormalizeFlowForMigration rewrites supported Flow syntax into migration
// compatibility form (fun/val keywords and wrapped control-flow conditions).
//
// This is not used by canonical parse paths; keep it for explicit migration
// tooling only.
func NormalizeFlowForMigration(src []byte, filename string) ([]byte, error) {
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return nil, err
	}
	return normalizeFlowSyntax(masked, src, filename)
}

func normalizeFlowSyntax(src []byte, rawSource []byte, filename string) ([]byte, error) {
	return bridgeFlowSyntax(src, filename, flowBridgeOptions{
		rewriteFuncKeyword: true,
		rewriteLetKeyword:  true,
		wrapIfWhileCond:    true,
		rawSource:          rawSource,
	})
}

func bridgeFlowSyntax(
	src []byte,
	filename string,
	opts flowBridgeOptions,
) ([]byte, error) {
	if !looksLikeFlowSyntax(src) {
		return src, nil
	}

	lines := strings.Split(string(src), "\n")
	var rawLines []string
	if opts.rawSource != nil {
		rawLines = strings.Split(string(opts.rawSource), "\n")
	}
	if opts.locations != nil {
		opts.locations.file = filename
		opts.locations.linePrefixes = make([]int, len(lines))
		opts.locations.closingSources = make([]Position, len(lines))
		opts.locations.eof = newLexer(src, filename).posForOffset(len(src))
	}
	var out bytes.Buffer
	type flowBlock struct {
		indent int
		kind   string
	}
	var blocks []flowBlock
	pendingBlockIndent := -1
	pendingBlockKind := ""
	literalOpens, literalContinues := literalLines(src)
	for lineNo, line := range lines {
		if literalContinues[lineNo] {
			out.WriteString(line)
			out.WriteByte('\n')
			continue
		}
		trimmedRight := strings.TrimRight(line, " \t\r")
		content := strings.TrimSpace(trimmedRight)
		if content == "" {
			out.WriteByte('\n')
			continue
		}
		sourceIndent, col, err := flowIndent(line)
		if err != nil {
			return nil, diagnosticErrorf(
				Position{File: filename, Line: lineNo + 1, Col: col},
				"%s", err,
			)
		}
		indent := sourceIndent
		if lineNo < len(rawLines) {
			indent, col, err = flowIndent(rawLines[lineNo])
			if err != nil {
				return nil, diagnosticErrorf(
					Position{File: filename, Line: lineNo + 1, Col: col},
					"%s", err,
				)
			}
		}
		if strings.HasPrefix(content, "//") {
			out.WriteString(content)
			out.WriteByte('\n')
			continue
		}
		if pendingBlockIndent >= 0 {
			if !(isCaseBlockKind(
				pendingBlockKind,
			) && indent == pendingBlockIndent && strings.HasPrefix(
				content,
				"case ",
			)) &&
				indent <= pendingBlockIndent {
				return nil, diagnosticErrorf(
					Position{File: filename, Line: lineNo + 1, Col: 1},
					"expected indented block after ':'",
				)
			}
			pendingBlockIndent = -1
			pendingBlockKind = ""
		}
		for len(blocks) > 0 {
			top := blocks[len(blocks)-1]
			if strings.HasPrefix(content, "case ") && isCaseBlockKind(top.kind) &&
				indent == top.indent {
				break
			}
			if indent > top.indent {
				break
			}
			out.WriteString("} ")
			if opts.locations != nil {
				opts.locations.linePrefixes[lineNo] += 2
				opts.locations.closingSources[lineNo] = opts.locations.lastSource
			}
			blocks = blocks[:len(blocks)-1]
		}

		if literalOpens[lineNo] {
			content = strings.TrimLeft(line, " \t")
		}
		content = flowRewriteLine(content, opts)
		if !literalOpens[lineNo] && strings.HasSuffix(content, ":") {
			header := strings.TrimSpace(strings.TrimSuffix(content, ":"))
			content = flowRewriteBlockHeader(header, opts) + " {"
			kind := flowBlockKind(header)
			blocks = append(blocks, flowBlock{indent: indent, kind: kind})
			pendingBlockIndent = indent
			pendingBlockKind = kind
		}
		out.WriteString(strings.Repeat(" ", sourceIndent))
		out.WriteString(content)
		out.WriteByte('\n')
		if opts.locations != nil {
			opts.locations.lastSource = Position{File: filename, Line: lineNo + 1, Col: sourceIndent + 1}
		}
	}
	if pendingBlockIndent >= 0 {
		return nil, diagnosticErrorf(
			Position{File: filename, Line: len(lines), Col: 1},
			"expected indented block after ':'",
		)
	}
	for len(blocks) > 0 {
		out.WriteString("}\n")
		blocks = blocks[:len(blocks)-1]
	}
	return out.Bytes(), nil
}

func looksLikeFlowSyntax(src []byte) bool {
	for line := range strings.SplitSeq(string(src), "\n") {
		content := strings.TrimSpace(line)
		if content == "" || strings.HasPrefix(content, "//") {
			continue
		}
		header := strings.TrimPrefix(content, "pub ")
		if strings.HasPrefix(header, "extern ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "func ") ||
			strings.HasPrefix(header, "async func ") {
			return true
		}
		if strings.HasPrefix(header, "struct ") && strings.HasSuffix(header, ":") {
			return true
		}
		if (strings.HasPrefix(header, "repr(") || strings.HasPrefix(header, "union ")) &&
			strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "enum ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "extension ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "protocol ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "actor ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "state ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "view ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(header, "capsule ") && strings.HasSuffix(header, ":") {
			return true
		}
		if strings.HasPrefix(content, "command ") && strings.HasSuffix(content, ":") {
			return true
		}
		if strings.HasPrefix(content, "impl ") {
			return true
		}
		if strings.HasPrefix(content, "test ") && strings.HasSuffix(content, ":") {
			return true
		}
	}
	return false
}

func flowIndent(line string) (int, int, error) {
	indent := 0
	col := 1
	for _, r := range line {
		switch r {
		case ' ':
			indent++
		case '\t':
			return 0, col, errFlowTab
		default:
			return indent, col, nil
		}
		col++
	}
	return indent, col, nil
}

func flowRewriteLine(content string, opts flowBridgeOptions) string {
	if opts.rewriteFuncKeyword && strings.HasPrefix(content, "func ") {
		return "fun " + strings.TrimPrefix(content, "func ")
	}
	if opts.rewriteFuncKeyword && strings.HasPrefix(content, "async func ") {
		return "async fun " + strings.TrimPrefix(content, "async func ")
	}
	if opts.rewriteLetKeyword && strings.HasPrefix(content, "let ") {
		return "val " + strings.TrimPrefix(content, "let ")
	}
	return content
}

func flowRewriteBlockHeader(header string, opts flowBridgeOptions) string {
	if !opts.wrapIfWhileCond {
		return header
	}
	switch {
	case strings.HasPrefix(header, "if let "):
		return header
	case strings.HasPrefix(header, "else if let "):
		return header
	case strings.HasPrefix(header, "else if "):
		cond := strings.TrimSpace(strings.TrimPrefix(header, "else if "))
		if strings.HasPrefix(cond, "(") {
			return "else if " + cond
		}
		return "else if (" + cond + ")"
	case strings.HasPrefix(header, "if "):
		cond := strings.TrimSpace(strings.TrimPrefix(header, "if "))
		if strings.HasPrefix(cond, "(") {
			return "if " + cond
		}
		return "if (" + cond + ")"
	case strings.HasPrefix(header, "while "):
		cond := strings.TrimSpace(strings.TrimPrefix(header, "while "))
		if strings.HasPrefix(cond, "(") {
			return "while " + cond
		}
		return "while (" + cond + ")"
	case header == "else":
		return "else"
	default:
		return header
	}
}

func flowBlockKind(header string) string {
	header = strings.TrimPrefix(header, "pub ")
	switch {
	case strings.HasPrefix(header, "match "):
		return "match"
	case strings.Contains(header, " = match "):
		return "match"
	case strings.HasPrefix(header, "return match "):
		return "match"
	case strings.HasPrefix(header, "catch "):
		return "catch"
	case strings.Contains(header, " = catch "):
		return "catch"
	case strings.HasPrefix(header, "return catch "):
		return "catch"
	case strings.HasPrefix(header, "case "):
		return "case"
	default:
		return "block"
	}
}

func isCaseBlockKind(kind string) bool {
	return kind == "match" || kind == "catch"
}

// ---- lexer.go ----

type TokenType int

const (
	TokenEOF TokenType = iota
	TokenIdent
	TokenNumber
	TokenString
	TokenFn
	TokenFun
	TokenLet
	TokenVar
	TokenVal
	TokenConst
	TokenModule
	TokenImport
	TokenPub
	TokenAs
	TokenUses
	TokenStruct
	TokenIf
	TokenElse
	TokenWhile
	TokenFor
	TokenIn
	TokenEnum
	TokenCase
	TokenMatch
	TokenTrue
	TokenFalse
	TokenNone
	TokenThrows
	TokenTry
	TokenThrow
	TokenCatch
	TokenAsync
	TokenAwait
	TokenBreak
	TokenContinue
	TokenReturn
	TokenPrint
	TokenFree
	TokenUnsafe
	TokenTest
	TokenExpect
	TokenAt
	TokenArrow
	TokenColon
	TokenAssign
	TokenEqEq
	TokenPlus
	TokenMinus
	TokenLess
	TokenComma
	TokenDot
	TokenLBracket
	TokenRBracket
	TokenLParen
	TokenRParen
	TokenLBrace
	TokenRBrace
	TokenSemicolon
	TokenStar
	TokenSlash
	TokenPercent
	TokenGreater
	TokenGreaterEq
	TokenLessEq
	TokenBangEq
	TokenAmpAmp
	TokenPipePipe
	TokenBang
	TokenRangeUntil
	TokenQuestion
	TokenFloat
	TokenChar
	TokenAmp
	TokenPipe
	TokenCaret
	TokenTilde
	TokenShiftLeft
	TokenShiftRight
	TokenRangeInclusive
	TokenEllipsis
)

type token struct {
	typ         TokenType
	pos         Position
	lit         string
	str         []byte
	integer     IntegerLiteralV1
	float       FloatExpr
	character   rune
	startOffset int
	endOffset   int
}

type lexer struct {
	src           []byte
	idx           int
	line          int
	col           int
	file          string
	utf8Checked   bool
	flowLocations *flowSourceLocations
}

func newLexer(src []byte, file string) *lexer {
	return &lexer{src: src, line: 1, col: 1, file: file}
}

func (l *lexer) nextToken() (token, error) {
	if err := l.checkUTF8(); err != nil {
		return token{}, err
	}
	if err := l.skipSpaceAndComments(); err != nil {
		return token{}, err
	}
	if l.idx >= len(l.src) {
		return token{typ: TokenEOF, pos: l.pos()}, nil
	}

	ch := l.peek()
	pos := l.pos()

	if ch == '"' || ch == '\'' || ch == '`' || ch == 'r' && l.peekNext() == '"' {
		return l.readQuoted()
	}

	if isIdentStart(ch) {
		start := l.idx
		l.advance()
		for l.idx < len(l.src) && isIdentPart(l.peek()) {
			l.advance()
		}
		lit := string(l.src[start:l.idx])
		switch lit {
		case "fn":
			return token{typ: TokenFn, pos: pos, lit: lit}, nil
		case "fun":
			return token{typ: TokenFun, pos: pos, lit: lit}, nil
		case "let":
			return token{typ: TokenLet, pos: pos, lit: lit}, nil
		case "var":
			return token{typ: TokenVar, pos: pos, lit: lit}, nil
		case "val":
			return token{typ: TokenVal, pos: pos, lit: lit}, nil
		case "const":
			return token{typ: TokenConst, pos: pos, lit: lit}, nil
		case "module":
			return token{typ: TokenModule, pos: pos, lit: lit}, nil
		case "import":
			return token{typ: TokenImport, pos: pos, lit: lit}, nil
		case "pub":
			return token{typ: TokenPub, pos: pos, lit: lit}, nil
		case "as":
			return token{typ: TokenAs, pos: pos, lit: lit}, nil
		case "uses":
			return token{typ: TokenUses, pos: pos, lit: lit}, nil
		case "struct":
			return token{typ: TokenStruct, pos: pos, lit: lit}, nil
		case "func":
			return token{typ: TokenFun, pos: pos, lit: lit}, nil
		case "if":
			return token{typ: TokenIf, pos: pos, lit: lit}, nil
		case "else":
			return token{typ: TokenElse, pos: pos, lit: lit}, nil
		case "while":
			return token{typ: TokenWhile, pos: pos, lit: lit}, nil
		case "for":
			return token{typ: TokenFor, pos: pos, lit: lit}, nil
		case "in":
			return token{typ: TokenIn, pos: pos, lit: lit}, nil
		case "enum":
			return token{typ: TokenEnum, pos: pos, lit: lit}, nil
		case "case":
			return token{typ: TokenCase, pos: pos, lit: lit}, nil
		case "match":
			return token{typ: TokenMatch, pos: pos, lit: lit}, nil
		case "true":
			return token{typ: TokenTrue, pos: pos, lit: lit}, nil
		case "false":
			return token{typ: TokenFalse, pos: pos, lit: lit}, nil
		case "none":
			return token{typ: TokenNone, pos: pos, lit: lit}, nil
		case "throws":
			return token{typ: TokenThrows, pos: pos, lit: lit}, nil
		case "try":
			return token{typ: TokenTry, pos: pos, lit: lit}, nil
		case "throw":
			return token{typ: TokenThrow, pos: pos, lit: lit}, nil
		case "catch":
			return token{typ: TokenCatch, pos: pos, lit: lit}, nil
		case "async":
			return token{typ: TokenAsync, pos: pos, lit: lit}, nil
		case "await":
			return token{typ: TokenAwait, pos: pos, lit: lit}, nil
		case "break":
			return token{typ: TokenBreak, pos: pos, lit: lit}, nil
		case "continue":
			return token{typ: TokenContinue, pos: pos, lit: lit}, nil
		case "return":
			return token{typ: TokenReturn, pos: pos, lit: lit}, nil
		case "print":
			return token{typ: TokenPrint, pos: pos, lit: lit}, nil
		case "free":
			return token{typ: TokenFree, pos: pos, lit: lit}, nil
		case "unsafe":
			return token{typ: TokenUnsafe, pos: pos, lit: lit}, nil
		case "test":
			return token{typ: TokenTest, pos: pos, lit: lit}, nil
		case "expect":
			return token{typ: TokenExpect, pos: pos, lit: lit}, nil
		default:
			return token{typ: TokenIdent, pos: pos, lit: lit}, nil
		}
	}

	if isDigit(ch) {
		return l.readNumber(pos)
	}

	switch ch {
	case '-':
		if l.peekNext() == '>' {
			l.advance()
			l.advance()
			return token{typ: TokenArrow, pos: pos, lit: "->"}, nil
		}
		l.advance()
		return token{typ: TokenMinus, pos: pos, lit: "-"}, nil
	case '+':
		l.advance()
		return token{typ: TokenPlus, pos: pos, lit: "+"}, nil
	case ':':
		l.advance()
		return token{typ: TokenColon, pos: pos, lit: ":"}, nil
	case '=':
		if l.peekNext() == '=' {
			l.advance()
			l.advance()
			return token{typ: TokenEqEq, pos: pos, lit: "=="}, nil
		}
		l.advance()
		return token{typ: TokenAssign, pos: pos, lit: "="}, nil
	case '<':
		if l.peekNext() == '<' {
			l.advance()
			l.advance()
			return token{typ: TokenShiftLeft, pos: pos, lit: "<<"}, nil
		}
		if l.peekNext() == '=' {
			l.advance()
			l.advance()
			return token{typ: TokenLessEq, pos: pos, lit: "<="}, nil
		}
		l.advance()
		return token{typ: TokenLess, pos: pos, lit: "<"}, nil
	case ',':
		l.advance()
		return token{typ: TokenComma, pos: pos, lit: ","}, nil
	case '.':
		if l.peekNext() == '.' && l.idx+2 < len(l.src) {
			switch l.src[l.idx+2] {
			case '<', '=', '.':
				literal := string(l.src[l.idx : l.idx+3])
				kind := TokenRangeUntil
				if literal == "..=" {
					kind = TokenRangeInclusive
				} else if literal == "..." {
					kind = TokenEllipsis
				}
				l.advance()
				l.advance()
				l.advance()
				return token{typ: kind, pos: pos, lit: literal}, nil
			}
		}
		l.advance()
		return token{typ: TokenDot, pos: pos, lit: "."}, nil
	case '[':
		l.advance()
		return token{typ: TokenLBracket, pos: pos, lit: "["}, nil
	case ']':
		l.advance()
		return token{typ: TokenRBracket, pos: pos, lit: "]"}, nil
	case '(':
		l.advance()
		return token{typ: TokenLParen, pos: pos, lit: "("}, nil
	case ')':
		l.advance()
		return token{typ: TokenRParen, pos: pos, lit: ")"}, nil
	case '{':
		l.advance()
		return token{typ: TokenLBrace, pos: pos, lit: "{"}, nil
	case '}':
		l.advance()
		return token{typ: TokenRBrace, pos: pos, lit: "}"}, nil
	case ';':
		l.advance()
		return token{typ: TokenSemicolon, pos: pos, lit: ";"}, nil
	case '@':
		l.advance()
		return token{typ: TokenAt, pos: pos, lit: "@"}, nil
	case '*':
		l.advance()
		return token{typ: TokenStar, pos: pos, lit: "*"}, nil
	case '/':
		l.advance()
		return token{typ: TokenSlash, pos: pos, lit: "/"}, nil
	case '%':
		l.advance()
		return token{typ: TokenPercent, pos: pos, lit: "%"}, nil
	case '?':
		l.advance()
		return token{typ: TokenQuestion, pos: pos, lit: "?"}, nil
	case '>':
		if l.peekNext() == '>' {
			l.advance()
			l.advance()
			return token{typ: TokenShiftRight, pos: pos, lit: ">>"}, nil
		}
		if l.peekNext() == '=' {
			l.advance()
			l.advance()
			return token{typ: TokenGreaterEq, pos: pos, lit: ">="}, nil
		}
		l.advance()
		return token{typ: TokenGreater, pos: pos, lit: ">"}, nil
	case '!':
		if l.peekNext() == '=' {
			l.advance()
			l.advance()
			return token{typ: TokenBangEq, pos: pos, lit: "!="}, nil
		}
		l.advance()
		return token{typ: TokenBang, pos: pos, lit: "!"}, nil
	case '&':
		l.advance()
		if l.peek() == '&' {
			l.advance()
			return token{typ: TokenAmpAmp, pos: pos, lit: "&&"}, nil
		}
		return token{typ: TokenAmp, pos: pos, lit: "&"}, nil
	case '|':
		l.advance()
		if l.peek() == '|' {
			l.advance()
			return token{typ: TokenPipePipe, pos: pos, lit: "||"}, nil
		}
		return token{typ: TokenPipe, pos: pos, lit: "|"}, nil
	case '^':
		l.advance()
		return token{typ: TokenCaret, pos: pos, lit: "^"}, nil
	case '~':
		l.advance()
		return token{typ: TokenTilde, pos: pos, lit: "~"}, nil
	default:
		return token{}, l.errorf(pos, "unexpected character: %q", ch)
	}
}

func (l *lexer) checkUTF8() error {
	if l.utf8Checked {
		return nil
	}
	l.utf8Checked = true
	if utf8.Valid(l.src) {
		return nil
	}
	for idx := 0; idx < len(l.src); {
		r, size := utf8.DecodeRune(l.src[idx:])
		if r == utf8.RuneError && size == 1 {
			return l.errorf(l.posForOffset(idx), "invalid UTF-8 encoding")
		}
		idx += size
	}
	return nil
}

func (l *lexer) readIntegerLiteral(pos Position) (token, error) {
	start := l.idx
	for l.idx < len(l.src) && isIntegerLiteralCandidate(l.peek()) {
		l.advance()
	}
	spelling := string(l.src[start:l.idx])
	if strings.HasPrefix(spelling, "0X") || strings.HasPrefix(spelling, "0B") {
		return token{}, l.errorf(
			pos,
			"integer literal %q prefix must be lowercase 0x or 0b",
			spelling,
		)
	}

	base := uint8(10)
	digitKind := "decimal"
	digitsAndSuffix := spelling
	if strings.HasPrefix(spelling, "0x") {
		base = 16
		digitKind = "hexadecimal"
		digitsAndSuffix = spelling[2:]
	} else if strings.HasPrefix(spelling, "0b") {
		base = 2
		digitKind = "binary"
		digitsAndSuffix = spelling[2:]
	}

	suffix := IntegerLiteralSuffixNone
	digits := digitsAndSuffix
	lower := strings.ToLower(digitsAndSuffix)
	for i, name := range integerSuffixNames[1:] {
		if strings.HasSuffix(digitsAndSuffix, name) {
			suffix = IntegerLiteralSuffixV1(i + 1)
			digits = strings.TrimSuffix(digitsAndSuffix, name)
			break
		}
		if strings.HasSuffix(lower, name) {
			return token{}, l.errorf(
				pos,
				"integer literal %q suffix must be lowercase %s",
				spelling, name,
			)
		}
	}

	if digits == "" {
		return token{}, l.errorf(
			pos,
			"integer literal %q requires at least one %s digit",
			spelling,
			digitKind,
		)
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] == '_' {
			if i == 0 || i+1 == len(digits) || !integerDigitValidForBase(digits[i-1], base) ||
				!integerDigitValidForBase(digits[i+1], base) {
				return token{}, l.errorf(pos, "digit separator must appear between digits in %q", spelling)
			}
			continue
		}
		if integerDigitValidForBase(digits[i], base) {
			continue
		}
		invalidTail := digits[i:]
		if isASCIIAlpha(digits[i]) &&
			(base == 10 || (i > 0 && len(invalidTail) > 1)) {
			return token{}, l.errorf(
				pos,
				"invalid integer literal suffix %q in %q",
				invalidTail,
				spelling,
			)
		}
		return token{}, l.errorf(
			pos,
			"invalid %s digit %q in integer literal %q",
			digitKind,
			digits[i],
			spelling,
		)
	}

	magnitude, err := strconv.ParseUint(strings.ReplaceAll(digits, "_", ""), int(base), 64)
	if err != nil {
		if numErr, ok := err.(*strconv.NumError); ok && numErr.Err == strconv.ErrRange {
			return token{}, l.errorf(
				pos,
				"integer literal %q exceeds UINT64_MAX",
				spelling,
			)
		}
		return token{}, l.errorf(pos, "invalid integer literal %q", spelling)
	}
	literal := IntegerLiteralV1{
		BaseU8:                             base,
		MagnitudeU64:                       magnitude,
		Suffix:                             suffix,
		OriginalSpellingForDiagnosticsOnly: spelling,
	}
	return token{
		typ:         TokenNumber,
		pos:         pos,
		lit:         spelling,
		integer:     literal,
		startOffset: start,
		endOffset:   l.idx,
	}, nil
}

// IntegerLiteralCacheIdentityV1 removes spelling and base choices from the
// source preimage used by compiler caches while preserving every non-literal
// byte. It deliberately uses decimal semantic identities, not formatter
// spellings, because base is a presentation choice.
func IntegerLiteralCacheIdentityV1(src []byte, filename string) ([]byte, error) {
	l := newLexer(src, filename)
	var out bytes.Buffer
	cursor := 0
	for {
		tok, err := l.nextToken()
		if err != nil {
			return nil, err
		}
		if tok.typ == TokenEOF {
			break
		}
		if tok.typ != TokenNumber {
			continue
		}
		if tok.startOffset < cursor || tok.endOffset < tok.startOffset ||
			tok.endOffset > len(src) {
			return nil, diagnosticErrorf(
				tok.pos,
				"invalid integer literal cache-identity source span",
			)
		}
		out.Write(src[cursor:tok.startOffset])
		identity := tok.integer.SemanticIdentity()
		out.WriteString(strconv.FormatUint(identity.MagnitudeU64, 10))
		out.WriteString(identity.Suffix.String())
		cursor = tok.endOffset
	}
	out.Write(src[cursor:])
	return out.Bytes(), nil
}

func (l *lexer) skipSpaceAndComments() error {
	for {
		if l.idx >= len(l.src) {
			return nil
		}
		ch := l.peek()
		switch ch {
		case ' ', '\t', '\r':
			l.advance()
			continue
		case '\n':
			l.advance()
			continue
		case '/':
			span, ok, err := scanSourceComment(l.src, l.idx)
			if err != nil {
				return l.errorf(l.pos(), "%s", err)
			}
			if ok {
				for l.idx < span.End {
					l.advance()
				}
				continue
			}
		}
		return nil
	}
}

func (l *lexer) advance() byte {
	ch := l.src[l.idx]
	l.idx++
	if ch == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return ch
}

func (l *lexer) peek() byte {
	if l.idx >= len(l.src) {
		return 0
	}
	return l.src[l.idx]
}

func (l *lexer) peekNext() byte {
	if l.idx+1 >= len(l.src) {
		return 0
	}
	return l.src[l.idx+1]
}

func (l *lexer) pos() Position {
	if position := l.flowLocations.position(l.line, l.col, l.idx == len(l.src)); position.Line > 0 {
		return position
	}
	return Position{File: l.file, Line: l.line, Col: l.col}
}

func (l *lexer) posForOffset(offset int) Position {
	line := 1
	col := 1
	for i := 0; i < len(l.src) && i < offset; i++ {
		if l.src[i] == '\n' {
			line++
			col = 1
			continue
		}
		col++
	}
	return Position{File: l.file, Line: line, Col: col}
}

func (l *lexer) errorf(pos Position, format string, args ...interface{}) error {
	return diagnosticErrorf(pos, format, args...)
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIntegerLiteralCandidate(ch byte) bool {
	return isDigit(ch) || isASCIIAlpha(ch) || ch == '_'
}

func isASCIIAlpha(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func integerDigitValidForBase(ch byte, base uint8) bool {
	switch base {
	case 2:
		return ch == '0' || ch == '1'
	case 16:
		return isHexDigit(ch)
	default:
		return isDigit(ch)
	}
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || isDigit(ch)
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isHexDigit(ch byte) bool {
	return isDigit(ch) || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}

func hexValue(ch byte) byte {
	switch {
	case ch >= '0' && ch <= '9':
		return ch - '0'
	case ch >= 'a' && ch <= 'f':
		return ch - 'a' + 10
	case ch >= 'A' && ch <= 'F':
		return ch - 'A' + 10
	default:
		return 0
	}
}

// ---- parser.go ----

func Parse(src []byte) (*Program, error) {
	file, err := ParseFile(src, "")
	if err != nil {
		return nil, err
	}
	if file.Module != "" || len(file.Imports) > 0 || len(file.Globals) > 0 ||
		len(file.Capsules) > 0 {
		return nil, fmt.Errorf(
			"module/import/global/capsule declarations require ParseFile",
		)
	}
	return &Program{
		Capsules:     file.Capsules,
		Enums:        file.Enums,
		Structs:      file.Structs,
		States:       file.States,
		Views:        file.Views,
		Actors:       file.Actors,
		Protocols:    file.Protocols,
		TypeAliases:  file.TypeAliases,
		TargetGuards: file.TargetGuards,
		Extensions:   file.Extensions,
		Impls:        file.Impls,
		Funcs:        file.Funcs,
		Tests:        file.Tests,
	}, nil
}

func ParseFile(src []byte, filename string) (*FileAST, error) {
	return parseFileWithSourceLayout(src, src, filename)
}

func parseFileWithSourceLayout(src []byte, rawSource []byte, filename string) (*FileAST, error) {
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return nil, err
	}
	locations := &flowSourceLocations{}
	parseSrc, err := canonicalizeFlowSyntax(masked, rawSource, filename, locations)
	if err != nil {
		return nil, err
	}
	return parsePreparedSource(src, parseSrc, filename, locations)
}

// ParseFileDiagnostics performs limited top-level recovery for independent Flow
// declarations, then parses the remaining source.
func ParseFileDiagnostics(src []byte, filename string) (*FileAST, []Diagnostic) {
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return nil, []Diagnostic{diagnosticFromError(err)}
	}
	topLevel := sourceTopLevelLines(src)
	recovered, diagnostics := recoverTopLevelPlannedFeatures(masked, filename, topLevel)
	file, recoveredDiagnostics := parseFileDiagnosticsWithTopLevelRecovery(
		recovered,
		filename,
		src,
		topLevel,
	)
	diagnostics = append(diagnostics, recoveredDiagnostics...)
	sort.SliceStable(diagnostics, func(i, j int) bool {
		if diagnostics[i].Line != diagnostics[j].Line {
			return diagnostics[i].Line < diagnostics[j].Line
		}
		return diagnostics[i].Column < diagnostics[j].Column
	})
	if file != nil {
		file.Src = append([]byte(nil), src...)
	}
	return file, diagnostics
}

func ParseFileWithMigrationNormalization(
	src []byte,
	filename string,
) (*FileAST, error) {
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return nil, err
	}
	parseSrc, err := normalizeFlowSyntax(masked, src, filename)
	if err != nil {
		return nil, err
	}
	return parsePreparedSource(src, parseSrc, filename, nil)
}

func parsePreparedSource(
	raw []byte,
	parseSrc []byte,
	filename string,
	locations *flowSourceLocations,
) (*FileAST, error) {
	p, err := newParserWithLocations(parseSrc, filename, locations)
	if err != nil {
		return nil, err
	}
	file, err := p.parseFile()
	if err != nil {
		return nil, err
	}
	file.Path = filename
	file.Src = append([]byte(nil), raw...)
	if err := validateSurfaceTextIntrinsicModuleV1(file); err != nil {
		return nil, err
	}
	return file, nil
}

// TODO(Phase 2): Replace the text editor intrinsic registry, signatures, and
// parser annotation with declarations linked through the standard C FFI.
var surfaceTextIntrinsicNamesV1 = map[string]struct{}{
	"core.surface_text_open_v1":                   {},
	"core.surface_text_close_v1":                  {},
	"core.surface_text_state_v1":                  {},
	"core.surface_text_focus_v1":                  {},
	"core.surface_text_selection_v1":              {},
	"core.surface_text_move_v1":                   {},
	"core.surface_text_mutate_v1#INSERT":          {},
	"core.surface_text_mutate_v1#REPLACE":         {},
	"core.surface_text_mutate_v1#DELETE_BACKWARD": {},
	"core.surface_text_mutate_v1#DELETE_FORWARD":  {},
	"core.surface_text_mutate_v1#UNDO":            {},
	"core.surface_text_mutate_v1#REDO":            {},
	"core.surface_text_copy_utf8_v1":              {},
	"core.surface_text_layout_start_v1":           {},
	"core.surface_text_layout_poll_v1":            {},
	"core.surface_text_layout_cancel_v1":          {},
	"core.surface_text_input_apply_v1":            {},
	"core.surface_text_clipboard_v1#COPY":         {},
	"core.surface_text_clipboard_v1#CUT":          {},
	"core.surface_text_clipboard_v1#PASTE":        {},
}

type surfaceTextIntrinsicContractV1 struct {
	registry string
	name     string
	public   bool
	params   []string
	result   string
	uses     []string
}

var surfaceTextIntrinsicContractsV1 = []surfaceTextIntrinsicContractV1{
	{
		"core.surface_text_open_v1", "open", true,
		[]string{
			"window:borrow:surface.Surface", "initial_utf8:borrow:[]u8",
			"config::TextEditorConfig", "accessibility_name:borrow:String",
		},
		"TextOpenResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_close_v1", "close", true,
		[]string{"editor:consume:text.editor"}, "TextCloseResult",
		[]string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_state_v1", "state", true,
		[]string{"editor:borrow:text.editor"}, "TextStateResult", []string{"privacy"},
	},
	{
		"core.surface_text_focus_v1", "set_focus", true,
		[]string{"editor:inout:text.editor", "focused::Bool"}, "TextMutationResult",
		[]string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_selection_v1", "set_selection", true,
		[]string{"editor:inout:text.editor", "selection::TextSelection"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_move_v1", "move", true,
		[]string{"editor:inout:text.editor", "motion::TextMotion", "extend::Bool"},
		"TextMutationResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#INSERT", "insert", true,
		[]string{"editor:inout:text.editor", "utf8:borrow:[]u8"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#REPLACE", "replace", true,
		[]string{
			"editor:inout:text.editor", "selection::TextSelection", "utf8:borrow:[]u8",
		},
		"TextMutationResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#DELETE_BACKWARD", "delete_backward", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#DELETE_FORWARD", "delete_forward", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#UNDO", "undo", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_mutate_v1#REDO", "redo", true,
		[]string{"editor:inout:text.editor"}, "TextMutationResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_copy_utf8_v1", "copy_utf8", true,
		[]string{
			"editor:borrow:text.editor", "selection::TextSelection", "out:inout:[]u8",
		},
		"TextReadResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_layout_start_v1", "layout_start", true,
		[]string{"editor:inout:text.editor", "spec::TextLayoutSpec"}, "TextLayoutStartResult",
		[]string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_layout_poll_v1", "layout_poll", true,
		[]string{"editor:inout:text.editor", "job:consume:text.layout_job"},
		"TextLayoutPollResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_layout_cancel_v1", "layout_cancel", true,
		[]string{"editor:inout:text.editor", "job:consume:text.layout_job"},
		"TextMutationResult", []string{"effects.memory", "privacy"},
	},
	{
		"core.surface_text_input_apply_v1", "apply_input", false,
		[]string{"editor:inout:text.editor", "event:consume:text.input_event"}, "TextInputResult",
		[]string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_clipboard_v1#COPY", "clipboard_copy", true,
		[]string{"editor:inout:text.editor", "gesture:consume:surface.user_gesture"},
		"TextMutationResult", []string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_clipboard_v1#CUT", "clipboard_cut", true,
		[]string{"editor:inout:text.editor", "gesture:consume:surface.user_gesture"},
		"TextMutationResult", []string{"effects.memory", "capability", "io", "privacy"},
	},
	{
		"core.surface_text_clipboard_v1#PASTE", "clipboard_paste", true,
		[]string{"editor:inout:text.editor", "gesture:consume:surface.user_gesture"},
		"TextMutationResult", []string{"effects.memory", "capability", "io", "privacy"},
	},
}

func validateSurfaceTextIntrinsicModuleV1(file *FileAST) error {
	if file == nil {
		return nil
	}
	count := 0
	var position Position
	for _, fn := range file.Funcs {
		if fn == nil || fn.SurfaceTextIntrinsic == "" {
			continue
		}
		count++
		if position.Line == 0 {
			position = fn.Pos
		}
	}
	if count == 0 {
		return nil
	}
	canonicalSuffix := filepath.ToSlash(filepath.Join("lib", "core", "widgets", "text_editor.tetra"))
	cleanPath := filepath.ToSlash(filepath.Clean(file.Path))
	pathMatches := cleanPath == canonicalSuffix || strings.HasSuffix(cleanPath, "/"+canonicalSuffix)
	if file.Module != "lib.core.widgets.text_editor" || !pathMatches ||
		count != len(surfaceTextIntrinsicContractsV1) ||
		len(file.Funcs) != len(surfaceTextIntrinsicContractsV1) ||
		len(file.Imports) != 1 || file.Imports[0].Path != "lib.core.surface" ||
		file.Imports[0].Alias != "surface" || file.Imports[0].Public ||
		len(file.Imports[0].Items) != 0 ||
		len(file.Capsules)+len(file.States)+len(file.Views)+len(file.Actors)+
			len(file.Protocols)+len(file.Extensions)+len(file.Impls)+len(file.Globals)+
			len(file.Tests) != 0 {
		return diagnosticCodeErrorf(
			DiagnosticCodeSurfaceTextSealedV1,
			position,
			"sealed Surface Text intrinsic module identity or declaration count mismatch",
		)
	}
	seen := make(map[string]struct{}, len(surfaceTextIntrinsicContractsV1))
	for index, contract := range surfaceTextIntrinsicContractsV1 {
		function := file.Funcs[index]
		if _, duplicate := seen[function.SurfaceTextIntrinsic]; duplicate ||
			!surfaceTextFunctionMatchesContractV1(function, contract) {
			return diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				function.Pos,
				"sealed Surface Text intrinsic descriptor mismatch at declaration %d",
				index+1,
			)
		}
		seen[function.SurfaceTextIntrinsic] = struct{}{}
	}
	if absolute, err := filepath.Abs(file.Path); err == nil {
		if resolved, resolveErr := filepath.EvalSymlinks(absolute); resolveErr == nil &&
			filepath.Clean(resolved) != filepath.Clean(absolute) {
			return diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				position,
				"sealed Surface Text standard-library path resolves through a symlink",
			)
		}
	}
	return nil
}

// IsVerifiedSurfaceTextIntrinsicModuleV1 reports whether file is the exact
// sealed Surface Text standard-library source accepted by the parser.
func IsVerifiedSurfaceTextIntrinsicModuleV1(file *FileAST) bool {
	if file == nil {
		return false
	}
	for _, function := range file.Funcs {
		if function != nil && function.SurfaceTextIntrinsic != "" {
			return validateSurfaceTextIntrinsicModuleV1(file) == nil
		}
	}
	return false
}

func surfaceTextFunctionMatchesContractV1(
	function *FuncDecl,
	contract surfaceTextIntrinsicContractV1,
) bool {
	if function == nil || function.SurfaceTextIntrinsic != contract.registry ||
		function.Name != contract.name || function.Public != contract.public ||
		function.ExportName != "" || function.Async || function.HasThrows ||
		function.ReturnOwnership != "" || len(function.TypeParams) != 0 ||
		len(function.TypeParamBounds) != 0 || len(function.Body) != 0 ||
		surfaceTextTypeKeyV1(function.ReturnType) != contract.result ||
		len(function.Params) != len(contract.params) || len(function.Uses) != len(contract.uses) ||
		len(function.SemanticClauses) != 1 || function.SemanticClauses[0].Name != "privacy" ||
		function.SemanticClauses[0].Value != nil {
		return false
	}
	for index, parameter := range function.Params {
		got := parameter.Name + ":" + parameter.Ownership + ":" +
			surfaceTextTypeKeyV1(parameter.Type)
		if got != contract.params[index] {
			return false
		}
	}
	for index, use := range function.Uses {
		if use != contract.uses[index] {
			return false
		}
	}
	return true
}

func surfaceTextTypeKeyV1(reference TypeRef) string {
	switch reference.Kind {
	case TypeRefNamed:
		result := reference.Name
		if len(reference.TypeArgs) != 0 {
			arguments := make([]string, len(reference.TypeArgs))
			for index, argument := range reference.TypeArgs {
				arguments[index] = surfaceTextTypeKeyV1(argument)
			}
			result += "<" + strings.Join(arguments, ",") + ">"
		}
		return result
	case TypeRefSlice:
		if reference.Elem == nil {
			return ""
		}
		if HasGroupedCollectionElementV4(reference) {
			return "[](" + surfaceTextTypeKeyV1(*reference.Elem) + ")"
		}
		return "[]" + surfaceTextTypeKeyV1(*reference.Elem)
	case TypeRefArray:
		if reference.Elem == nil {
			return ""
		}
		if HasGroupedCollectionElementV4(reference) {
			return fmt.Sprintf("[%d](%s)", reference.Len, surfaceTextTypeKeyV1(*reference.Elem))
		}
		return fmt.Sprintf("[%d]%s", reference.Len, surfaceTextTypeKeyV1(*reference.Elem))
	case TypeRefOptional:
		if reference.Elem == nil {
			return ""
		}
		return surfaceTextTypeKeyV1(*reference.Elem) + "?"
	default:
		return ""
	}
}

type parser struct {
	allowUnitReturn       bool
	castType              bool
	l                     *lexer
	cur                   token
	peek                  token
	suppressStructLiteral bool
	closureSeq            int
	closureDecls          []*FuncDecl
}

func newParser(src []byte, filename string) (*parser, error) {
	return newParserWithLocations(src, filename, nil)
}

func newParserWithLocations(
	src []byte,
	filename string,
	locations *flowSourceLocations,
) (*parser, error) {
	l := newLexer(src, filename)
	l.flowLocations = locations
	p := &parser{l: l}
	tok, err := p.l.nextToken()
	if err != nil {
		return nil, err
	}
	p.cur = tok
	tok, err = p.l.nextToken()
	if err != nil {
		return nil, err
	}
	p.peek = tok
	return p, nil
}

func (p *parser) next() error {
	tok, err := p.l.nextToken()
	if err != nil {
		return err
	}
	p.cur = p.peek
	p.peek = tok
	return nil
}

func (p *parser) parseFile() (*FileAST, error) {
	file := &FileAST{}
	seenFunc := false
	seenStruct := false
	seenEnum := false
	seenState := false
	seenView := false
	seenActor := false
	seenGlobal := false
	seenCapsule := false
	activeGuard := -1
	for {
		if activeGuard >= 0 {
			file.TargetGuards[activeGuard].End = p.cur.pos
			activeGuard = -1
		}
		if p.cur.typ == TokenEOF {
			break
		}
		if p.cur.typ == TokenAt && p.peek.lit == "cfg" {
			guard, err := p.parseTargetGuard()
			if err != nil {
				return nil, err
			}
			activeGuard = len(file.TargetGuards)
			file.TargetGuards = append(file.TargetGuards, guard)
		}
		public := false
		if p.cur.typ == TokenPub {
			public = true
			if err := p.next(); err != nil {
				return nil, err
			}
		}
		switch p.cur.typ {
		case TokenUnsafe:
			if public || p.peek.typ != TokenIdent || p.peek.lit != "global_asm" {
				return nil, p.unexpected("unsafe global_asm declaration")
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			source, err := p.parseGlobalAssembly()
			if err != nil {
				return nil, err
			}
			file.GlobalAssembly = append(file.GlobalAssembly, source)
			seenGlobal = true
			continue
		case TokenSemicolon:
			if public {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"pub must be followed by a declaration or import",
				)
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		case TokenModule:
			if public {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"pub cannot apply to module declarations",
				)
			}
			if seenFunc || seenStruct || seenEnum || seenState || seenView ||
				seenActor ||
				seenGlobal ||
				seenCapsule {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"module must appear before declarations",
				)
			}
			if file.Module != "" {
				return nil, diagnosticErrorf(p.cur.pos, "duplicate module declaration")
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			path, err := p.parsePath()
			if err != nil {
				return nil, err
			}
			file.Module = path
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			continue
		case TokenImport:
			pos := p.cur.pos
			if seenFunc || seenStruct || seenEnum || seenState || seenView ||
				seenActor ||
				seenGlobal ||
				seenCapsule {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"import must appear before declarations",
				)
			}
			if err := p.next(); err != nil {
				return nil, err
			}
			path, items, err := p.parseImportPath()
			if err != nil {
				return nil, err
			}
			alias := ""
			if len(items) > 0 {
				if p.cur.typ == TokenAs {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"selective imports cannot use module alias",
					)
				}
			} else if p.cur.typ == TokenAs {
				if err := p.next(); err != nil {
					return nil, err
				}
				aliasTok, err := p.expect(TokenIdent)
				if err != nil {
					return nil, err
				}
				alias = aliasTok.lit
			} else {
				parts := strings.Split(path, ".")
				alias = parts[len(parts)-1]
			}
			file.Imports = append(
				file.Imports,
				ImportDecl{
					At:     pos,
					Path:   path,
					Alias:  alias,
					Items:  items,
					Public: public,
				},
			)
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			continue
		case TokenStruct:
			if seenFunc || seenView || seenActor || seenGlobal {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"struct must appear before globals/functions",
				)
			}
			seenStruct = true
			st, err := p.parseStructDecl(public)
			if err != nil {
				return nil, err
			}
			file.Structs = append(file.Structs, st)
			continue
		case TokenEnum:
			if seenFunc || seenView || seenActor || seenGlobal {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"enum must appear before globals/functions",
				)
			}
			seenEnum = true
			en, err := p.parseEnumDecl(public)
			if err != nil {
				return nil, err
			}
			file.Enums = append(file.Enums, en)
			continue
		case TokenIdent:
			switch p.cur.lit {
			case "extern":
				funcs, globals, err := p.parseExternBlock(public)
				if err != nil {
					return nil, err
				}
				file.Funcs = append(file.Funcs, funcs...)
				file.Globals = append(file.Globals, globals...)
				seenFunc = seenFunc || len(funcs) != 0
				seenGlobal = seenGlobal || len(globals) != 0
				continue
			case "typealias":
				alias, err := p.parseTypeAlias(public)
				if err != nil {
					return nil, err
				}
				file.TypeAliases = append(file.TypeAliases, alias)
				continue
			case "repr", "union":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"struct must appear before globals/functions",
					)
				}
				repr := StructReprDefault
				if p.cur.lit == "repr" {
					var err error
					repr, err = p.parseRepr()
					if err != nil {
						return nil, err
					}
				}
				if p.cur.typ == TokenEnum {
					seenEnum = true
					switch repr {
					case "u8", "u16", "u32", "u64", "i32":
					default:
						return nil, diagnosticErrorf(
							p.cur.pos, "unsupported enum representation '%s'", repr,
						)
					}
					en, err := p.parseEnumDecl(public)
					if err != nil {
						return nil, err
					}
					en.Repr = repr
					file.Enums = append(file.Enums, en)
					continue
				}
				seenStruct = true
				st, err := p.parseStructDeclWithRepr(public, repr)
				if err != nil {
					return nil, err
				}
				file.Structs = append(file.Structs, st)
				continue
			case "state":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"state must appear before views/globals/functions",
					)
				}
				seenState = true
				st, err := p.parseStateDecl(public)
				if err != nil {
					return nil, err
				}
				file.States = append(file.States, st)
				continue
			case "view":
				if seenFunc || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"view must appear before globals/functions",
					)
				}
				seenView = true
				view, err := p.parseViewDecl(public)
				if err != nil {
					return nil, err
				}
				file.Views = append(file.Views, view)
				continue
			case "impl":
				if public {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"pub cannot apply to impl declarations",
					)
				}
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"impl must appear before globals/functions",
					)
				}
				impl, err := p.parseImplDecl()
				if err != nil {
					return nil, err
				}
				file.Impls = append(file.Impls, impl)
				continue
			case "protocol":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"protocol must appear before globals/functions",
					)
				}
				proto, err := p.parseProtocolDecl(public)
				if err != nil {
					return nil, err
				}
				file.Protocols = append(file.Protocols, proto)
				continue
			case "extension":
				if seenFunc || seenView || seenActor || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"extension must appear before globals/functions",
					)
				}
				ext, err := p.parseExtensionDecl(public)
				if err != nil {
					return nil, err
				}
				file.Extensions = append(file.Extensions, ext)
				if len(ext.TypeParams) == 0 && len(ext.Target.TypeArgs) == 0 {
					file.Funcs = append(file.Funcs, ext.Methods...)
				}
				continue
			case "actor":
				if seenFunc || seenView || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"actor must appear before globals/functions",
					)
				}
				seenActor = true
				actor, err := p.parseActorDecl(public)
				if err != nil {
					return nil, err
				}
				file.Actors = append(file.Actors, actor)
				file.Funcs = append(file.Funcs, actor.Methods...)
				continue
			case "closure":
				seenFunc = true
				fn, err := p.parseClosureDecl(public)
				if err != nil {
					return nil, err
				}
				file.Funcs = append(file.Funcs, fn)
				continue
			case "bench":
				if public {
					return nil, diagnosticErrorf(p.cur.pos, "pub cannot apply to benchmarks")
				}
				seenFunc = true
				bench, err := p.parseTestDecl()
				if err != nil {
					return nil, err
				}
				bench.Benchmark = true
				file.Tests = append(file.Tests, bench)
				continue
			case "property":
				if seenFunc || seenActor {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"global must appear before functions",
					)
				}
				seenGlobal = true
				glob, err := p.parsePropertyDecl(public)
				if err != nil {
					return nil, err
				}
				file.Globals = append(file.Globals, glob)
				continue
			case "capsule":
				if seenFunc || seenGlobal {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"capsule must appear before globals/functions",
					)
				}
				seenCapsule = true
				capsule, err := p.parseCapsuleDecl(public)
				if err != nil {
					return nil, err
				}
				file.Capsules = append(file.Capsules, capsule)
				continue
			default:
				if feature, ok := plannedFeatureFromToken(p.cur); ok {
					return nil, plannedFeatureError(p.cur.pos, feature)
				}
				return nil, p.unexpected(
					"module/import/capsule/enum/struct/state/view/extension/var/val/const/fn/closure",
				)
			}
		case TokenVar, TokenVal, TokenConst:
			if seenFunc || seenActor {
				return nil, diagnosticErrorf(
					p.cur.pos,
					"global must appear before functions",
				)
			}
			seenGlobal = true
			glob, err := p.parseGlobalDecl(public)
			if err != nil {
				return nil, err
			}
			file.Globals = append(file.Globals, glob)
			continue
		case TokenAt:
			attrs, err := p.parseDeclarationAttributes()
			if err != nil {
				return nil, err
			}
			if p.cur.typ == TokenVar || p.cur.typ == TokenVal || p.cur.typ == TokenConst {
				if seenFunc || seenActor || attrs.export != "" || attrs.surface != "" ||
					attrs.driver.Naked || attrs.driver.Interrupt || attrs.driver.Inline != "" ||
					attrs.driver.Cold {
					return nil, diagnosticErrorf(p.cur.pos, "invalid attributes on a global")
				}
				seenGlobal = true
				glob, err := p.parseGlobalDecl(public)
				if err != nil {
					return nil, err
				}
				glob.Driver = attrs.driver
				file.Globals = append(file.Globals, glob)
				continue
			}
			seenFunc = true
			fn, err := p.parseAttributedFunc(public, *attrs)
			if err != nil {
				return nil, err
			}
			file.Funcs = append(file.Funcs, fn)
		case TokenFn, TokenFun, TokenAsync:
			seenFunc = true
			fn, err := p.parseFuncDecl(public)
			if err != nil {
				return nil, err
			}
			file.Funcs = append(file.Funcs, fn)
		case TokenTest:
			if public {
				return nil, diagnosticErrorf(p.cur.pos, "pub cannot apply to tests")
			}
			seenFunc = true
			test, err := p.parseTestDecl()
			if err != nil {
				return nil, err
			}
			file.Tests = append(file.Tests, test)
		default:
			if feature, ok := plannedFeatureFromToken(p.cur); ok {
				return nil, plannedFeatureError(p.cur.pos, feature)
			}
			return nil, p.unexpected(
				"module/import/capsule/enum/struct/state/view/extension/var/val/fn/closure",
			)
		}
	}
	file.Funcs = append(file.Funcs, p.closureDecls...)
	return file, nil
}

func (p *parser) parseImplDecl() (*ImplDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "impl" {
		return nil, p.unexpected("impl")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	params, bounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}
	typ, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenColon); err != nil {
		return nil, err
	}
	protoPos := p.cur.pos
	protoParts, err := p.parsePathParts()
	if err != nil {
		return nil, err
	}
	var bindings []AssociatedTypeDecl
	if p.cur.typ == TokenLBrace {
		bindings, err = p.parseAssociatedTypeBindings()
		if err != nil {
			return nil, err
		}
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	return &ImplDecl{
		At:              pos,
		Type:            typ,
		TypeParams:      params,
		TypeParamBounds: bounds,
		AssociatedTypes: bindings,
		Protocol: TypeRef{
			At:   protoPos,
			Kind: TypeRefNamed,
			Name: strings.Join(protoParts, "."),
		},
	}, nil
}

func (p *parser) parseProtocolDecl(public bool) (*ProtocolDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "protocol" {
		return nil, p.unexpected("protocol")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var requirements []FuncSigDecl
	var associated []AssociatedTypeDecl
	seen := map[string]struct{}{}
	seenTypes := map[string]bool{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		if p.cur.typ == TokenIdent && p.cur.lit == "type" {
			decl, err := p.parseAssociatedType(false)
			if err != nil {
				return nil, err
			}
			if seenTypes[decl.Name] {
				return nil, diagnosticErrorf(decl.At, "duplicate associated type '%s'", decl.Name)
			}
			seenTypes[decl.Name] = true
			associated = append(associated, decl)
			continue
		}
		req, err := p.parseFuncSignatureDecl()
		if err != nil {
			return nil, err
		}
		if _, exists := seen[req.Name]; exists {
			return nil, diagnosticErrorf(
				req.At,
				"duplicate protocol requirement '%s'",
				req.Name,
			)
		}
		seen[req.Name] = struct{}{}
		requirements = append(requirements, req)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(requirements) == 0 && len(associated) == 0 {
		return nil, diagnosticErrorf(pos, "protocol requires at least one requirement")
	}
	return &ProtocolDecl{
		At:              pos,
		Name:            nameTok.lit,
		Public:          public,
		Requirements:    requirements,
		AssociatedTypes: associated,
	}, nil
}

func (p *parser) parseFuncSignatureDecl() (FuncSigDecl, error) {
	async := false
	if p.cur.typ == TokenAsync {
		async = true
		if err := p.next(); err != nil {
			return FuncSigDecl{}, err
		}
	}
	if p.cur.typ != TokenFn && p.cur.typ != TokenFun {
		return FuncSigDecl{}, p.unexpected("fn/fun")
	}
	if err := p.next(); err != nil {
		return FuncSigDecl{}, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return FuncSigDecl{}, err
	}
	typeParams, err := p.parseTypeParams()
	if err != nil {
		return FuncSigDecl{}, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return FuncSigDecl{}, err
	}
	params, err := p.parseParams()
	if err != nil {
		return FuncSigDecl{}, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return FuncSigDecl{}, err
	}
	retType := TypeRef{At: nameTok.pos, Kind: TypeRefNamed, Name: "void"}
	var returnOwnership string
	switch p.cur.typ {
	case TokenArrow, TokenColon:
		if err := p.next(); err != nil {
			return FuncSigDecl{}, err
		}
		retType, returnOwnership, err = p.parseReturnTypeRef()
		if err != nil {
			return FuncSigDecl{}, err
		}
	default:
		if p.cur.pos.Line == nameTok.pos.Line && p.cur.typ != TokenRBrace &&
			p.cur.typ != TokenLBrace && p.cur.typ != TokenSemicolon && p.cur.typ != TokenUses {
			return FuncSigDecl{}, p.unexpected("-> or :")
		}
	}
	var throws TypeRef
	hasThrows := false
	if p.cur.typ == TokenThrows {
		hasThrows = true
		if err := p.next(); err != nil {
			return FuncSigDecl{}, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return FuncSigDecl{}, err
		}
		throws = parsed
	}
	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return FuncSigDecl{}, err
	}
	if len(clauses) > 0 {
		return FuncSigDecl{}, diagnosticErrorf(
			clauses[0].At,
			"semantic clauses are not allowed in protocol requirements",
		)
	}
	hasDefault := p.cur.typ == TokenLBrace
	var body []Stmt
	if hasDefault {
		oldUnit := p.allowUnitReturn
		p.allowUnitReturn = retType.Name == "void" || retType.Name == "Void" || retType.Name == "unit"
		body, err = p.parseBlock()
		p.allowUnitReturn = oldUnit
		if err != nil {
			return FuncSigDecl{}, err
		}
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return FuncSigDecl{}, err
	}
	return FuncSigDecl{
		At:              nameTok.pos,
		Name:            nameTok.lit,
		TypeParams:      typeParams,
		Async:           async,
		ReturnType:      retType,
		ReturnOwnership: returnOwnership,
		Throws:          throws,
		HasThrows:       hasThrows,
		Params:          params,
		Uses:            uses,
		HasDefault:      hasDefault,
		DefaultBody:     body,
	}, nil
}

func (p *parser) parseExtensionDecl(public bool) (*ExtensionDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "extension" {
		return nil, p.unexpected("extension")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	params, bounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}
	target, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var methods []*FuncDecl
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		fn, err := p.parseFuncDecl(public)
		if err != nil {
			return nil, err
		}
		fn.ExtensionOf = target.Name
		fn.Name = target.Name + "." + fn.Name
		methods = append(methods, fn)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(methods) == 0 {
		return nil, diagnosticErrorf(pos, "extension requires at least one method")
	}
	return &ExtensionDecl{
		At:              pos,
		Target:          target,
		Public:          public,
		Methods:         methods,
		TypeParams:      params,
		TypeParamBounds: bounds,
	}, nil
}

func (p *parser) parseActorDecl(public bool) (*ActorDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "actor" {
		return nil, p.unexpected("actor")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var fields []StateFieldDecl
	seenFields := map[string]struct{}{}
	var methods []*FuncDecl
	seenMethods := map[string]struct{}{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		switch p.cur.typ {
		case TokenVar, TokenVal, TokenConst:
			field, err := p.parseActorStateField()
			if err != nil {
				return nil, err
			}
			if _, exists := seenFields[field.Name]; exists {
				return nil, diagnosticErrorf(
					field.At,
					"duplicate actor state field '%s'",
					field.Name,
				)
			}
			seenFields[field.Name] = struct{}{}
			fields = append(fields, field)
			continue
		case TokenAt, TokenFn, TokenFun, TokenAsync:
		default:
			return nil, p.unsupportedActorMemberDiagnostic()
		}
		fn, err := p.parseFuncDecl(public)
		if err != nil {
			return nil, err
		}
		for _, param := range fn.Params {
			if param.Name == "self" {
				return nil, diagnosticErrorf(
					param.At,
					("actor methods do not support explicit self parameters yet; use " +
						"core.self() inside the method body"),
				)
			}
		}
		if _, exists := seenMethods[fn.Name]; exists {
			return nil, diagnosticErrorf(fn.Pos, "duplicate actor method '%s'", fn.Name)
		}
		seenMethods[fn.Name] = struct{}{}
		fn.Name = nameTok.lit + "." + fn.Name
		methods = append(methods, fn)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(methods) == 0 {
		return nil, diagnosticErrorf(pos, "actor requires at least one method")
	}
	return &ActorDecl{
		At:      pos,
		Name:    nameTok.lit,
		Public:  public,
		Fields:  fields,
		Methods: methods,
	}, nil
}

func (p *parser) parseActorStateField() (StateFieldDecl, error) {
	declTok := p.cur
	fieldPos := declTok.pos
	if err := p.next(); err != nil {
		return StateFieldDecl{}, err
	}
	fieldNameTok, err := p.expect(TokenIdent)
	if err != nil {
		return StateFieldDecl{}, err
	}
	if _, err := p.expect(TokenColon); err != nil {
		return StateFieldDecl{}, err
	}
	typeRef, err := p.parseTypeRef()
	if err != nil {
		return StateFieldDecl{}, err
	}
	var init Expr
	if p.cur.typ == TokenAssign {
		if err := p.next(); err != nil {
			return StateFieldDecl{}, err
		}
		initExpr, err := p.parseExpr()
		if err != nil {
			return StateFieldDecl{}, err
		}
		init = initExpr
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return StateFieldDecl{}, err
	}
	return StateFieldDecl{
		At:      fieldPos,
		Name:    fieldNameTok.lit,
		Type:    typeRef,
		Mutable: declTok.typ == TokenVar,
		Const:   declTok.typ == TokenConst,
		Init:    init,
	}, nil
}

func (p *parser) unsupportedActorMemberDiagnostic() error {
	if p.cur.typ == TokenIdent {
		switch p.cur.lit {
		case "state":
			return diagnosticErrorf(
				p.cur.pos,
				"actor declarations do not support nested state blocks yet; define state outside the actor",
			)
		case "self":
			return diagnosticErrorf(
				p.cur.pos,
				"actor declarations do not support self members yet; use core.self() inside a func method",
			)
		default:
			return diagnosticErrorf(
				p.cur.pos,
				"actor state fields must use 'val' or 'const'",
			)
		}
	}
	return diagnosticErrorf(
		p.cur.pos,
		"actor declarations currently support state fields and func methods only",
	)
}

func (p *parser) parseTestDecl() (*TestDecl, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenString)
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &TestDecl{At: pos, Name: string(nameTok.str), Body: body}, nil
}

func (p *parser) parseGlobalDecl(public bool) (*GlobalDecl, error) {
	if p.cur.typ != TokenVar && p.cur.typ != TokenVal && p.cur.typ != TokenConst {
		return nil, p.unexpected("var/val/const")
	}
	pos := p.cur.pos
	declTok := p.cur
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	typeRef := TypeRef{At: pos, Kind: TypeRefNamed, Name: ""}
	if p.cur.typ == TokenColon {
		if err := p.next(); err != nil {
			return nil, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		typeRef = parsed
	} else if declTok.typ == TokenVar {
		return nil, diagnosticErrorf(p.cur.pos, "global var requires an explicit type annotation")
	}

	var init Expr
	switch declTok.typ {
	case TokenVar:
		if p.cur.typ == TokenAssign {
			if err := p.next(); err != nil {
				return nil, err
			}
			expr, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			init = expr
		}
	case TokenVal, TokenConst:
		if _, err := p.expect(TokenAssign); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		init = expr
	default:
		return nil, p.unexpected("var/val/const")
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	mutable := declTok.typ == TokenVar
	return &GlobalDecl{
		At:      pos,
		Name:    nameTok.lit,
		Type:    typeRef,
		Mutable: mutable,
		Const:   declTok.typ == TokenConst,
		Public:  public,
		Init:    init,
	}, nil
}

func (p *parser) parsePropertyDecl(public bool) (*GlobalDecl, error) {
	if p.cur.typ != TokenIdent || p.cur.lit != "property" {
		return nil, p.unexpected("property")
	}
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenColon); err != nil {
		return nil, err
	}
	typeRef, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	var init Expr
	if p.cur.typ == TokenAssign {
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		init = expr
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	return &GlobalDecl{
		At:     pos,
		Name:   nameTok.lit,
		Type:   typeRef,
		Public: public,
		Init:   init,
	}, nil
}

func (p *parser) parseCapsuleDecl(public bool) (*CapsuleDecl, error) {
	if p.cur.typ != TokenIdent || p.cur.lit != "capsule" {
		return nil, p.unexpected("capsule")
	}
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var entries []CapsuleEntryDecl
	seen := map[string]struct{}{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		entryPos := p.cur.pos
		parts, err := p.parsePathParts()
		if err != nil {
			return nil, err
		}
		if p.cur.typ == TokenColon {
			if err := p.next(); err != nil {
				return nil, err
			}
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		key := strings.Join(parts, ".")
		if _, ok := seen[key]; ok {
			return nil, diagnosticErrorf(
				entryPos,
				"duplicate capsule metadata key '%s'",
				key,
			)
		}
		seen[key] = struct{}{}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		entries = append(entries, CapsuleEntryDecl{
			At:    entryPos,
			Key:   key,
			Value: value,
		})
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, diagnosticErrorf(
			pos,
			"capsule requires at least one metadata entry",
		)
	}
	return &CapsuleDecl{
		At:      pos,
		Name:    nameTok.lit,
		Public:  public,
		Entries: entries,
	}, nil
}

func (p *parser) parseStateDecl(public bool) (*StateDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "state" {
		return nil, p.unexpected("state")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var fields []StateFieldDecl
	seen := map[string]struct{}{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		if p.cur.typ != TokenVar && p.cur.typ != TokenVal && p.cur.typ != TokenConst {
			return nil, p.unexpected("var/val/const")
		}
		declTok := p.cur
		fieldPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		fieldNameTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[fieldNameTok.lit]; exists {
			return nil, diagnosticErrorf(
				fieldNameTok.pos,
				"duplicate state field '%s'",
				fieldNameTok.lit,
			)
		}
		seen[fieldNameTok.lit] = struct{}{}
		if _, err := p.expect(TokenColon); err != nil {
			return nil, err
		}
		typeRef, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenAssign); err != nil {
			return nil, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		fields = append(fields, StateFieldDecl{
			At:      fieldPos,
			Name:    fieldNameTok.lit,
			Type:    typeRef,
			Mutable: declTok.typ == TokenVar,
			Const:   declTok.typ == TokenConst,
			Init:    value,
		})
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, diagnosticErrorf(pos, "state requires at least one field")
	}
	return &StateDecl{At: pos, Name: nameTok.lit, Public: public, Fields: fields}, nil
}

func (p *parser) parseViewDecl(public bool) (*ViewDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "view" {
		return nil, p.unexpected("view")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	stateTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if stateTok.lit != "state" {
		return nil, diagnosticErrorf(
			stateTok.pos,
			"view parameter must be named 'state'",
		)
	}
	if _, err := p.expect(TokenColon); err != nil {
		return nil, err
	}
	stateRef, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}

	view := &ViewDecl{At: pos, Name: nameTok.lit, Public: public, StateName: stateRef}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		if p.cur.typ != TokenIdent {
			return nil, p.unexpected("bind/event/command/style/accessibility")
		}
		switch p.cur.lit {
		case "bind":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			typ, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenAssign); err != nil {
				return nil, err
			}
			value, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Bindings = append(
				view.Bindings,
				ViewBindingDecl{
					At:    entryPos,
					Name:  nameTok.lit,
					Type:  typ,
					Value: value,
				},
			)
		case "event":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			eventTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenArrow); err != nil {
				return nil, err
			}
			cmdTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Events = append(
				view.Events,
				ViewEventDecl{At: entryPos, Name: eventTok.lit, Command: cmdTok.lit},
			)
		case "command":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			cmdTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			body, err := p.parseBlock()
			if err != nil {
				return nil, err
			}
			view.Commands = append(
				view.Commands,
				ViewCommandDecl{At: entryPos, Name: cmdTok.lit, Body: body},
			)
		case "style":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			typ, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenAssign); err != nil {
				return nil, err
			}
			value, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Styles = append(
				view.Styles,
				ViewStyleDecl{At: entryPos, Name: nameTok.lit, Type: typ, Value: value},
			)
		case "accessibility", "a11y":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			typ, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenAssign); err != nil {
				return nil, err
			}
			value, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Accessibility = append(
				view.Accessibility,
				ViewAccessibilityDecl{
					At:    entryPos,
					Name:  nameTok.lit,
					Type:  typ,
					Value: value,
				},
			)
		default:
			return nil, p.unexpected("bind/event/command/style/accessibility")
		}
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(view.Commands) == 0 {
		return nil, diagnosticErrorf(pos, "view requires at least one command")
	}
	return view, nil
}

type declarationAttributes struct {
	export, surface string
	driver          DriverAttributes
}

func (p *parser) parseDeclarationAttributes() (*declarationAttributes, error) {
	attrs := &declarationAttributes{}
	seen := make(map[string]bool)
	for p.cur.typ == TokenAt {
		attrTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		nameTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if nameTok.lit != "export" && nameTok.lit != "surface_text_intrinsic" {
			if seen[nameTok.lit] {
				return nil, diagnosticErrorf(attrTok.pos, "duplicate @%s attribute", nameTok.lit)
			}
			seen[nameTok.lit] = true
			if err := p.parseDriverAttribute(nameTok, &attrs.driver); err != nil {
				return nil, err
			}
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			continue
		}
		if _, err := p.expect(TokenLParen); err != nil {
			return nil, err
		}
		valTok, err := p.expect(TokenString)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return nil, err
		}
		attributeValue := string(valTok.str)
		if attributeValue == "" {
			return nil, diagnosticErrorf(valTok.pos, "@%s name must not be empty", nameTok.lit)
		}
		if nameTok.lit == "export" {
			if attrs.export != "" {
				return nil, diagnosticErrorf(attrTok.pos, "duplicate @export attribute")
			}
			attrs.export = attributeValue
		} else {
			if attrs.surface != "" {
				return nil, diagnosticCodeErrorf(
					DiagnosticCodeSurfaceTextSealedV1,
					attrTok.pos,
					"duplicate @surface_text_intrinsic attribute",
				)
			}
			if _, ok := surfaceTextIntrinsicNamesV1[attributeValue]; !ok {
				return nil, diagnosticCodeErrorf(
					DiagnosticCodeSurfaceTextSealedV1,
					valTok.pos,
					"unknown sealed Surface Text intrinsic %q",
					attributeValue,
				)
			}
			attrs.surface = attributeValue
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
	}
	return attrs, nil
}

func (p *parser) parseFuncDecl(public bool) (*FuncDecl, error) {
	attrs, err := p.parseDeclarationAttributes()
	if err != nil {
		return nil, err
	}
	return p.parseAttributedFunc(public, *attrs)
}

func (p *parser) parseAttributedFunc(public bool, attrs declarationAttributes) (*FuncDecl, error) {
	exportName, surfaceTextIntrinsic := attrs.export, attrs.surface
	if p.cur.typ == TokenPub {
		if surfaceTextIntrinsic == "" || public {
			return nil, diagnosticErrorf(p.cur.pos, "unexpected pub after function attribute")
		}
		public = true
		if err := p.next(); err != nil {
			return nil, err
		}
	}

	async := false
	if p.cur.typ == TokenAsync {
		async = true
		if err := p.next(); err != nil {
			return nil, err
		}
	}
	if p.cur.typ != TokenFn && p.cur.typ != TokenFun {
		return nil, p.unexpected("fn/fun")
	}
	allowImplicitUnit := p.cur.lit == "func"
	if err := p.next(); err != nil {
		return nil, err
	}

	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if attrs.driver.NoMangle || attrs.driver.LinkName != "" {
		if exportName != "" || attrs.driver.NoMangle && attrs.driver.LinkName != "" {
			return nil, diagnosticErrorf(nameTok.pos, "choose one export or link name attribute")
		}
		exportName = attrs.driver.SymbolName(nameTok.lit)
	}
	if (attrs.driver.Interrupt || attrs.driver.Weak) && exportName == "" {
		exportName = nameTok.lit
	}
	typeParams, typeParamBounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}

	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	params, err := p.parseFixedParams(false, typeParams)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	retType := TypeRef{At: nameTok.pos, Kind: TypeRefNamed, Name: "void"}
	var returnOwnership string
	switch p.cur.typ {
	case TokenArrow, TokenColon:
		if err := p.next(); err != nil {
			return nil, err
		}
		retType, returnOwnership, err = p.parseReturnTypeRef()
		if err != nil {
			return nil, err
		}
	case TokenLBrace, TokenThrows, TokenUses:
		if !allowImplicitUnit {
			return nil, p.unexpected("-> or :")
		}
	default:
		return nil, p.unexpected("-> or :")
	}

	var throws TypeRef
	hasThrows := false
	if p.cur.typ == TokenThrows {
		hasThrows = true
		if err := p.next(); err != nil {
			return nil, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		throws = parsed
	}

	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return nil, err
	}

	var body []Stmt
	if surfaceTextIntrinsic != "" {
		if exportName != "" || async || len(typeParams) != 0 || hasThrows ||
			p.cur.typ == TokenAssign || p.cur.typ == TokenColon || p.cur.typ == TokenLBrace {
			return nil, diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				nameTok.pos,
				"sealed Surface Text intrinsic declaration has a wrapper body or unsupported header",
			)
		}
		if len(uses) == 0 || len(clauses) != 1 || clauses[0].Name != "privacy" ||
			clauses[0].Value != nil {
			return nil, diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				nameTok.pos,
				"sealed Surface Text intrinsic requires exact uses and privacy clauses",
			)
		}
	} else if p.cur.typ == TokenAssign {
		returnPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		body = []Stmt{&ReturnStmt{At: returnPos, Value: expr}}
	} else {
		allowUnitReturn := p.allowUnitReturn
		p.allowUnitReturn = retType.Kind == TypeRefNamed &&
			(retType.Name == "void" || retType.Name == "Void" || retType.Name == "unit")
		body, err = p.parseBlock()
		p.allowUnitReturn = allowUnitReturn
		if err != nil {
			return nil, err
		}
	}

	fn := &FuncDecl{
		Pos:                  nameTok.pos,
		Name:                 nameTok.lit,
		ExportName:           exportName,
		SurfaceTextIntrinsic: surfaceTextIntrinsic,
		Driver:               attrs.driver,
		Public:               public,
		Async:                async,
		TypeParams:           typeParams,
		TypeParamBounds:      typeParamBounds,
		ReturnType:           retType,
		ReturnOwnership:      returnOwnership,
		Throws:               throws,
		HasThrows:            hasThrows,
		Params:               params,
		Uses:                 uses,
		SemanticClauses:      clauses,
		Body:                 body,
	}
	return fn, nil
}

func (p *parser) parseClosureDecl(public bool) (*FuncDecl, error) {
	if p.cur.typ != TokenIdent || p.cur.lit != "closure" {
		return nil, p.unexpected("closure")
	}
	if err := p.next(); err != nil {
		return nil, err
	}

	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	typeParams, typeParamBounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	params, err := p.parseParams()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	switch p.cur.typ {
	case TokenArrow, TokenColon:
		if err := p.next(); err != nil {
			return nil, err
		}
	default:
		return nil, p.unexpected("-> or :")
	}
	retType, returnOwnership, err := p.parseReturnTypeRef()
	if err != nil {
		return nil, err
	}
	var throws TypeRef
	hasThrows := false
	if p.cur.typ == TokenThrows {
		hasThrows = true
		if err := p.next(); err != nil {
			return nil, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		throws = parsed
	}
	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return nil, err
	}
	var body []Stmt
	if p.cur.typ == TokenAssign {
		returnPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		body = []Stmt{&ReturnStmt{At: returnPos, Value: expr}}
	} else {
		body, err = p.parseBlock()
		if err != nil {
			return nil, err
		}
	}
	return &FuncDecl{
		Pos:             nameTok.pos,
		Name:            nameTok.lit,
		Public:          public,
		Closure:         true,
		TypeParams:      typeParams,
		TypeParamBounds: typeParamBounds,
		ReturnType:      retType,
		ReturnOwnership: returnOwnership,
		Throws:          throws,
		HasThrows:       hasThrows,
		Params:          params,
		Uses:            uses,
		SemanticClauses: clauses,
		Body:            body,
	}, nil
}

// ---- parser_exprs.go ----

func (p *parser) parseExpr() (Expr, error) {
	return p.parseLogicalOr()
}

func (p *parser) parseLogicalOr() (Expr, error) {
	left, err := p.parseLogicalAnd()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == TokenPipePipe {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.parseLogicalAnd()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{At: opTok.pos, Op: opTok.typ, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseLogicalAnd() (Expr, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == TokenAmpAmp {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{At: opTok.pos, Op: opTok.typ, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseEquality() (Expr, error) {
	left, err := p.parseRelational()
	if err != nil {
		return nil, err
	}
	if p.cur.typ == TokenEqEq || p.cur.typ == TokenBangEq {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.parseRelational()
		if err != nil {
			return nil, err
		}
		if p.cur.typ == TokenEqEq || p.cur.typ == TokenBangEq {
			return nil, diagnosticErrorf(
				p.cur.pos,
				"chaining equality operators is not supported",
			)
		}
		left = &BinaryExpr{At: opTok.pos, Op: opTok.typ, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseBitwiseOr() (Expr, error) {
	return p.parseOperatorChain(p.parseBitwiseXor, TokenPipe)
}

func (p *parser) parseBitwiseXor() (Expr, error) {
	return p.parseOperatorChain(p.parseBitwiseAnd, TokenCaret)
}

func (p *parser) parseBitwiseAnd() (Expr, error) {
	return p.parseOperatorChain(p.parseShift, TokenAmp)
}

func (p *parser) parseShift() (Expr, error) {
	return p.parseOperatorChain(p.parseAdditive, TokenShiftLeft, TokenShiftRight)
}

func (p *parser) parseOperatorChain(operand func() (Expr, error), ops ...TokenType) (Expr, error) {
	left, err := operand()
	if err != nil {
		return nil, err
	}
	for slices.Contains(ops, p.cur.typ) {
		op := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := operand()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{At: op.pos, Op: op.typ, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseRelational() (Expr, error) {
	left, err := p.parseBitwiseOr()
	if err != nil {
		return nil, err
	}
	if p.cur.typ == TokenLess || p.cur.typ == TokenGreater ||
		p.cur.typ == TokenGreaterEq ||
		p.cur.typ == TokenLessEq {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.parseBitwiseOr()
		if err != nil {
			return nil, err
		}
		if p.cur.typ == TokenLess || p.cur.typ == TokenGreater ||
			p.cur.typ == TokenGreaterEq ||
			p.cur.typ == TokenLessEq {
			return nil, diagnosticErrorf(
				p.cur.pos,
				"chaining relational operators is not supported",
			)
		}
		left = &BinaryExpr{At: opTok.pos, Op: opTok.typ, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseAdditive() (Expr, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == TokenPlus || p.cur.typ == TokenMinus {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{At: opTok.pos, Op: opTok.typ, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseMultiplicative() (Expr, error) {
	return p.parseOperatorChain(p.parseCast, TokenStar, TokenSlash, TokenPercent)
}

func (p *parser) parseCast() (Expr, error) {
	value, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.cur.typ == TokenAs {
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		p.castType = true
		ref, err := p.parseTypeRef()
		p.castType = false
		if err != nil {
			return nil, err
		}
		value = &CallExpr{At: pos, Name: CastCall, Args: []Expr{value}, TypeArgs: []TypeRef{ref}}
	}
	return value, nil
}

func (p *parser) parseUnary() (Expr, error) {
	if p.cur.typ == TokenAmp {
		at := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &CallExpr{At: at, Name: AddressOfCall, Args: []Expr{value}}, nil
	}
	if p.cur.typ == TokenTry {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &TryExpr{At: opTok.pos, X: x}, nil
	}
	if p.cur.typ == TokenAwait {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &AwaitExpr{At: opTok.pos, X: x}, nil
	}
	if p.cur.typ == TokenMinus || p.cur.typ == TokenBang || p.cur.typ == TokenTilde {
		opTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &UnaryExpr{At: opTok.pos, Op: opTok.typ, X: x}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (Expr, error) {
	switch p.cur.typ {
	case TokenLBracket:
		at := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		items, err := p.parseLiteralElements(TokenRBracket, nil)
		if err != nil {
			return nil, err
		}
		return p.parsePostfix(&CallExpr{At: at, Name: ArrayLiteralCall, Args: items})
	case TokenNumber:
		tok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		num, err := numberExprFromToken(tok)
		if err != nil {
			return nil, err
		}
		return p.parsePostfix(num)
	case TokenFloat:
		value := p.cur.float
		if err := p.next(); err != nil {
			return nil, err
		}
		return p.parsePostfix(&value)
	case TokenChar:
		value := &CharExpr{At: p.cur.pos, Value: p.cur.character}
		if err := p.next(); err != nil {
			return nil, err
		}
		return p.parsePostfix(value)
	case TokenTrue:
		tok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		return p.parsePostfix(&BoolLitExpr{At: tok.pos, Value: true})
	case TokenFalse:
		tok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		return p.parsePostfix(&BoolLitExpr{At: tok.pos, Value: false})
	case TokenNone:
		tok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		return p.parsePostfix(&NoneLitExpr{At: tok.pos})
	case TokenString:
		tok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		return p.parsePostfix(&StringLitExpr{At: tok.pos, Value: tok.str})
	case TokenIdent:
		if p.peek.typ == TokenLParen && IsLayoutQuery(p.cur.lit) {
			return p.parseLayoutQuery()
		}
		if p.cur.lit == "closure" && p.peek.typ == TokenLParen {
			return nil, diagnosticErrorf(
				p.cur.pos,
				("closure literal expressions use 'fn(...) -> Type'; named " +
					"callables use top-level 'closure Name(...)' declarations"),
			)
		}
		pos := p.cur.pos
		parts, err := p.parsePathPartsWithFields(true)
		if err != nil {
			return nil, err
		}
		name := strings.Join(parts, ".")
		typeArgs, hasTypeArgs, err := p.tryParseCallTypeArgs()
		if err != nil {
			return nil, err
		}
		if !hasTypeArgs {
			args, typed, err := p.tryParseTypeArgsBefore(TokenDot)
			if err != nil {
				return nil, err
			}
			if typed {
				return p.parseTypeMember(name, args, pos)
			}
		}
		if p.cur.typ == TokenLParen {
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.cur.typ == TokenIdent && p.peek.typ == TokenColon {
				if !isFunctionLikeCallee(parts) {
					typeRef := TypeRef{
						At:       pos,
						Kind:     TypeRefNamed,
						Name:     name,
						TypeArgs: typeArgs,
					}
					lit, err := p.parseStructCallLiteral(typeRef)
					if err != nil {
						return nil, err
					}
					return p.parsePostfix(lit)
				}
			}
			args, labels, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			return p.parsePostfix(
				&CallExpr{
					At:        pos,
					Name:      name,
					TypeArgs:  typeArgs,
					Args:      args,
					ArgLabels: labels,
				},
			)
		}
		if !hasTypeArgs {
			typeArgs, hasTypeArgs, err = p.tryParseStructLiteralTypeArgs()
			if err != nil {
				return nil, err
			}
		}
		if p.cur.typ == TokenLBrace && !p.suppressStructLiteral {
			typeRef := TypeRef{
				At:       pos,
				Kind:     TypeRefNamed,
				Name:     name,
				TypeArgs: typeArgs,
			}
			lit, err := p.parseStructLiteral(typeRef)
			if err != nil {
				return nil, err
			}
			return p.parsePostfix(lit)
		}
		if hasTypeArgs {
			return nil, diagnosticErrorf(
				pos,
				"generic type arguments require a call or struct literal",
			)
		}
		return p.parsePostfix(buildFieldAccess(parts, pos))
	case TokenLParen:
		at := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		suppress := p.suppressStructLiteral
		p.suppressStructLiteral = false
		expr, err := p.parseExpr()
		p.suppressStructLiteral = suppress
		if err != nil {
			return nil, err
		}
		if p.cur.typ == TokenComma {
			items, err := p.parseLiteralElements(TokenRParen, []Expr{expr})
			if err != nil {
				return nil, err
			}
			return p.parsePostfix(&CallExpr{At: at, Name: TupleLiteralCall, Args: items})
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return nil, err
		}
		return p.parsePostfix(expr)
	case TokenFn, TokenFun:
		return p.parseClosureExpr()
	case TokenMatch:
		return p.parseMatchExpr()
	case TokenCatch:
		return p.parseCatchExpr()
	default:
		return nil, p.unexpected("expression")
	}
}

func (p *parser) parseClosureExpr() (Expr, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	if p.cur.typ == TokenIdent {
		return nil, diagnosticErrorf(
			p.cur.pos,
			"closure literals cannot have names; use top-level closure declarations for named callables",
		)
	}
	typeParams, typeParamBounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	params, err := p.parseParams()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	switch p.cur.typ {
	case TokenArrow, TokenColon:
		if err := p.next(); err != nil {
			return nil, err
		}
	default:
		return nil, p.unexpected("-> or :")
	}
	retType, returnOwnership, err := p.parseReturnTypeRef()
	if err != nil {
		return nil, err
	}
	var throws TypeRef
	hasThrows := false
	if p.cur.typ == TokenThrows {
		hasThrows = true
		if err := p.next(); err != nil {
			return nil, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		throws = parsed
	}
	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return nil, err
	}
	var body []Stmt
	if p.cur.typ == TokenAssign {
		returnPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body = []Stmt{&ReturnStmt{At: returnPos, Value: expr}}
	} else {
		body, err = p.parseBlock()
		if err != nil {
			return nil, err
		}
	}
	p.closureSeq++
	name := "__closure_" + itoa(
		pos.Line,
	) + "_" + itoa(
		pos.Col,
	) + "_" + itoa(
		p.closureSeq,
	)
	decl := &FuncDecl{
		Pos:             pos,
		Name:            name,
		Synthetic:       true,
		Closure:         true,
		TypeParams:      typeParams,
		TypeParamBounds: typeParamBounds,
		ReturnType:      retType,
		ReturnOwnership: returnOwnership,
		Throws:          throws,
		HasThrows:       hasThrows,
		Params:          params,
		Uses:            uses,
		SemanticClauses: clauses,
		Body:            body,
	}
	p.closureDecls = append(p.closureDecls, decl)
	return &ClosureExpr{At: pos, Name: name, Decl: decl}, nil
}

func (p *parser) parsePostfix(base Expr) (Expr, error) {
	for {
		if p.cur.typ == TokenLBracket {
			at := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			index, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenRBracket); err != nil {
				return nil, err
			}
			base = &IndexExpr{At: at, Base: base, Index: index}
			continue
		}
		if p.cur.typ == TokenDot {
			at := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			fieldTok, err := p.expectFieldPathPart()
			if err != nil {
				return nil, err
			}
			typeArgs, hasTypeArgs, err := p.tryParseCallTypeArgs()
			if err != nil {
				return nil, err
			}
			if p.cur.typ == TokenLParen {
				if err := p.next(); err != nil {
					return nil, err
				}
				args, labels, err := p.parseCallArgs()
				if err != nil {
					return nil, err
				}
				args = append([]Expr{base}, args...)
				if labels != nil {
					labels = append([]string{""}, labels...)
				}
				base = &CallExpr{
					At:        at,
					Name:      "__method." + fieldTok.lit,
					TypeArgs:  typeArgs,
					Args:      args,
					ArgLabels: labels,
				}
				continue
			}
			if hasTypeArgs {
				return nil, diagnosticErrorf(
					at,
					"generic type arguments require a call or struct literal",
				)
			}
			base = &FieldAccessExpr{At: at, Base: base, Field: fieldTok.lit}
			continue
		}
		return base, nil
	}
}

func (p *parser) parseStructLiteral(typeRef TypeRef) (*StructLitExpr, error) {
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var fields []StructFieldInit
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon || p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		fieldTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenColon); err != nil {
			return nil, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		fields = append(
			fields,
			StructFieldInit{At: fieldTok.pos, Name: fieldTok.lit, Value: value},
		)
		if p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return nil, err
			}
		}
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	return &StructLitExpr{At: typeRef.At, Type: typeRef, Fields: fields}, nil
}

func (p *parser) parseStructCallLiteral(typeRef TypeRef) (*StructLitExpr, error) {
	var fields []StructFieldInit
	for p.cur.typ != TokenRParen && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon || p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		fieldTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenColon); err != nil {
			return nil, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		fields = append(
			fields,
			StructFieldInit{At: fieldTok.pos, Name: fieldTok.lit, Value: value},
		)
		if p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return nil, err
			}
		}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	return &StructLitExpr{At: typeRef.At, Type: typeRef, Fields: fields}, nil
}

func (p *parser) parseLValue() (Expr, error) {
	if p.cur.typ != TokenIdent {
		return nil, p.unexpected("identifier")
	}
	pos := p.cur.pos
	parts, err := p.parsePathPartsWithFields(true)
	if err != nil {
		return nil, err
	}
	expr := buildFieldAccess(parts, pos)
	for p.cur.typ == TokenLBracket {
		if err := p.next(); err != nil {
			return nil, err
		}
		index, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenRBracket); err != nil {
			return nil, err
		}
		expr = &IndexExpr{At: pos, Base: expr, Index: index}
	}
	return expr, nil
}
func buildFieldAccess(parts []string, at Position) Expr {
	if len(parts) == 0 {
		return &IdentExpr{At: at, Name: ""}
	}
	base := Expr(&IdentExpr{At: at, Name: parts[0]})
	for i := 1; i < len(parts); i++ {
		base = &FieldAccessExpr{At: at, Base: base, Field: parts[i]}
	}
	return base
}

func cloneCompoundTarget(expr Expr) Expr {
	switch e := expr.(type) {
	case *IdentExpr:
		return &IdentExpr{At: e.At, Name: e.Name}
	case *FieldAccessExpr:
		return &FieldAccessExpr{At: e.At, Base: cloneCompoundTarget(
			e.Base,
		), Field: e.Field, EnumType: e.EnumType, EnumOrdinal: e.EnumOrdinal}
	case *IndexExpr:
		return &IndexExpr{At: e.At, Base: cloneCompoundTarget(
			e.Base,
		), Index: cloneCompoundTarget(
			e.Index,
		)}
	case *NumberExpr:
		return &NumberExpr{At: e.At, Literal: e.Literal}
	case *FloatExpr:
		copy := *e
		return &copy
	case *CharExpr:
		copy := *e
		return &copy
	case *UnitExpr:
		copy := *e
		return &copy
	case *BoolLitExpr:
		return &BoolLitExpr{At: e.At, Value: e.Value}
	case *NoneLitExpr:
		return &NoneLitExpr{At: e.At}
	case *StringLitExpr:
		return &StringLitExpr{At: e.At, Value: append([]byte(nil), e.Value...)}
	case *UnaryExpr:
		return &UnaryExpr{At: e.At, Op: e.Op, X: cloneCompoundTarget(e.X)}
	case *BinaryExpr:
		return &BinaryExpr{At: e.At, Op: e.Op, Left: cloneCompoundTarget(
			e.Left,
		), Right: cloneCompoundTarget(
			e.Right,
		)}
	case *CallExpr:
		args := make([]Expr, 0, len(e.Args))
		for _, arg := range e.Args {
			args = append(args, cloneCompoundTarget(arg))
		}
		labels := append([]string(nil), e.ArgLabels...)
		typeArgs := append([]TypeRef(nil), e.TypeArgs...)
		return &CallExpr{
			At:           e.At,
			Name:         e.Name,
			TypeArgs:     typeArgs,
			Args:         args,
			ArgLabels:    labels,
			ResolvedType: e.ResolvedType,
		}
	default:
		return expr
	}
}

func (p *parser) expect(tt TokenType) (token, error) {
	if tt == TokenGreater && p.cur.typ == TokenShiftRight {
		left := p.cur
		left.typ, left.lit = TokenGreater, ">"
		p.cur = left
		p.cur.pos.Col++
		return left, nil
	}
	if p.cur.typ != tt {
		return token{}, p.unexpected(TokenName(tt))
	}
	tok := p.cur
	if err := p.next(); err != nil {
		return token{}, err
	}
	return tok, nil
}

func (p *parser) consumeOptionalSemicolon() error {
	if p.cur.typ == TokenSemicolon {
		return p.next()
	}
	return nil
}

func (p *parser) unexpected(expect string) error {
	return diagnosticErrorf(
		p.cur.pos,
		"expected %s, got %s",
		expect,
		TokenName(p.cur.typ),
	)
}

func TokenName(tt TokenType) string {
	switch tt {
	case TokenEOF:
		return "EOF"
	case TokenIdent:
		return "identifier"
	case TokenNumber:
		return "number"
	case TokenString:
		return "string"
	case TokenFloat:
		return "floating-point number"
	case TokenChar:
		return "character"
	case TokenFn:
		return "fn"
	case TokenFun:
		return "fun"
	case TokenLet:
		return "let"
	case TokenVar:
		return "var"
	case TokenVal:
		return "val"
	case TokenConst:
		return "const"
	case TokenModule:
		return "module"
	case TokenImport:
		return "import"
	case TokenPub:
		return "pub"
	case TokenAs:
		return "as"
	case TokenUses:
		return "uses"
	case TokenIf:
		return "if"
	case TokenElse:
		return "else"
	case TokenWhile:
		return "while"
	case TokenFor:
		return "for"
	case TokenIn:
		return "in"
	case TokenEnum:
		return "enum"
	case TokenCase:
		return "case"
	case TokenMatch:
		return "match"
	case TokenTrue:
		return "true"
	case TokenFalse:
		return "false"
	case TokenNone:
		return "none"
	case TokenThrows:
		return "throws"
	case TokenTry:
		return "try"
	case TokenThrow:
		return "throw"
	case TokenCatch:
		return "catch"
	case TokenAsync:
		return "async"
	case TokenAwait:
		return "await"
	case TokenBreak:
		return "break"
	case TokenContinue:
		return "continue"
	case TokenReturn:
		return "return"
	case TokenPrint:
		return "print"
	case TokenUnsafe:
		return "unsafe"
	case TokenTest:
		return "test"
	case TokenExpect:
		return "expect"
	case TokenStruct:
		return "struct"
	case TokenArrow:
		return "->"
	case TokenColon:
		return ":"
	case TokenAssign:
		return "="
	case TokenEqEq:
		return "=="
	case TokenPlus:
		return "+"
	case TokenMinus:
		return "-"
	case TokenLess:
		return "<"
	case TokenStar:
		return "*"
	case TokenSlash:
		return "/"
	case TokenPercent:
		return "%"
	case TokenGreater:
		return ">"
	case TokenGreaterEq:
		return ">="
	case TokenLessEq:
		return "<="
	case TokenBangEq:
		return "!="
	case TokenAmpAmp:
		return "&&"
	case TokenPipePipe:
		return "||"
	case TokenAmp:
		return "&"
	case TokenPipe:
		return "|"
	case TokenCaret:
		return "^"
	case TokenTilde:
		return "~"
	case TokenShiftLeft:
		return "<<"
	case TokenShiftRight:
		return ">>"
	case TokenBang:
		return "!"
	case TokenComma:
		return ","
	case TokenDot:
		return "."
	case TokenRangeUntil:
		return "..<"
	case TokenRangeInclusive:
		return "..="
	case TokenEllipsis:
		return "..."
	case TokenQuestion:
		return "?"
	case TokenLBracket:
		return "["
	case TokenRBracket:
		return "]"
	case TokenLParen:
		return "("
	case TokenRParen:
		return ")"
	case TokenLBrace:
		return "{"
	case TokenRBrace:
		return "}"
	case TokenSemicolon:
		return ";"
	default:
		return "?"
	}
}

// ---- parser_recovery_flow.go ----

func plannedFeatureFromToken(tok token) (string, bool) {
	if tok.typ != TokenIdent {
		return "", false
	}
	switch tok.lit {
	case "class":
		return "class declarations", true
	case "trait":
		return "trait declarations", true
	case "interface":
		return "interface declarations", true
	case "macro":
		return "macro declarations", true
	default:
		return "", false
	}
}

func plannedFeatureError(pos Position, feature string) error {
	return diagnosticErrorf(
		pos,
		"planned feature '%s' is not implemented in the Tetra v1.0 profile",
		feature,
	)
}

func recoverTopLevelPlannedFeatures(
	src []byte,
	filename string,
	topLevel []bool,
) ([]byte, []Diagnostic) {
	lines := strings.Split(string(src), "\n")
	out := make([]string, len(lines))
	var diagnostics []Diagnostic
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimSpace(line)
		out[i] = line
		if trimmed == "" || !topLevel[i] {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}
		featureTok := token{typ: TokenIdent, lit: strings.TrimSuffix(fields[0], ":")}
		feature, ok := plannedFeatureFromToken(featureTok)
		if !ok {
			continue
		}
		msg := fmt.Sprintf(
			"planned feature '%s' is not implemented in the Tetra v1.0 profile",
			feature,
		)
		diagnostics = append(diagnostics, Diagnostic{
			Code:     DiagnosticCodeParse,
			Message:  msg,
			File:     filename,
			Line:     i + 1,
			Column:   firstSourceColumn(line),
			Severity: "error",
			Hint:     hintForDiagnosticMessage(msg),
		})
		out[i] = ""
		for i+1 < len(lines) {
			next := strings.TrimRight(lines[i+1], "\r")
			nextTrimmed := strings.TrimSpace(next)
			if nextTrimmed == "" {
				i++
				out[i] = ""
				continue
			}
			if !topLevel[i+1] {
				i++
				out[i] = ""
				continue
			}
			break
		}
	}
	return []byte(strings.Join(out, "\n")), diagnostics
}

func parseFileDiagnosticsWithTopLevelRecovery(
	src []byte,
	filename string,
	rawSource []byte,
	topLevel []bool,
) (*FileAST, []Diagnostic) {
	lines := strings.Split(string(src), "\n")
	var diagnostics []Diagnostic
	removed := map[int]struct{}{}
	for attempt := 0; attempt <= len(lines); attempt++ {
		file, err := parseFileWithSourceLayout([]byte(strings.Join(lines, "\n")), rawSource, filename)
		if err == nil {
			return file, diagnostics
		}
		diag := adjustDiagnosticForRecoveredSyntheticClose(
			lines,
			diagnosticFromError(err),
			topLevel,
		)
		diagnostics = append(diagnostics, diag)
		if !isRecoverableTopLevelDiagnostic(diag) {
			return nil, diagnostics
		}
		start, end, ok := topLevelDeclarationSpanForDiagnostic(
			lines,
			diagnostics[len(diagnostics)-1],
			topLevel,
		)
		if !ok {
			return nil, diagnostics
		}
		if _, exists := removed[start]; exists {
			return nil, diagnostics
		}
		removed[start] = struct{}{}
		blankSourceSpan(lines, start, end)
	}
	return nil, diagnostics
}

func isRecoverableTopLevelDiagnostic(diagnostic Diagnostic) bool {
	return diagnostic.Message != "invalid UTF-8 encoding"
}

func topLevelDeclarationSpanForDiagnostic(
	lines []string,
	diagnostic Diagnostic,
	topLevel []bool,
) (int, int, bool) {
	if len(lines) == 0 || diagnostic.Line < 1 {
		return 0, 0, false
	}
	idx := diagnostic.Line - 1
	if idx >= len(lines) {
		idx = len(lines) - 1
	}
	if previousIdx, ok := previousDeclarationLineForSyntheticClose(
		lines, idx, diagnostic, topLevel,
	); ok {
		idx = previousIdx
	}
	if previousIdx, ok := previousLineForMissingFlowBody(lines, idx, diagnostic, topLevel); ok {
		idx = previousIdx
	}
	diagnosticIdx := idx
	for ; idx >= 0; idx-- {
		line := strings.TrimRight(lines[idx], "\r")
		if isBlankOrCommentLine(line) {
			continue
		}
		if !topLevel[idx] {
			continue
		}
		if !startsRecoverableTopLevelDeclaration(line) {
			if startsFunctionModifierLine(line) {
				continue
			}
			return 0, 0, false
		}
		start := includeLeadingAttributeLines(lines, idx)
		end := topLevelDeclarationEnd(lines, start, topLevel)
		if diagnosticIdx >= end {
			return 0, 0, false
		}
		return start, end, true
	}
	return 0, 0, false
}

func previousLineForMissingFlowBody(
	lines []string,
	idx int,
	diagnostic Diagnostic,
	topLevel []bool,
) (int, bool) {
	if diagnostic.Message != "expected indented block after ':'" || idx < 1 || idx >= len(lines) {
		return 0, false
	}
	current := strings.TrimRight(lines[idx], "\r")
	if !topLevel[idx] || !startsRecoverableTopLevelDeclaration(current) {
		return 0, false
	}
	for prev := idx - 1; prev >= 0; prev-- {
		line := strings.TrimRight(lines[prev], "\r")
		if isBlankOrCommentLine(line) {
			continue
		}
		return prev, strings.HasSuffix(strings.TrimSpace(line), ":")
	}
	return 0, false
}

func adjustDiagnosticForRecoveredSyntheticClose(
	lines []string,
	diagnostic Diagnostic,
	topLevel []bool,
) Diagnostic {
	idx := diagnostic.Line - 1
	if prev, ok := previousDeclarationLineForSyntheticClose(lines, idx, diagnostic, topLevel); ok {
		diagnostic.Line = prev + 1
		diagnostic.Column = firstSourceColumn(lines[prev])
	}
	return diagnostic
}

func previousDeclarationLineForSyntheticClose(
	lines []string,
	idx int,
	diagnostic Diagnostic,
	topLevel []bool,
) (int, bool) {
	if !strings.Contains(diagnostic.Message, "got }") || idx < 1 || idx >= len(lines) {
		return 0, false
	}
	current := strings.TrimRight(lines[idx], "\r")
	currentIsRecoveryBoundary := isBlankOrCommentLine(current) ||
		(topLevel[idx] && startsRecoverableTopLevelDeclaration(current))
	if !currentIsRecoveryBoundary {
		return 0, false
	}
	for prev := idx - 1; prev >= 0; prev-- {
		line := strings.TrimRight(lines[prev], "\r")
		if isBlankOrCommentLine(line) {
			continue
		}
		if topLevel[prev] {
			return 0, false
		}
		return prev, true
	}
	return 0, false
}

func firstSourceColumn(line string) int {
	for idx, r := range line {
		if r != ' ' && r != '\t' && r != '\r' {
			return idx + 1
		}
	}
	return 1
}

func includeLeadingAttributeLines(lines []string, start int) int {
	for idx := start - 1; idx >= 0; idx-- {
		line := strings.TrimRight(lines[idx], "\r")
		if isBlankOrCommentLine(line) {
			continue
		}
		if !isTopLevelAttributeLine(line) {
			break
		}
		start = idx
	}
	return start
}

func topLevelDeclarationEnd(lines []string, start int, topLevel []bool) int {
	seenDeclarationHeader := !isTopLevelAttributeLine(lines[start])
	functionHeaderOpen := startsFunctionLikeTopLevelDeclaration(lines[start]) &&
		!strings.HasSuffix(strings.TrimSpace(lines[start]), ":")
	for idx := start + 1; idx < len(lines); idx++ {
		line := strings.TrimRight(lines[idx], "\r")
		if isBlankOrCommentLine(line) {
			continue
		}
		if !topLevel[idx] {
			functionHeaderOpen = false
			continue
		}
		if !seenDeclarationHeader {
			if isTopLevelAttributeLine(line) {
				continue
			}
			if startsFunctionLikeTopLevelDeclaration(line) {
				seenDeclarationHeader = true
				functionHeaderOpen = !strings.HasSuffix(strings.TrimSpace(line), ":")
				continue
			}
		}
		if functionHeaderOpen && startsFunctionModifierLine(line) {
			functionHeaderOpen = !strings.HasSuffix(strings.TrimSpace(line), ":")
			continue
		}
		return idx
	}
	return len(lines)
}

func startsFunctionModifierLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	for _, name := range []string{
		"uses", "noalloc", "noblock", "realtime", "nothrow", "privacy", "budget", "consent",
	} {
		if !strings.HasPrefix(trimmed, name) {
			continue
		}
		rest := strings.TrimPrefix(trimmed, name)
		if rest == "" || strings.ContainsAny(rest[:1], " \t(:") {
			return true
		}
	}
	return false
}

func blankSourceSpan(lines []string, start, end int) {
	for idx := start; idx < end && idx < len(lines); idx++ {
		lines[idx] = ""
	}
}

func isBlankOrCommentLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "" || strings.HasPrefix(trimmed, "//")
}

func sourceTopLevelLines(src []byte) []bool {
	lines := strings.Split(string(src), "\n")
	topLevel := make([]bool, len(lines))
	_, literalContinues := literalLines(src)
	for idx, line := range lines {
		indent, _, err := flowIndent(line)
		topLevel[idx] = err == nil && indent == 0 && !literalContinues[idx]
	}
	return topLevel
}

func isTopLevelAttributeLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "@")
}

func startsRecoverableTopLevelDeclaration(line string) bool {
	trimmed := strings.TrimSpace(strings.TrimSuffix(line, ":"))
	if strings.HasPrefix(trimmed, "pub ") {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "pub "))
	}
	if strings.HasPrefix(trimmed, "@") {
		return true
	}
	return startsFunctionLikeTopLevelDeclaration(trimmed) ||
		startsNonFunctionTopLevelDeclaration(trimmed)
}

func startsFunctionLikeTopLevelDeclaration(line string) bool {
	trimmed := strings.TrimSpace(strings.TrimSuffix(line, ":"))
	if strings.HasPrefix(trimmed, "pub ") {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "pub "))
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "fn", "fun", "func":
		return true
	case "async":
		return len(fields) > 1 &&
			(fields[1] == "fn" || fields[1] == "fun" || fields[1] == "func")
	default:
		return false
	}
}

func startsNonFunctionTopLevelDeclaration(line string) bool {
	fields := strings.Fields(strings.TrimSpace(strings.TrimSuffix(line, ":")))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "module",
		"import",
		"capsule",
		"enum",
		"struct",
		"state",
		"view",
		"extension",
		"impl",
		"protocol",
		"actor",
		"var",
		"val",
		"const",
		"closure",
		"property",
		"test":
		return true
	default:
		return false
	}
}

func diagnosticFromError(err error) Diagnostic {
	if diag, ok := DiagnosticForError(err); ok {
		return diag
	}
	return Diagnostic{
		Code:     DiagnosticCodeParse,
		Message:  err.Error(),
		Severity: "error",
		Hint:     hintForDiagnosticMessage(err.Error()),
	}
}

func (p *parser) parseIfLetValue() (Expr, error) {
	if p.cur.typ != TokenIdent {
		return p.parseExpr()
	}
	pos := p.cur.pos
	parts, err := p.parsePathPartsWithFields(true)
	if err != nil {
		return nil, err
	}
	expr := buildFieldAccess(parts, pos)
	for p.cur.typ == TokenLBracket {
		if err := p.next(); err != nil {
			return nil, err
		}
		index, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenRBracket); err != nil {
			return nil, err
		}
		expr = &IndexExpr{At: pos, Base: expr, Index: index}
	}
	return expr, nil
}

func (p *parser) parseIslandStmt() (Stmt, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	size, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenAs); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &IslandStmt{At: pos, Size: size, Name: nameTok.lit, Body: body}, nil
}

func (p *parser) parseUnsafeStmt() (Stmt, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &UnsafeStmt{At: pos, Body: body}, nil
}

func (p *parser) parseDeferStmt() (Stmt, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &DeferStmt{At: pos, Body: body}, nil
}

func (p *parser) parseForRangeStmt() (Stmt, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenIn); err != nil {
		return nil, err
	}
	prevSuppress := p.suppressStructLiteral
	p.suppressStructLiteral = true
	start, err := p.parseExpr()
	p.suppressStructLiteral = prevSuppress
	if err != nil {
		return nil, err
	}
	var end Expr
	var iterable Expr
	if p.cur.typ == TokenRangeUntil {
		if err := p.next(); err != nil {
			return nil, err
		}
		end, err = p.parseExpr()
		if err != nil {
			return nil, err
		}
	} else {
		iterable = start
		start = nil
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ForRangeStmt{
		At:       pos,
		Name:     nameTok.lit,
		Start:    start,
		End:      end,
		Iterable: iterable,
		Body:     body,
	}, nil
}

func (p *parser) parseElseBlock() ([]Stmt, error) {
	if p.cur.typ != TokenElse {
		return nil, nil
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	if p.cur.typ == TokenIf {
		stmt, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		return []Stmt{stmt}, nil
	}
	return p.parseBlock()
}

func (p *parser) parseConditionExpr() (Expr, error) {
	prevSuppress := p.suppressStructLiteral
	p.suppressStructLiteral = true
	cond, err := p.parseExpr()
	p.suppressStructLiteral = prevSuppress
	if err != nil {
		return nil, err
	}
	return cond, nil
}

func (p *parser) parseCallArgs() ([]Expr, []string, error) {
	if p.cur.typ == TokenRParen {
		if _, err := p.expect(TokenRParen); err != nil {
			return nil, nil, err
		}
		return nil, nil, nil
	}
	var args []Expr
	var labels []string
	for {
		label := ""
		if p.cur.typ == TokenIdent && p.peek.typ == TokenColon {
			label = p.cur.lit
			if err := p.next(); err != nil {
				return nil, nil, err
			}
			if _, err := p.expect(TokenColon); err != nil {
				return nil, nil, err
			}
		}
		arg, err := p.parseExpr()
		if err != nil {
			return nil, nil, err
		}
		args = append(args, arg)
		labels = append(labels, label)
		if p.cur.typ != TokenComma {
			break
		}
		if err := p.next(); err != nil {
			return nil, nil, err
		}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, nil, err
	}
	if allCallLabelsEmpty(labels) {
		return args, nil, nil
	}
	return args, labels, nil
}

func allCallLabelsEmpty(labels []string) bool {
	for _, label := range labels {
		if label != "" {
			return false
		}
	}
	return true
}

func (p *parser) parseMatchStmt() (Stmt, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	value, err := p.parseMatchValue()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var cases []MatchCase
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		casePos := p.cur.pos
		if _, err := p.expect(TokenCase); err != nil {
			return nil, err
		}
		isDefault := false
		var pattern Expr
		if p.cur.typ == TokenIdent && p.cur.lit == "_" {
			isDefault = true
			pattern = &IdentExpr{At: p.cur.pos, Name: "_"}
			if err := p.next(); err != nil {
				return nil, err
			}
		} else {
			pattern, err = p.parseMatchPattern()
			if err != nil {
				return nil, err
			}
		}
		var guard Expr
		if p.cur.typ == TokenIf {
			if err := p.next(); err != nil {
				return nil, err
			}
			guard, err = p.parseExpr()
			if err != nil {
				return nil, err
			}
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		cases = append(
			cases,
			MatchCase{
				At:      casePos,
				Pattern: pattern,
				Guard:   guard,
				Default: isDefault,
				Body:    body,
			},
		)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(cases) == 0 {
		return nil, diagnosticErrorf(pos, "match requires at least one case")
	}
	return &MatchStmt{At: pos, Value: value, Cases: cases}, nil
}

func (p *parser) parseMatchExpr() (Expr, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	value, err := p.parseMatchValue()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var cases []MatchExprCase
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		casePos := p.cur.pos
		if _, err := p.expect(TokenCase); err != nil {
			return nil, err
		}
		isDefault := false
		var pattern Expr
		if p.cur.typ == TokenIdent && p.cur.lit == "_" {
			isDefault = true
			pattern = &IdentExpr{At: p.cur.pos, Name: "_"}
			if err := p.next(); err != nil {
				return nil, err
			}
		} else {
			pattern, err = p.parseMatchPattern()
			if err != nil {
				return nil, err
			}
		}
		var guard Expr
		if p.cur.typ == TokenIf {
			if err := p.next(); err != nil {
				return nil, err
			}
			guard, err = p.parseExpr()
			if err != nil {
				return nil, err
			}
		}
		value, err := p.parseMatchExprCaseBlock()
		if err != nil {
			return nil, err
		}
		cases = append(
			cases,
			MatchExprCase{
				At:      casePos,
				Pattern: pattern,
				Guard:   guard,
				Default: isDefault,
				Value:   value,
			},
		)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(cases) == 0 {
		return nil, diagnosticErrorf(pos, "match requires at least one case")
	}
	return &MatchExpr{At: pos, Value: value, Cases: cases}, nil
}

func (p *parser) parseMatchExprCaseBlock() (Expr, error) {
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	value, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	return value, nil
}

func (p *parser) parseCatchExpr() (Expr, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	call, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var cases []CatchExprCase
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		casePos := p.cur.pos
		if _, err := p.expect(TokenCase); err != nil {
			return nil, err
		}
		isDefault := false
		var pattern Expr
		if p.cur.typ == TokenIdent && p.cur.lit == "_" {
			isDefault = true
			pattern = &IdentExpr{At: p.cur.pos, Name: "_"}
			if err := p.next(); err != nil {
				return nil, err
			}
		} else {
			pattern, err = p.parseMatchPattern()
			if err != nil {
				return nil, err
			}
		}
		var guard Expr
		if p.cur.typ == TokenIf {
			if err := p.next(); err != nil {
				return nil, err
			}
			guard, err = p.parseExpr()
			if err != nil {
				return nil, err
			}
		}
		value, err := p.parseMatchExprCaseBlock()
		if err != nil {
			return nil, err
		}
		cases = append(
			cases,
			CatchExprCase{
				At:      casePos,
				Pattern: pattern,
				Guard:   guard,
				Default: isDefault,
				Value:   value,
			},
		)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(cases) == 0 {
		return nil, diagnosticErrorf(pos, "catch requires at least one case")
	}
	return &CatchExpr{At: pos, Call: call, Cases: cases}, nil
}

func (p *parser) parseMatchValue() (Expr, error) {
	if p.cur.typ == TokenIdent {
		pos := p.cur.pos
		parts, err := p.parsePathPartsWithFields(true)
		if err != nil {
			return nil, err
		}
		name := strings.Join(parts, ".")
		typeArgs, hasTypeArgs, err := p.tryParseCallTypeArgs()
		if err != nil {
			return nil, err
		}
		if p.cur.typ == TokenLParen {
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.cur.typ == TokenIdent && p.peek.typ == TokenColon &&
				!isFunctionLikeCallee(parts) {
				typeRef := TypeRef{
					At:       pos,
					Kind:     TypeRefNamed,
					Name:     name,
					TypeArgs: typeArgs,
				}
				lit, err := p.parseStructCallLiteral(typeRef)
				if err != nil {
					return nil, err
				}
				return p.parsePostfix(lit)
			}
			args, labels, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			return p.parsePostfix(
				&CallExpr{
					At:        pos,
					Name:      name,
					TypeArgs:  typeArgs,
					Args:      args,
					ArgLabels: labels,
				},
			)
		}
		if hasTypeArgs {
			return nil, diagnosticErrorf(
				pos,
				"generic type arguments require a call or struct literal",
			)
		}
		return buildFieldAccess(parts, pos), nil
	}
	return p.parseExpr()
}

func (p *parser) parseMatchPatternAtom() (Expr, error) {
	switch p.cur.typ {
	case TokenNumber, TokenFloat, TokenChar, TokenString, TokenTrue, TokenFalse:
		return p.parsePrimary()
	case TokenMinus:
		return p.parseUnary()
	case TokenLParen:
		at := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		items, err := p.parsePatternList(TokenRParen)
		if err != nil {
			return nil, err
		}
		return &CallExpr{At: at, Name: TuplePatternCall, Args: items}, nil
	case TokenIdent:
		pos := p.cur.pos
		parts, err := p.parsePathParts()
		if err != nil {
			return nil, err
		}
		var base TypeRef
		if args, typed, err := p.tryParseTypeArgsBefore(TokenDot); err != nil {
			return nil, err
		} else if typed {
			if _, err := p.expect(TokenDot); err != nil {
				return nil, err
			}
			member, err := p.expectPathPart()
			if err != nil {
				return nil, err
			}
			base = TypeRef{At: pos, Kind: TypeRefNamed, Name: strings.Join(parts, "."), TypeArgs: args}
			typeName := surfaceTextTypeKeyV1(base)
			parts = []string{typeName, member.lit}
		}
		if p.cur.typ == TokenLParen {
			if len(parts) == 1 && parts[0] == "some" {
				if err := p.next(); err != nil {
					return nil, err
				}
				pattern, err := p.parseMatchPattern()
				if err != nil {
					return nil, err
				}
				if p.cur.typ == TokenComma {
					return nil, diagnosticErrorf(
						p.cur.pos,
						"some pattern expects one binding",
					)
				}
				if _, err := p.expect(TokenRParen); err != nil {
					return nil, err
				}
				if id, ok := pattern.(*IdentExpr); ok && id.Name != "_" {
					return &SomePatternExpr{At: pos, Name: id.Name}, nil
				}
				return &CallExpr{At: pos, Name: SomePatternCall, Args: []Expr{pattern}}, nil
			}
			if len(parts) >= 2 {
				payloadPos := p.cur.pos
				if err := p.next(); err != nil {
					return nil, err
				}
				if p.cur.typ == TokenRParen {
					return nil, diagnosticErrorf(payloadPos, "enum payload pattern requires at least one binding")
				}
				items, err := p.parsePatternList(TokenRParen)
				if err != nil {
					return nil, err
				}
				typeName := strings.Join(parts[:len(parts)-1], ".")
				caseName := parts[len(parts)-1]
				bindings, simple, err := simplePatternBindings(items, pos)
				if err != nil {
					return nil, err
				}
				if !simple {
					if base.Name == "" {
						base = TypeRef{At: pos, Name: typeName}
					}
					return &CallExpr{
						At: pos, Name: EnumPatternPrefix + caseName, TypeArgs: []TypeRef{base}, Args: items,
					}, nil
				}
				return &EnumCasePatternExpr{
					At:         pos,
					TypeName:   typeName,
					CaseName:   caseName,
					Bindings:   bindings,
					HasPayload: true,
				}, nil
			}
			return nil, diagnosticErrorf(
				pos,
				"payload match patterns require qualified enum case syntax",
			)
		}
		return buildFieldAccess(parts, pos), nil
	case TokenNone:
		tok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		return &NoneLitExpr{At: tok.pos}, nil
	default:
		return nil, p.unexpected("match pattern")
	}
}

func (p *parser) expectPayloadBindingIdent(context string) (token, error) {
	tok, err := p.expect(TokenIdent)
	if err != nil {
		return token{}, err
	}
	if tok.lit == "_" {
		return token{}, diagnosticErrorf(
			tok.pos,
			"%s must be a named identifier",
			context,
		)
	}
	return tok, nil
}

// ---- parser_types_stmt_core.go ----

func (p *parser) parseFunctionModifiers() ([]string, []SemanticClause, error) {
	var uses []string
	var clauses []SemanticClause
	seenUses := false
	seenClauses := map[string]Position{}
	for {
		if p.cur.typ == TokenUses {
			if seenUses {
				return nil, nil, diagnosticErrorf(p.cur.pos, "duplicate uses clause")
			}
			seenUses = true
			if err := p.next(); err != nil {
				return nil, nil, err
			}
			for {
				capability, err := p.parsePath()
				if err != nil {
					return nil, nil, err
				}
				uses = append(uses, capability)
				if p.cur.typ != TokenComma {
					break
				}
				if err := p.next(); err != nil {
					return nil, nil, err
				}
			}
			continue
		}
		clause, ok, err := p.parseSemanticClause()
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			break
		}
		if first, exists := seenClauses[clause.Name]; exists {
			return nil, nil, diagnosticErrorf(
				clause.At,
				"duplicate semantic clause '%s' (first at %s)",
				clause.Name,
				FormatPos(first),
			)
		}
		seenClauses[clause.Name] = clause.At
		clauses = append(clauses, clause)
	}
	return uses, clauses, nil
}

func (p *parser) parseSemanticClause() (SemanticClause, bool, error) {
	if p.cur.typ != TokenIdent {
		return SemanticClause{}, false, nil
	}
	switch p.cur.lit {
	case "noalloc", "noblock", "realtime", "nothrow", "privacy":
		clause := SemanticClause{At: p.cur.pos, Name: p.cur.lit}
		if err := p.next(); err != nil {
			return SemanticClause{}, false, err
		}
		if p.cur.typ == TokenLParen {
			return SemanticClause{}, false, diagnosticErrorf(
				clause.At,
				"semantic clause '%s' does not take arguments",
				clause.Name,
			)
		}
		return clause, true, nil
	case "budget":
		clause := SemanticClause{At: p.cur.pos, Name: "budget"}
		if err := p.next(); err != nil {
			return SemanticClause{}, false, err
		}
		if _, err := p.expect(TokenLParen); err != nil {
			return SemanticClause{}, false, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return SemanticClause{}, false, err
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return SemanticClause{}, false, err
		}
		clause.Value = value
		return clause, true, nil
	case "consent":
		clause := SemanticClause{At: p.cur.pos, Name: "consent"}
		if err := p.next(); err != nil {
			return SemanticClause{}, false, err
		}
		if _, err := p.expect(TokenLParen); err != nil {
			return SemanticClause{}, false, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return SemanticClause{}, false, err
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return SemanticClause{}, false, err
		}
		clause.Value = value
		return clause, true, nil
	default:
		return SemanticClause{}, false, nil
	}
}

func (p *parser) parseTypeParams() ([]string, error) {
	names, _, err := p.parseTypeParamsWithBounds(false)
	return names, err
}

func (p *parser) parseTypeParamsWithBounds(
	allowBounds bool,
) ([]string, []TypeParamBound, error) {
	if p.cur.typ != TokenLess {
		return nil, nil, nil
	}
	if err := p.next(); err != nil {
		return nil, nil, err
	}
	var out []string
	var bounds []TypeParamBound
	seen := map[string]struct{}{}
	for {
		tok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, nil, err
		}
		if _, exists := seen[tok.lit]; exists {
			return nil, nil, diagnosticErrorf(
				tok.pos,
				"duplicate type parameter '%s'",
				tok.lit,
			)
		}
		seen[tok.lit] = struct{}{}
		out = append(out, tok.lit)
		if p.cur.typ == TokenColon {
			if !allowBounds {
				return nil, nil, diagnosticErrorf(
					p.cur.pos,
					"generic type parameter bounds are only supported on functions",
				)
			}
			if err := p.next(); err != nil {
				return nil, nil, err
			}
			bound, err := p.parseTypeRef()
			if err != nil {
				return nil, nil, err
			}
			bounds = append(
				bounds,
				TypeParamBound{At: tok.pos, Name: tok.lit, Bound: bound},
			)
		}
		if p.cur.typ != TokenComma {
			break
		}
		if err := p.next(); err != nil {
			return nil, nil, err
		}
	}
	if _, err := p.expect(TokenGreater); err != nil {
		return nil, nil, err
	}
	return out, bounds, nil
}

func (p *parser) tryParseCallTypeArgs() ([]TypeRef, bool, error) {
	return p.tryParseTypeArgsBefore(TokenLParen)
}

func (p *parser) tryParseStructLiteralTypeArgs() ([]TypeRef, bool, error) {
	return p.tryParseTypeArgsBefore(TokenLBrace)
}

func (p *parser) tryParseTypeArgsBefore(next TokenType) ([]TypeRef, bool, error) {
	if p.cur.typ != TokenLess {
		return nil, false, nil
	}
	savedLexer := *p.l
	savedCur := p.cur
	savedPeek := p.peek
	restore := func() {
		*p.l = savedLexer
		p.cur = savedCur
		p.peek = savedPeek
	}
	if err := p.next(); err != nil {
		restore()
		return nil, false, err
	}
	var args []TypeRef
	for {
		arg, err := p.parseTypeRef()
		if err != nil {
			restore()
			return nil, false, nil
		}
		args = append(args, arg)
		if p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				restore()
				return nil, false, err
			}
			continue
		}
		break
	}
	if p.cur.typ != TokenGreater && p.cur.typ != TokenShiftRight {
		restore()
		return nil, false, nil
	}
	if _, err := p.expect(TokenGreater); err != nil {
		restore()
		return nil, false, err
	}
	if p.cur.typ != next {
		restore()
		return nil, false, nil
	}
	return args, true, nil
}

func (p *parser) parseTypeArgs() ([]TypeRef, error) {
	if _, err := p.expect(TokenLess); err != nil {
		return nil, err
	}
	var args []TypeRef
	for {
		arg, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		if p.cur.typ != TokenComma {
			break
		}
		if err := p.next(); err != nil {
			return nil, err
		}
	}
	if _, err := p.expect(TokenGreater); err != nil {
		return nil, err
	}
	return args, nil
}

func (p *parser) parsePath() (string, error) {
	parts, err := p.parsePathParts()
	if err != nil {
		return "", err
	}
	return strings.Join(parts, "."), nil
}

func (p *parser) parseImportPath() (string, []string, error) {
	first, err := p.expectPathPart()
	if err != nil {
		return "", nil, err
	}
	parts := []string{first.lit}
	for p.cur.typ == TokenDot {
		if err := p.next(); err != nil {
			return "", nil, err
		}
		if p.cur.typ == TokenLBrace {
			items, err := p.parseImportItems()
			if err != nil {
				return "", nil, err
			}
			return strings.Join(parts, "."), items, nil
		}
		partTok, err := p.expectPathPart()
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, partTok.lit)
	}
	return strings.Join(parts, "."), nil, nil
}

func (p *parser) parseImportItems() ([]string, error) {
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var items []string
	seen := map[string]struct{}{}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		tok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[tok.lit]; exists {
			return nil, diagnosticErrorf(
				tok.pos,
				"duplicate selective import '%s'",
				tok.lit,
			)
		}
		seen[tok.lit] = struct{}{}
		items = append(items, tok.lit)
		if p.cur.typ != TokenComma {
			break
		}
		if err := p.next(); err != nil {
			return nil, err
		}
	}
	if len(items) == 0 {
		return nil, diagnosticErrorf(
			p.cur.pos,
			"selective import requires at least one name",
		)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	return items, nil
}

func (p *parser) parsePathParts() ([]string, error) {
	return p.parsePathPartsWithFields(false)
}

func (p *parser) parsePathPartsWithFields(fields bool) ([]string, error) {
	first, err := p.expectPathPart()
	if err != nil {
		return nil, err
	}
	parts := []string{first.lit}
	for p.cur.typ == TokenDot {
		if err := p.next(); err != nil {
			return nil, err
		}
		next := p.expectPathPart
		if fields {
			next = p.expectFieldPathPart
		}
		partTok, err := next()
		if err != nil {
			return nil, err
		}
		parts = append(parts, partTok.lit)
	}
	return parts, nil
}

func (p *parser) expectPathPart() (token, error) {
	switch p.cur.typ {
	case TokenIdent, TokenTest, TokenAsync:
		tok := p.cur
		if err := p.next(); err != nil {
			return token{}, err
		}
		return tok, nil
	default:
		return token{}, p.unexpected("identifier")
	}
}

func (p *parser) parseParams() ([]ParamDecl, error) {
	return p.parseFixedParams(false, nil)
}

// MoveParamOwnership is resolved to a copy or consume when a generic function
// is instantiated. It is not a physical calling convention.
const MoveParamOwnership = "move"

func (p *parser) parseFixedParams(variadic bool, moveTypes []string) ([]ParamDecl, error) {
	if p.cur.typ == TokenRParen {
		return nil, nil
	}
	var params []ParamDecl
	for {
		if variadic && p.cur.typ == TokenEllipsis {
			break
		}
		nameTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenColon); err != nil {
			return nil, err
		}
		ownership := ""
		move := p.cur.lit == MoveParamOwnership && p.peek.typ == TokenIdent
		if p.cur.typ == TokenIdent && (isOwnershipMarker(p.cur.lit) || move) {
			ownershipTok := p.cur
			ownership = ownershipTok.lit
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.cur.typ == TokenIdent && isOwnershipMarker(p.cur.lit) {
				return nil, diagnosticErrorf(
					p.cur.pos,
					("ownership marker '%s' cannot follow ownership marker '%s'; use " +
						"exactly one of borrow, inout, or consume before the parameter type"),
					p.cur.lit,
					ownershipTok.lit,
				)
			}
			if !p.startsTypeRef() {
				return nil, diagnosticErrorf(
					ownershipTok.pos,
					"ownership marker '%s' must be followed by a parameter type",
					ownershipTok.lit,
				)
			}
		}
		typeRef, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		if move && (typeRef.Kind != TypeRefNamed || len(typeRef.TypeArgs) != 0 ||
			!slices.Contains(moveTypes, typeRef.Name)) {
			return nil, diagnosticErrorf(typeRef.At, "move requires a bare function type parameter")
		}
		params = append(
			params,
			ParamDecl{
				At:        nameTok.pos,
				Name:      nameTok.lit,
				Type:      typeRef,
				Ownership: ownership,
			},
		)
		if p.cur.typ != TokenComma {
			if variadic && p.cur.typ == TokenEllipsis {
				return nil, p.unexpected("comma before ...")
			}
			break
		}
		if err := p.next(); err != nil {
			return nil, err
		}
	}
	return params, nil
}

func isOwnershipMarker(name string) bool {
	return name == "borrow" || name == "inout" || name == "consume"
}

func (p *parser) startsTypeRef() bool {
	return p.cur.typ == TokenIdent || p.cur.typ == TokenFn ||
		p.cur.typ == TokenLBracket || p.cur.typ == TokenLParen || p.cur.typ == TokenStar
}

func numberExprFromToken(tok token) (*NumberExpr, error) {
	return &NumberExpr{At: tok.pos, Literal: tok.integer}, nil
}

func integerLiteralRangeError(tok token) error {
	return diagnosticErrorf(
		tok.pos,
		"integer literal %s exceeds array-length range 0..2147483647",
		tok.lit,
	)
}

func isFunctionLikeCallee(parts []string) bool {
	if len(parts) == 0 {
		return false
	}
	name := parts[len(parts)-1]
	if name == "" {
		return false
	}
	ch := name[0]
	return ch == '_' || (ch >= 'a' && ch <= 'z')
}

func (p *parser) parseStructDecl(public bool) (*StructDecl, error) {
	return p.parseStructDeclWithRepr(public, StructReprDefault)
}

func (p *parser) parseStructDeclWithRepr(
	public bool,
	repr string,
) (*StructDecl, error) {
	isUnion := p.cur.typ == TokenIdent && p.cur.lit == "union"
	if p.cur.typ != TokenStruct && !isUnion {
		return nil, p.unexpected("struct")
	}
	if _, err := StructRepresentation(repr); err != nil {
		return nil, diagnosticErrorf(p.cur.pos, "%v", err)
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	typeParams, err := p.parseTypeParams()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var fields []FieldDecl
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon || p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		fieldPublic := p.cur.typ == TokenPub
		if fieldPublic {
			if err := p.next(); err != nil {
				return nil, err
			}
		}
		fieldTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenColon); err != nil {
			return nil, err
		}
		typ, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		fields = append(
			fields,
			FieldDecl{At: fieldTok.pos, Name: fieldTok.lit, Type: typ, Public: fieldPublic},
		)
		if p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	return &StructDecl{
		At:         nameTok.pos,
		Name:       nameTok.lit,
		TypeParams: typeParams,
		Repr:       repr,
		Public:     public,
		Union:      isUnion,
		Fields:     fields,
	}, nil
}

func (p *parser) parseEnumDecl(public bool) (*EnumDecl, error) {
	if p.cur.typ != TokenEnum {
		return nil, p.unexpected("enum")
	}
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	typeParams, err := p.parseTypeParams()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var cases []EnumCaseDecl
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon || p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		casePos := p.cur.pos
		if _, err := p.expect(TokenCase); err != nil {
			return nil, err
		}
		nameTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		payload, hasPayload, err := p.parseEnumCasePayload()
		if err != nil {
			return nil, err
		}
		cases = append(
			cases,
			EnumCaseDecl{
				At:         casePos,
				Name:       nameTok.lit,
				Payload:    payload,
				HasPayload: hasPayload,
			},
		)
		if p.cur.typ == TokenComma || p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
		}
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(cases) == 0 {
		return nil, diagnosticErrorf(
			pos,
			"enum '%s' must declare at least one case",
			nameTok.lit,
		)
	}
	return &EnumDecl{
		At: pos, Name: nameTok.lit, Public: public, TypeParams: typeParams, Cases: cases,
	}, nil
}

func (p *parser) parseEnumCasePayload() ([]TypeRef, bool, error) {
	if p.cur.typ != TokenLParen {
		return nil, false, nil
	}
	payloadPos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, false, err
	}
	if p.cur.typ == TokenRParen {
		return nil, false, diagnosticErrorf(
			payloadPos,
			"enum payload list must contain at least one type",
		)
	}
	var payload []TypeRef
	for {
		typ, err := p.parseTypeRef()
		if err != nil {
			return nil, false, err
		}
		payload = append(payload, typ)
		if p.cur.typ != TokenComma {
			break
		}
		commaPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, false, err
		}
		if p.cur.typ == TokenRParen {
			return nil, false, diagnosticErrorf(
				commaPos,
				"enum payload declaration does not allow a trailing comma",
			)
		}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, false, err
	}
	return payload, true, nil
}

func (p *parser) parseTypeRef() (TypeRef, error) {
	ref, err := p.parseTypeRefPrimary()
	if err != nil {
		return TypeRef{}, err
	}
	for p.cur.typ == TokenQuestion {
		at := p.cur.pos
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		elem := ref
		ref = TypeRef{At: at, Kind: TypeRefOptional, Elem: &elem}
	}
	return ref, nil
}

func (p *parser) parseReturnTypeRef() (TypeRef, string, error) {
	ownership := ""
	if p.cur.typ == TokenIdent && p.cur.lit == "borrow" {
		ownershipTok := p.cur
		ownership = ownershipTok.lit
		if err := p.next(); err != nil {
			return TypeRef{}, "", err
		}
		if p.cur.typ == TokenIdent && isOwnershipMarker(p.cur.lit) {
			return TypeRef{}, "", diagnosticErrorf(
				p.cur.pos,
				("ownership marker '%s' cannot follow return ownership marker " +
					"'%s'; use exactly one return ownership marker before the return type"),
				p.cur.lit,
				ownershipTok.lit,
			)
		}
		if !p.startsTypeRef() {
			return TypeRef{}, "", diagnosticErrorf(
				ownershipTok.pos,
				"expected return type after `borrow`",
			)
		}
	}
	ref, err := p.parseTypeRef()
	if err != nil {
		return TypeRef{}, "", err
	}
	return ref, ownership, nil
}

func (p *parser) parseTypeRefPrimary() (TypeRef, error) {
	if p.cur.typ == TokenIdent && p.cur.lit == "extern" && p.peek.typ == TokenString {
		return p.parseCFunctionType()
	}
	if p.cur.typ == TokenIdent && p.cur.lit == "dyn" {
		at := p.cur.pos
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		protocol, err := p.parseTypeRefPrimary()
		if err != nil {
			return TypeRef{}, err
		}
		if protocol.Kind != TypeRefNamed || len(protocol.TypeArgs) != 0 {
			return TypeRef{}, diagnosticErrorf(at, "dyn expects a protocol name")
		}
		return TypeRef{At: at, Kind: TypeRefDynamic, Elem: &protocol}, nil
	}
	if p.cur.typ == TokenStar {
		return p.parseRawPointerType()
	}
	if p.cur.typ == TokenLParen {
		return p.parseGroupedTypeRefV4()
	}
	if p.cur.typ == TokenFn {
		return p.parseFunctionTypeRef()
	}
	if p.cur.typ == TokenLBracket {
		at := p.cur.pos
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		if p.cur.typ == TokenRBracket {
			if err := p.next(); err != nil {
				return TypeRef{}, err
			}
			grouped := p.cur.typ == TokenLParen
			elem, err := p.parseTypeRef()
			if err != nil {
				return TypeRef{}, err
			}
			ref := TypeRef{At: at, Kind: TypeRefSlice, Elem: &elem}
			markGroupedCollectionElementV4(&ref, grouped)
			return ref, nil
		}
		if p.cur.typ != TokenNumber {
			return TypeRef{}, p.unexpected("number or ]")
		}
		lenTok := p.cur
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		if _, err := p.expect(TokenRBracket); err != nil {
			return TypeRef{}, err
		}
		if lenTok.integer.Suffix != IntegerLiteralSuffixNone {
			return TypeRef{}, diagnosticErrorf(
				lenTok.pos,
				"array length integer literal %s must not have a suffix",
				lenTok.lit,
			)
		}
		if lenTok.integer.MagnitudeU64 > uint64(^uint32(0)>>1) {
			return TypeRef{}, integerLiteralRangeError(lenTok)
		}
		grouped := p.cur.typ == TokenLParen
		elem, err := p.parseTypeRef()
		if err != nil {
			return TypeRef{}, err
		}
		ref := TypeRef{
			At:   at,
			Kind: TypeRefArray,
			Elem: &elem,
			Len:  int(lenTok.integer.MagnitudeU64),
		}
		markGroupedCollectionElementV4(&ref, grouped)
		return ref, nil
	}

	first, err := p.expect(TokenIdent)
	if err != nil {
		return TypeRef{}, err
	}
	parts := []string{first.lit}
	for p.cur.typ == TokenDot {
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		partTok, err := p.expect(TokenIdent)
		if err != nil {
			return TypeRef{}, err
		}
		parts = append(parts, partTok.lit)
	}
	typeArgs, err := p.parseOptionalNamedTypeArgs()
	if err != nil {
		return TypeRef{}, err
	}
	return TypeRef{
		At:       first.pos,
		Kind:     TypeRefNamed,
		Name:     strings.Join(parts, "."),
		TypeArgs: typeArgs,
	}, nil
}

func (p *parser) parseFunctionTypeRef() (TypeRef, error) {
	at := p.cur.pos
	if _, err := p.expect(TokenFn); err != nil {
		return TypeRef{}, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return TypeRef{}, err
	}
	params := make([]TypeRef, 0, 2)
	paramOwnership := make([]string, 0, 2)
	for p.cur.typ != TokenRParen {
		ownership := ""
		if p.cur.typ == TokenIdent && isOwnershipMarker(p.cur.lit) {
			ownershipTok := p.cur
			ownership = ownershipTok.lit
			if err := p.next(); err != nil {
				return TypeRef{}, err
			}
			if p.cur.typ == TokenIdent && isOwnershipMarker(p.cur.lit) {
				return TypeRef{}, diagnosticErrorf(
					p.cur.pos,
					("ownership marker '%s' cannot follow ownership marker '%s'; use " +
						"exactly one of borrow, inout, or consume before the function type " +
						"parameter"),
					p.cur.lit,
					ownershipTok.lit,
				)
			}
			if !p.startsTypeRef() {
				return TypeRef{}, diagnosticErrorf(
					ownershipTok.pos,
					"ownership marker '%s' must be followed by a function type parameter",
					ownershipTok.lit,
				)
			}
		}
		param, err := p.parseTypeRef()
		if err != nil {
			return TypeRef{}, err
		}
		params = append(params, param)
		paramOwnership = append(paramOwnership, ownership)
		if p.cur.typ != TokenComma {
			break
		}
		commaPos := p.cur.pos
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		if p.cur.typ == TokenRParen {
			return TypeRef{}, diagnosticErrorf(
				commaPos,
				"function type parameter list does not allow a trailing comma",
			)
		}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return TypeRef{}, err
	}
	if _, err := p.expect(TokenArrow); err != nil {
		return TypeRef{}, err
	}
	ret, returnOwnership, err := p.parseReturnTypeRef()
	if err != nil {
		return TypeRef{}, err
	}
	var throws *TypeRef
	if p.cur.typ == TokenThrows {
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		throwRef, err := p.parseTypeRef()
		if err != nil {
			return TypeRef{}, err
		}
		throws = &throwRef
	}
	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return TypeRef{}, err
	}
	if len(clauses) > 0 {
		return TypeRef{}, diagnosticErrorf(
			clauses[0].At,
			"semantic clauses are not allowed in function types",
		)
	}
	return TypeRef{
		At:              at,
		Kind:            TypeRefFunction,
		Params:          params,
		ParamOwnership:  paramOwnership,
		Return:          &ret,
		ReturnOwnership: returnOwnership,
		Throws:          throws,
		Uses:            uses,
	}, nil
}

func (p *parser) parseOptionalNamedTypeArgs() ([]TypeRef, error) {
	if p.cur.typ != TokenLess {
		return nil, nil
	}
	if !p.castType {
		return p.parseTypeArgs()
	}
	// A less-than operator can follow a cast type without type arguments.
	current, next, lexer := p.cur, p.peek, *p.l
	args, err := p.parseTypeArgs()
	if err != nil {
		p.cur, p.peek, *p.l = current, next, lexer
		return nil, nil
	}
	return args, nil
}

func (p *parser) parseBlock() ([]Stmt, error) {
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var stmts []Stmt
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		stmt, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, stmt)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	return stmts, nil
}

func (p *parser) parseStmt() (Stmt, error) {
	switch p.cur.typ {
	case TokenPrint:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenLParen); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &PrintStmt{At: pos, Value: expr}, nil
	case TokenExpect:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		cond, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &ExpectStmt{At: pos, Cond: cond}, nil
	case TokenFree:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenLParen); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &FreeStmt{At: pos, Value: expr, Implicit: false}, nil
	case TokenUnsafe:
		return p.parseUnsafeStmt()
	case TokenReturn:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.allowUnitReturn &&
			(p.cur.typ == TokenRBrace || p.cur.typ == TokenSemicolon || p.cur.pos.Line > pos.Line) {
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			return &ReturnStmt{At: pos, Value: &UnitExpr{At: pos}}, nil
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &ReturnStmt{At: pos, Value: expr}, nil
	case TokenThrow:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &ThrowStmt{At: pos, Value: expr}, nil
	case TokenBreak:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &BreakStmt{At: pos}, nil
	case TokenContinue:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &ContinueStmt{At: pos}, nil
	case TokenLet, TokenVar, TokenVal, TokenConst:
		pos := p.cur.pos
		declTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		nameTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		typeRef := TypeRef{At: pos, Kind: TypeRefNamed, Name: ""}
		if p.cur.typ == TokenColon {
			if err := p.next(); err != nil {
				return nil, err
			}
			parsed, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			typeRef = parsed
		}
		if _, err := p.expect(TokenAssign); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		mutable := declTok.typ == TokenVar
		return &LetStmt{
			At:      pos,
			Name:    nameTok.lit,
			Type:    typeRef,
			Mutable: mutable,
			Const:   declTok.typ == TokenConst,
			Value:   expr,
		}, nil
	case TokenIf:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.cur.typ == TokenLet {
			if err := p.next(); err != nil {
				return nil, err
			}
			pattern, err := p.parseMatchPattern()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenAssign); err != nil {
				return nil, err
			}
			value, err := p.parseIfLetValue()
			if err != nil {
				return nil, err
			}
			thenBlock, err := p.parseBlock()
			if err != nil {
				return nil, err
			}
			elseBlock, err := p.parseElseBlock()
			if err != nil {
				return nil, err
			}
			name := ""
			if ident, ok := pattern.(*IdentExpr); ok {
				name = ident.Name
				pattern = nil
			}
			return &IfLetStmt{
				At:      pos,
				Name:    name,
				Pattern: pattern,
				Value:   value,
				Then:    thenBlock,
				Else:    elseBlock,
			}, nil
		}
		cond, err := p.parseConditionExpr()
		if err != nil {
			return nil, err
		}
		thenBlock, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		elseBlock, err := p.parseElseBlock()
		if err != nil {
			return nil, err
		}
		return &IfStmt{At: pos, Cond: cond, Then: thenBlock, Else: elseBlock}, nil
	case TokenWhile:
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		cond, err := p.parseConditionExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		return &WhileStmt{At: pos, Cond: cond, Body: body}, nil
	case TokenFor:
		return p.parseForRangeStmt()
	case TokenMatch:
		return p.parseMatchStmt()
	case TokenFn, TokenFun:
		pos := p.cur.pos
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &ExprStmt{At: pos, Expr: expr}, nil
	case TokenIdent:
		if p.cur.lit == "drop" && p.peek.typ == TokenLParen {
			return p.parseDropStmt()
		}
		if p.cur.lit == "asm" && p.peek.typ == TokenLParen {
			return p.parseInlineAssembly()
		}
		if p.cur.lit == "defer" {
			return p.parseDeferStmt()
		}
		if feature, ok := plannedFeatureFromToken(p.cur); ok {
			return nil, plannedFeatureError(p.cur.pos, feature)
		}
		if p.cur.lit == "island" && p.peek.typ == TokenLParen {
			return p.parseIslandStmt()
		}
		pos := p.cur.pos
		parts, err := p.parsePathPartsWithFields(true)
		if err != nil {
			return nil, err
		}
		typeArgs, _, err := p.tryParseCallTypeArgs()
		if err != nil {
			return nil, err
		}
		if p.cur.typ == TokenLParen {
			name := strings.Join(parts, ".")
			if err := p.next(); err != nil {
				return nil, err
			}
			if p.cur.typ == TokenIdent && p.peek.typ == TokenColon {
				if !isFunctionLikeCallee(parts) {
					typeRef := TypeRef{
						At:       pos,
						Kind:     TypeRefNamed,
						Name:     name,
						TypeArgs: typeArgs,
					}
					lit, err := p.parseStructCallLiteral(typeRef)
					if err != nil {
						return nil, err
					}
					if p.cur.typ == TokenAssign {
						return nil, diagnosticErrorf(
							pos,
							"cannot assign to struct literal",
						)
					}
					if err := p.consumeOptionalSemicolon(); err != nil {
						return nil, err
					}
					return &ExprStmt{At: pos, Expr: lit}, nil
				}
			}
			args, labels, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			callExpr := &CallExpr{
				At:        pos,
				Name:      name,
				TypeArgs:  typeArgs,
				Args:      args,
				ArgLabels: labels,
			}
			if p.cur.typ != TokenAssign {
				if err := p.consumeOptionalSemicolon(); err != nil {
					return nil, err
				}
				return &ExprStmt{At: pos, Expr: callExpr}, nil
			}
			return nil, diagnosticErrorf(pos, "cannot assign to function call")
		}
		expr := buildFieldAccess(parts, pos)
		for p.cur.typ == TokenLBracket {
			if err := p.next(); err != nil {
				return nil, err
			}
			index, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenRBracket); err != nil {
				return nil, err
			}
			expr = &IndexExpr{At: pos, Base: expr, Index: index}
		}
		op, opPos, err := p.parseAssignmentOp()
		if err != nil {
			return nil, err
		}
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		compoundValue := Expr(nil)
		if op != 0 {
			compoundValue = value
			value = &BinaryExpr{
				At:    opPos,
				Op:    op,
				Left:  cloneCompoundTarget(expr),
				Right: value,
			}
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		return &AssignStmt{
			At:            pos,
			Target:        expr,
			Value:         value,
			Op:            op,
			CompoundValue: compoundValue,
		}, nil
	default:
		if feature, ok := plannedFeatureFromToken(p.cur); ok {
			return nil, plannedFeatureError(p.cur.pos, feature)
		}
		return nil, p.unexpected("statement")
	}
}

func (p *parser) parseDropStmt() (Stmt, error) {
	pos := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	return &DropStmt{At: pos, Value: expr}, nil
}

func (p *parser) parseAssignmentOp() (TokenType, Position, error) {
	if p.cur.typ == TokenAssign {
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return 0, Position{}, err
		}
		return 0, pos, nil
	}
	if isCompoundAssignmentOp(p.cur.typ) && p.peek.typ == TokenAssign {
		op := p.cur.typ
		pos := p.cur.pos
		if err := p.next(); err != nil {
			return 0, Position{}, err
		}
		if _, err := p.expect(TokenAssign); err != nil {
			return 0, Position{}, err
		}
		return op, pos, nil
	}
	_, err := p.expect(TokenAssign)
	return 0, Position{}, err
}

func isCompoundAssignmentOp(tt TokenType) bool {
	switch tt {
	case TokenPlus, TokenMinus, TokenStar, TokenSlash, TokenPercent,
		TokenAmp, TokenPipe, TokenCaret, TokenShiftLeft, TokenShiftRight:
		return true
	default:
		return false
	}
}
