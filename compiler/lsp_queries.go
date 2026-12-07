package compiler

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func (index *LSPIndex) link(doc *editorFile) {
	if doc == nil {
		return
	}
	for _, s := range doc.decls {
		if s.Detail == "" {
			s.Detail = s.Name
			if typ := index.displayType(s); typ != "" {
				s.Detail += ": " + typ
				if s.inferred {
					doc.hints = append(doc.hints, LSPEditorHint{s.Range, ": " + typ, 1})
				}
			}
		}
	}
	imports := map[int]bool{}
	if doc.syntax != nil {
		for _, imp := range doc.syntax.Imports {
			imports[imp.At.Line] = true
			for _, item := range imp.Items {
				if i := doc.tokenFor(imp.At, item); i >= 0 {
					if target := index.modules[imp.Path][item]; target != nil && target.public {
						index.bind(doc, i, target)
					}
				}
			}
		}
	}
	for i, tok := range doc.tokens {
		if s := doc.decls[i]; s != nil {
			index.bind(doc, i, s)
			continue
		}
		if tok.Kind != frontend.TokenIdent || imports[tok.At.Line] {
			continue
		}
		var symbol *LSPEditorSymbol
		if i > 1 && doc.tokens[i-1].Text == "." {
			symbol = index.dotMembers(doc, i-2)[tok.Text]
		} else if i+1 < len(doc.tokens) && doc.tokens[i+1].Text == ":" {
			symbol = index.namedField(doc, i)
		} else {
			symbol = index.name(doc, tok.Text, tok.Start)
		}
		if symbol != nil && (symbol.public || symbol.doc.module == doc.module) {
			index.bind(doc, i, symbol)
			if i+1 < len(doc.tokens) && doc.tokens[i+1].Text == "(" {
				index.callHints(doc, i+1, symbol)
			}
		}
	}
	sort.Slice(doc.hints, func(i, j int) bool {
		a, b := doc.hints[i].Range, doc.hints[j].Range
		return a.Line < b.Line || a.Line == b.Line && a.Start < b.Start
	})
}

func (index *LSPIndex) bind(doc *editorFile, i int, symbol *LSPEditorSymbol) {
	doc.bind[i] = symbol
	index.refs[symbol] = append(index.refs[symbol], doc.rangeAt(doc.tokens[i]))
}

func (index *LSPIndex) dotMembers(doc *editorFile, receiver int) map[string]*LSPEditorSymbol {
	if receiver < 0 {
		return nil
	}
	tok := doc.tokens[receiver]
	if module := doc.imports[tok.Text]; module != "" &&
		index.localAt(doc, tok.Text, tok.Start) == nil &&
		(receiver == 0 || doc.tokens[receiver-1].Text != ".") {
		return index.modules[module]
	}
	if tok.Text == ")" {
		if open := doc.openParen(receiver - 1); open > 0 {
			receiver = open - 1
		}
	}
	return index.members[index.symbolType(doc.bind[receiver], 0)]
}

func (doc *editorFile) openParen(i int) int {
	depth := 0
	for ; i >= 0; i-- {
		switch doc.tokens[i].Text {
		case ")":
			depth++
		case "(":
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

func (index *LSPIndex) namedField(doc *editorFile, i int) *LSPEditorSymbol {
	if i == 0 || (doc.tokens[i-1].Text != "(" && doc.tokens[i-1].Text != ",") {
		return nil
	}
	open := doc.openParen(i - 1)
	if open <= 0 {
		return nil
	}
	constructor := doc.bind[open-1]
	if constructor == nil || (constructor.Kind != "struct" && constructor.Kind != "state") {
		return nil
	}
	return index.members[index.symbolType(constructor, 0)][doc.tokens[i].Text]
}

func (index *LSPIndex) callHints(doc *editorFile, open int, callee *LSPEditorSymbol) {
	params := callee.params
	if callee.owner != "" && len(params) != 0 && params[0].Name == "self" {
		params = params[1:]
	}
	argument, depth, atStart := 0, 0, true
	for i := open + 1; i < len(doc.tokens) && argument < len(params); i++ {
		t := doc.tokens[i]
		if depth == 0 && t.Text == ")" {
			break
		}
		if atStart && depth == 0 {
			label := params[argument].Name
			if t.Text != label && (i+1 == len(doc.tokens) || doc.tokens[i+1].Text != ":") {
				doc.hints = append(doc.hints, LSPEditorHint{doc.rangeAt(t), label + ":", 2})
			}
			atStart = false
		}
		switch t.Text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case ",":
			if depth == 0 {
				argument++
				atStart = true
			}
		}
	}
}

func (index *LSPIndex) Completion(path string, line, col int) []*LSPEditorSymbol {
	doc := index.files[path]
	if doc == nil || line < 0 || line >= len(doc.lines) {
		return nil
	}
	offset := doc.lines[line] + col
	previous := sort.Search(len(doc.tokens), func(i int) bool {
		return doc.tokens[i].Start >= offset
	}) - 1
	if previous >= 0 && doc.tokens[previous].At.Line == line+1 {
		t := doc.tokens[previous]
		if t.Kind == frontend.TokenIdent && t.End >= offset {
			previous--
		}
		if previous > 0 && doc.tokens[previous].Text == "." {
			return index.completionMembers(doc, previous-1)
		}
	}
	visible := map[string]*LSPEditorSymbol{}
	for name, module := range doc.items {
		if s := index.modules[module][name]; s != nil && s.public {
			visible[name] = s
		}
	}
	for name, s := range index.modules[doc.module] {
		visible[name] = s
	}
	for _, s := range doc.local {
		if offset >= s.from && offset < s.until {
			visible[s.Name] = index.localAt(doc, s.Name, offset)
		}
	}
	return sortedSymbols(visible)
}

func (index *LSPIndex) completionMembers(doc *editorFile, prev int) []*LSPEditorSymbol {
	visible := map[string]*LSPEditorSymbol{}
	for name, s := range index.dotMembers(doc, prev) {
		if s != nil && (s.public || s.doc.module == doc.module) {
			visible[name] = s
		}
	}
	return sortedSymbols(visible)
}

func sortedSymbols(symbols map[string]*LSPEditorSymbol) []*LSPEditorSymbol {
	out := make([]*LSPEditorSymbol, 0, len(symbols))
	for _, s := range symbols {
		if s != nil {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (index *LSPIndex) CanRename(s *LSPEditorSymbol, next string) bool {
	if s == nil || s.ReadOnly {
		return false
	}
	tokens := frontend.EditorTokens([]byte(next), "")
	if len(tokens) != 1 || tokens[0].Kind != frontend.TokenIdent || next == "_" {
		return false
	}
	if s.owner != "" && s.Kind != "local" {
		if other, found := index.members[s.owner][next]; found && other != s {
			return false
		}
	} else if s.Kind != "local" && s.Kind != "parameter" {
		if other, found := index.modules[s.doc.module][next]; found && other != s {
			return false
		}
	}
	if s.Kind == "local" || s.Kind == "parameter" {
		for _, local := range s.doc.local {
			if local != s && local.Name == next && local.from < s.until && s.from < local.until {
				return false
			}
		}
	}
	for _, r := range index.refs[s] {
		doc := index.files[r.Path]
		if doc.ReadOnly {
			return false
		}
		i := doc.tokenAt(r.Line, r.Start)
		if i < 1 || doc.tokens[i-1].Text != "." {
			conflict := index.name(doc, next, doc.lines[r.Line]+r.Start)
			if conflict != nil && conflict != s {
				return false
			}
		}
	}
	return true
}

func (index *LSPIndex) ImportChoices(path, name string) []string {
	doc := index.files[path]
	if doc == nil || doc.syntax == nil {
		return nil
	}
	var modules []string
	for module, symbols := range index.modules {
		if module == doc.module || strings.HasPrefix(module, "\x00") {
			continue
		}
		if s := symbols[name]; s != nil && s.public {
			found := false
			for _, imp := range doc.syntax.Imports {
				found = found || imp.Path == module
			}
			if !found {
				modules = append(modules, module)
			}
		}
	}
	sort.Strings(modules)
	return modules
}
