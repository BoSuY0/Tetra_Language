package compiler

import (
	"bytes"
	"context"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

type LSPEditorFile struct {
	Path     string
	Source   []byte
	ReadOnly bool
	Types    LSPLocalTypes
}

// LSPEditorRange uses zero-based lines and byte columns.
type LSPEditorRange struct {
	Path             string
	Line, Start, End int
}

type LSPEditorSymbol struct {
	Name, Kind, Detail, Documentation string
	Range                             LSPEditorRange
	ReadOnly                          bool
	doc                               *editorFile
	decl, from, until                 int
	ref                               frontend.TypeRef
	resolved                          string
	value                             frontend.Expr
	owner                             string
	params                            []frontend.ParamDecl
	public                            bool
	inferred                          bool
	mutable                           bool
}

type LSPEditorHint struct {
	Range LSPEditorRange
	Label string
	Kind  int
}

type LSPIndex struct {
	files   map[string]*editorFile
	modules map[string]map[string]*LSPEditorSymbol
	members map[string]map[string]*LSPEditorSymbol
	refs    map[*LSPEditorSymbol][]LSPEditorRange
}

type editorFile struct {
	LSPEditorFile
	syntax  *frontend.FileAST
	tokens  []frontend.EditorToken
	local   []*LSPEditorSymbol
	module  string
	decls   map[int]*LSPEditorSymbol
	bind    map[int]*LSPEditorSymbol
	imports map[string]string
	items   map[string]string
	lines   []int
	hints   []LSPEditorHint
}

func BuildLSPIndex(ctx context.Context, files []LSPEditorFile) *LSPIndex {
	index := &LSPIndex{
		files: map[string]*editorFile{}, modules: map[string]map[string]*LSPEditorSymbol{},
		members: map[string]map[string]*LSPEditorSymbol{},
		refs:    map[*LSPEditorSymbol][]LSPEditorRange{},
	}
	for _, file := range files {
		if ctx.Err() != nil {
			return index
		}
		doc := index.addFile(file)
		if doc.syntax != nil {
			index.declarations(doc)
		}
	}
	for _, file := range files {
		if ctx.Err() != nil {
			return index
		}
		index.link(index.files[file.Path])
	}
	return index
}

func (index *LSPIndex) addFile(file LSPEditorFile) *editorFile {
	doc := &editorFile{LSPEditorFile: file, lines: []int{0}, decls: map[int]*LSPEditorSymbol{},
		bind: map[int]*LSPEditorSymbol{}, imports: map[string]string{}, items: map[string]string{}}
	for i, ch := range file.Source {
		if ch == '\n' {
			doc.lines = append(doc.lines, i+1)
		}
	}
	doc.tokens = frontend.EditorTokens(file.Source, file.Path)
	doc.syntax, _ = frontend.ParseFile(file.Source, file.Path)
	if doc.syntax == nil {
		// Preserve names and ranges when a completion request follows an unfinished selector.
		var repaired []byte
		for i, tok := range doc.tokens {
			if tok.Text == "." && (i+1 == len(doc.tokens) ||
				doc.tokens[i+1].At.Line != tok.At.Line) {
				if repaired == nil {
					repaired = bytes.Clone(file.Source)
				}
				repaired[tok.Start] = ' '
			}
		}
		if repaired != nil {
			doc.syntax, _ = frontend.ParseFile(repaired, file.Path)
		}
	}
	if doc.syntax != nil {
		doc.module = doc.syntax.Module
	}
	if doc.module == "" {
		doc.module = "\x00" + file.Path
	}
	index.files[file.Path] = doc
	return doc
}

func (doc *editorFile) rangeAt(tok frontend.EditorToken) LSPEditorRange {
	return LSPEditorRange{Path: doc.Path, Line: tok.At.Line - 1, Start: tok.At.Col - 1,
		End: tok.At.Col - 1 + tok.End - tok.Start}
}

func (doc *editorFile) tokenFor(at frontend.Position, name string) int {
	if at.Line < 1 || at.Line > len(doc.lines) {
		return -1
	}
	start := doc.lines[at.Line-1] + at.Col - 1
	i := sort.Search(len(doc.tokens), func(i int) bool { return doc.tokens[i].Start >= start })
	for ; i < len(doc.tokens) && doc.tokens[i].At.Line == at.Line; i++ {
		if doc.tokens[i].Text == name {
			return i
		}
	}
	return -1
}

func (doc *editorFile) tokenAt(line, col int) int {
	if line < 0 || line >= len(doc.lines) || col < 0 {
		return -1
	}
	offset := doc.lines[line] + col
	i := sort.Search(len(doc.tokens), func(i int) bool { return doc.tokens[i].End > offset })
	if i < len(doc.tokens) && doc.tokens[i].Start <= offset && doc.tokens[i].At.Line == line+1 {
		return i
	}
	return -1
}

func (index *LSPIndex) Symbol(path string, line, col int) *LSPEditorSymbol {
	if doc := index.files[path]; doc != nil {
		return doc.bind[doc.tokenAt(line, col)]
	}
	return nil
}

func (index *LSPIndex) References(s *LSPEditorSymbol) []LSPEditorRange {
	return index.refs[s]
}

func (index *LSPIndex) Hints(path string, first, last int) []LSPEditorHint {
	var hints []LSPEditorHint
	if doc := index.files[path]; doc != nil {
		for _, hint := range doc.hints {
			if hint.Range.Line >= first && hint.Range.Line <= last {
				hints = append(hints, hint)
			}
		}
	}
	return hints
}

func (index *LSPIndex) Text(path string) string {
	if doc := index.files[path]; doc != nil {
		return string(doc.Source)
	}
	return ""
}

func (index *LSPIndex) typesKey(doc *editorFile, name string) string {
	if alias, suffix, ok := strings.Cut(name, "."); ok {
		if module := doc.imports[alias]; module != "" {
			return module + "." + suffix
		}
		return name
	}
	if module := doc.items[name]; module != "" {
		return module + "." + name
	}
	return doc.module + "." + name
}

func (index *LSPIndex) symbolType(s *LSPEditorSymbol, depth int) string {
	if s == nil || depth > 20 {
		return ""
	}
	if s.Kind == "struct" || s.Kind == "state" || s.Kind == "enum" {
		return s.doc.module + "." + s.Name
	}
	if s.resolved != "" {
		return index.typesKey(s.doc, s.resolved)
	}
	if s.ref.Name != "" {
		return index.typesKey(s.doc, s.ref.Name)
	}
	if elem := s.ref.Elem; elem != nil && (s.ref.Kind == frontend.TypeRefRawPointer) {
		return index.typesKey(s.doc, elem.Name)
	}
	// Defer inference until all modules and declarations are present.
	return index.exprType(s.doc, s.value, depth+1)
}

func (index *LSPIndex) memberType(doc *editorFile, name string, offset, depth int) string {
	if depth > 20 {
		return ""
	}
	base, part, ok := strings.Cut(name, ".")
	if !ok {
		return index.symbolType(index.name(doc, name, offset), depth+1)
	}
	var symbol *LSPEditorSymbol
	if module := doc.imports[base]; module != "" && index.localAt(doc, base, offset) == nil {
		base, rest, more := strings.Cut(part, ".")
		symbol = index.modules[module][base]
		part = ""
		if more {
			part = rest
		}
	} else {
		symbol = index.name(doc, base, offset)
	}
	for part != "" && symbol != nil {
		var first string
		first, part, _ = strings.Cut(part, ".")
		symbol = index.members[index.symbolType(symbol, depth+1)][first]
	}
	return index.symbolType(symbol, depth+1)
}

func (index *LSPIndex) exprType(doc *editorFile, expr frontend.Expr, depth int) string {
	if expr == nil || depth > 20 {
		return ""
	}
	at := expr.Pos()
	offset := 0
	if at.Line > 0 && at.Line <= len(doc.lines) {
		offset = doc.lines[at.Line-1] + at.Col - 1
	}
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		if e.Literal.Suffix == frontend.IntegerLiteralSuffixNone {
			return "i32"
		}
		return e.Literal.Suffix.String()
	case *frontend.FloatExpr:
		if e.F32 {
			return "f32"
		}
		return "f64"
	case *frontend.BoolLitExpr:
		return "bool"
	case *frontend.StringLitExpr:
		return "str"
	case *frontend.StructLitExpr:
		return index.typesKey(doc, e.Type.Name)
	case *frontend.IdentExpr:
		return index.memberType(doc, e.Name, offset, depth+1)
	case *frontend.CallExpr:
		if e.Name == frontend.CastCall && len(e.TypeArgs) == 1 {
			return index.typesKey(doc, e.TypeArgs[0].Name)
		}
		return index.memberType(doc, e.Name, offset, depth+1)
	case *frontend.FieldAccessExpr:
		typ := index.exprType(doc, e.Base, depth+1)
		return index.symbolType(index.members[typ][e.Field], depth+1)
	case *frontend.TryExpr:
		return index.exprType(doc, e.X, depth+1)
	case *frontend.UnaryExpr:
		return index.exprType(doc, e.X, depth+1)
	case *frontend.BinaryExpr:
		switch e.Op {
		case frontend.TokenEqEq, frontend.TokenBangEq, frontend.TokenLess, frontend.TokenGreater,
			frontend.TokenLessEq, frontend.TokenGreaterEq:
			return "bool"
		}
		return index.exprType(doc, e.Left, depth+1)
	}
	return ""
}
