package compiler

import (
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func (index *LSPIndex) declarations(doc *editorFile) {
	file := doc.syntax
	for _, imp := range file.Imports {
		if imp.Alias != "" {
			doc.imports[imp.Alias] = imp.Path
		}
		for _, item := range imp.Items {
			doc.items[item] = imp.Path
		}
	}
	allPublic := !interfaceUsesExplicitPublic(file)
	for _, s := range file.Structs {
		doc.declare(s.At, s.Name, "struct", "struct "+s.Name, allPublic || s.Public)
		owner := doc.module + "." + s.Name
		for _, field := range s.Fields {
			if f := doc.declare(field.At, field.Name, "field", "", true); f != nil {
				f.owner, f.ref = owner, field.Type
			}
		}
	}
	for _, s := range file.States {
		doc.declare(s.At, s.Name, "state", "state "+s.Name, allPublic || s.Public)
		for _, field := range s.Fields {
			if f := doc.declare(field.At, field.Name, "field", "", true); f != nil {
				f.owner, f.ref = doc.module+"."+s.Name, field.Type
				f.mutable = field.Mutable
			}
		}
	}
	for _, e := range file.Enums {
		doc.declare(e.At, e.Name, "enum", "enum "+e.Name, allPublic || e.Public)
		for _, variant := range e.Cases {
			if c := doc.declare(variant.At, variant.Name, "enum-case", "", true); c != nil {
				c.owner = doc.module + "." + e.Name
			}
		}
	}
	for _, a := range file.TypeAliases {
		if s := doc.declare(a.At, a.Name, "type", "", allPublic || a.Public); s != nil {
			s.ref = a.Type
		}
	}
	for _, p := range file.Protocols {
		doc.declare(p.At, p.Name, "protocol", "protocol "+p.Name, allPublic || p.Public)
	}
	for _, g := range file.Globals {
		kind := globalSymbolKind(g)
		s := doc.declare(g.At, g.Name, kind, formatLSPGlobalDetail(g), allPublic || g.Public)
		if s != nil {
			s.ref, s.value, s.mutable = g.Type, g.Init, g.Mutable
		}
	}
	for _, fn := range file.Funcs {
		if fn.ExtensionOf == "" && !fn.Synthetic {
			doc.function(fn, "", allPublic || fn.Public)
		}
	}
	for _, ext := range file.Extensions {
		owner := index.typesKey(doc, ext.Target.Name)
		for _, fn := range ext.Methods {
			doc.function(fn, owner, allPublic || ext.Public || fn.Public)
		}
	}
	for _, test := range file.Tests {
		doc.walkLocals(test.Body, doc.blockEnd(test.At, test.Body), nil)
	}
	for _, s := range doc.decls {
		switch {
		case s.Kind == "local" || s.Kind == "parameter":
			doc.local = append(doc.local, s)
		case s.owner != "":
			index.put(index.members, s.owner, s)
		default:
			index.put(index.modules, doc.module, s)
		}
	}
	sort.Slice(doc.local, func(i, j int) bool { return doc.local[i].decl > doc.local[j].decl })
}

func (index *LSPIndex) put(
	sets map[string]map[string]*LSPEditorSymbol, key string, symbol *LSPEditorSymbol,
) {
	if sets[key] == nil {
		sets[key] = map[string]*LSPEditorSymbol{}
	}
	if prior, exists := sets[key][symbol.Name]; exists {
		// An interface and its source have one identity. Prefer the source declaration.
		if prior != nil && prior.doc.ReadOnly && !symbol.doc.ReadOnly {
			sets[key][symbol.Name] = symbol
		} else if prior == nil || prior.doc.ReadOnly == symbol.doc.ReadOnly {
			sets[key][symbol.Name] = nil
		}
	} else {
		sets[key][symbol.Name] = symbol
	}
}

func (doc *editorFile) declare(
	at frontend.Position, name, kind, detail string, public bool,
) *LSPEditorSymbol {
	i := doc.tokenFor(at, name)
	if i < 0 {
		return nil
	}
	tok := doc.tokens[i]
	s := &LSPEditorSymbol{Name: name, Kind: kind, Detail: detail,
		Range: doc.rangeAt(tok), Documentation: SourceDocAt(doc.Source, at.Line),
		ReadOnly: doc.ReadOnly, doc: doc, decl: i, public: public}
	doc.decls[i] = s
	return s
}

func (doc *editorFile) function(fn *frontend.FuncDecl, owner string, public bool) {
	kind := "function"
	name := fn.Name
	if owner != "" {
		kind = "extension-method"
		name = lastPathSegment(name)
	}
	if s := doc.declare(fn.Pos, name, kind, formatLSPFuncDetail(fn), public); s != nil {
		s.ref, s.params, s.owner = fn.ReturnType, fn.Params, owner
	}
	end := doc.blockEnd(fn.Pos, fn.Body)
	locals := doc.Types[LSPLocalScope{doc.Path, fn.Pos.Line}]
	for _, p := range fn.Params {
		if s := doc.declare(p.At, p.Name, "parameter", "", false); s != nil {
			s.ref, s.until, s.resolved = p.Type, end, locals[p.Name]
			s.from = doc.tokens[s.decl].End
		}
	}
	doc.walkLocals(fn.Body, end, locals)
}

func (doc *editorFile) blockEnd(at frontend.Position, body []frontend.Stmt) int {
	if len(body) == 0 {
		if at.Line < len(doc.lines) {
			return doc.lines[at.Line]
		}
		return len(doc.Source)
	}
	return doc.dedentAfter(body[0].Pos().Line, body[0].Pos().Col, false)
}

func (doc *editorFile) dedentAfter(line, col int, equal bool) int {
	if line < 1 || line > len(doc.lines) {
		return len(doc.Source)
	}
	for i := sort.Search(len(doc.tokens), func(i int) bool {
		return doc.tokens[i].At.Line > line
	}); i < len(doc.tokens); i++ {
		t := doc.tokens[i]
		if t.At.Col < col || equal && t.At.Col == col {
			return t.Start
		}
	}
	return len(doc.Source)
}

func (doc *editorFile) walkLocals(body []frontend.Stmt, end int, resolved map[string]string) {
	for _, stmt := range body {
		walkEditorNode(reflect.ValueOf(stmt), func(stmt frontend.Stmt) {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if d := doc.declare(s.At, s.Name, "local", "", false); d != nil {
					d.ref, d.value, d.inferred, d.mutable = s.Type, s.Value, s.Type.Name == "" &&
						s.Type.Elem == nil && s.Type.Return == nil, s.Mutable
					d.from = doc.dedentAfter(s.At.Line, s.At.Col, true)
					d.until = min(end, doc.dedentAfter(s.At.Line, s.At.Col, false))
					d.resolved = resolved[s.Name]
					d.owner = doc.module + ":" + doc.Path // Mark this as a scoped binding.
				}
			case *frontend.ForRangeStmt:
				doc.loopBinding(s.At, s.Name, s.Body)
			case *frontend.IfLetStmt:
				doc.loopBinding(s.At, s.Name, s.Then)
			}
		})
	}
}

func (doc *editorFile) loopBinding(at frontend.Position, name string, body []frontend.Stmt) {
	if len(body) != 0 {
		if s := doc.declare(at, name, "local", "", false); s != nil {
			s.from = doc.lines[body[0].Pos().Line-1]
			s.until = doc.blockEnd(at, body)
		}
	}
}

// Statements can contain blocks under match arms, defer, unsafe, or future syntax nodes.
// Traverse statement records here, while leaving expression bodies and type records alone.
func walkEditorNode(v reflect.Value, visit func(frontend.Stmt)) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() || !v.CanInterface() {
			return
		}
		if s, ok := v.Interface().(frontend.Stmt); ok && v.Kind() == reflect.Pointer {
			visit(s)
		} else if _, expr := v.Interface().(frontend.Expr); expr {
			return
		}
		walkEditorNode(v.Elem(), visit)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			walkEditorNode(v.Field(i), visit)
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() != reflect.Uint8 {
			for i := 0; i < v.Len(); i++ {
				walkEditorNode(v.Index(i), visit)
			}
		}
	}
}

func (index *LSPIndex) localAt(doc *editorFile, name string, offset int) *LSPEditorSymbol {
	for _, s := range doc.local {
		if s.Name == name && offset >= s.from && offset < s.until {
			return s
		}
	}
	return nil
}

func (index *LSPIndex) name(doc *editorFile, name string, offset int) *LSPEditorSymbol {
	if s := index.localAt(doc, name, offset); s != nil {
		return s
	}
	if s := index.modules[doc.module][name]; s != nil {
		return s
	}
	s := index.modules[doc.items[name]][name]
	if s != nil && s.public {
		return s
	}
	return nil
}

func (index *LSPIndex) displayType(s *LSPEditorSymbol) string {
	if s.ref.Name != "" || s.ref.Elem != nil || s.ref.Return != nil {
		return formatLSPTypeRef(s.ref)
	}
	typ := index.symbolType(s, 0)
	if i := strings.LastIndex(typ, "."); i >= 0 {
		typ = typ[i+1:]
	}
	return canonicalLSPTypeName(typ)
}
