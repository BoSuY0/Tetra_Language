package driver

import (
	"bytes"
	"sort"
	"strconv"
	"strings"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/frontend/syntax"
	"unicode/utf8"
)

// FormatSource returns canonical Flow formatting for the supported v1 surface.
func FormatSource(src []byte, filename string) ([]byte, error) {
	entryledger.Unrecordable("FormatSource", "entry replay is not implemented")
	return frontend.FormatWithErgonomics(src, filename, formatCoreSource)
}

func formatCoreSource(src []byte, filename string) ([]byte, error) {
	return formatSourceWithInlineComments(src, filename, formatSourceWithoutInlineComments)
}

func formatSourceWithoutInlineComments(src []byte, filename string) ([]byte, error) {
	comments, err := collectLineComments(src, filename)
	if err != nil {
		return nil, err
	}
	file, err := frontend.ParseFile(stripStandaloneBlockComments(src), filename)
	if err != nil {
		return nil, err
	}
	if err := validateFormatterBodyShapes(file); err != nil {
		return nil, err
	}
	var p sourcePrinter
	p.file(file)
	return applyLineComments([]byte(p.b.String()), comments), nil
}

func validateFormatterBodyShapes(file *frontend.FileAST) error {
	if file == nil {
		return nil
	}
	for _, fn := range file.Funcs {
		if fn.SurfaceTextIntrinsic != "" || fn.Extern != "" {
			continue
		}
		if err := requireFormatterBody(fn.Pos, len(fn.Body)); err != nil {
			return err
		}
	}
	for _, actor := range file.Actors {
		for _, fn := range actor.Methods {
			if err := requireFormatterBody(fn.Pos, len(fn.Body)); err != nil {
				return err
			}
		}
	}
	for _, test := range file.Tests {
		if err := requireFormatterBody(test.At, len(test.Body)); err != nil {
			return err
		}
	}
	return nil
}

func requireFormatterBody(pos frontend.Position, bodyLen int) error {
	if bodyLen != 0 {
		return nil
	}
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code:     DiagnosticCodeParse,
		Message:  "expected indented block after ':'",
		File:     pos.File,
		Line:     pos.Line + 1,
		Column:   1,
		Severity: "error",
		Hint:     "Indent at least one statement under the declaration header.",
	}}
}

func quoteTetraString(value []byte) string {
	var b strings.Builder
	b.Grow(len(value) + 2)
	b.WriteByte('"')
	const hex = "0123456789abcdef"
	for len(value) != 0 {
		_, size := utf8.DecodeRune(value)
		if size > 1 {
			b.Write(value[:size])
			value = value[size:]
			continue
		}
		ch := value[0]
		value = value[1:]
		switch ch {
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		default:
			if ch < 0x20 || ch >= 0x7f {
				b.WriteString(`\x`)
				b.WriteByte(hex[ch>>4])
				b.WriteByte(hex[ch&0x0f])
				continue
			}
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func stripStandaloneBlockComments(src []byte) []byte {
	lines := strings.Split(string(src), "\n")
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		commentAt, block := commentStart(line)
		if commentAt >= 0 && block && strings.TrimSpace(line[:commentAt]) == "" {
			out = append(out, "")
			commentLine := line[commentAt:]
			for strings.Index(commentLine, "*/") < 0 && i+1 < len(lines) {
				i++
				commentLine = strings.TrimRight(lines[i], "\r")
				out = append(out, "")
			}
			continue
		}
		out = append(out, line)
	}
	return []byte(strings.Join(out, "\n"))
}

type lineCommentAnchor struct {
	selector string
	prefix   bool
	ordinal  int
}

func (anchor lineCommentAnchor) matches(line string) bool {
	if anchor.prefix {
		return strings.HasPrefix(line, anchor.selector)
	}
	return line == anchor.selector
}

type lineComments struct {
	before   map[int][]string
	anchors  map[int]lineCommentAnchor
	trailing []string
}

func nextLineCommentAnchor(
	line string,
	occurrences map[string]int,
) lineCommentAnchor {
	selector := strings.TrimSpace(line)
	prefix := false
	if open := strings.IndexByte(selector, '('); open >= 0 {
		selector = selector[:open+1]
		prefix = true
	}
	key := "exact\x00" + selector
	if prefix {
		key = "prefix\x00" + selector
	}
	ordinal := occurrences[key]
	occurrences[key] = ordinal + 1
	return lineCommentAnchor{
		selector: selector,
		prefix:   prefix,
		ordinal:  ordinal,
	}
}

func collectLineComments(src []byte, filename string) (lineComments, error) {
	out := lineComments{
		before:  make(map[int][]string),
		anchors: make(map[int]lineCommentAnchor),
	}
	var pending []string
	anchorOccurrences := make(map[string]int)
	codeLine := 0
	protocolIndent := -1
	lines := strings.Split(string(src), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		commentAt, block := commentStart(line)
		if commentAt >= 0 {
			if strings.TrimSpace(line[:commentAt]) != "" {
				return lineComments{}, &frontend.DiagnosticError{
					Info: frontend.Diagnostic{
						Code: DiagnosticCodeFormatter,
						Message: ("inline comments are not supported by tetra fmt for the v1.0 " +
							"profile; move the comment to its own line or format manually"),
						File:     filename,
						Line:     i + 1,
						Column:   commentAt + 1,
						Severity: "error",
						Hint:     "Move the comment to its own line before running tetra fmt.",
					},
				}
			}
			if !block {
				pending = append(pending, strings.TrimSpace(line[commentAt:]))
				continue
			}

			commentLine := line[commentAt:]
			for {
				end := strings.Index(commentLine, "*/")
				if end >= 0 {
					pending = append(pending, strings.TrimSpace(commentLine[:end+2]))
					if strings.TrimSpace(commentLine[end+2:]) != "" {
						col := commentAt + end + 3
						return lineComments{}, &frontend.DiagnosticError{
							Info: frontend.Diagnostic{
								Code: DiagnosticCodeFormatter,
								Message: ("inline comments are not supported by tetra fmt for the v1.0 " +
									"profile; move the comment to its own line or format manually"),
								File:     filename,
								Line:     i + 1,
								Column:   col,
								Severity: "error",
								Hint:     "Move the comment to its own line before running tetra fmt.",
							},
						}
					}
					break
				}

				pending = append(pending, strings.TrimSpace(commentLine))
				i++
				if i >= len(lines) {
					return lineComments{}, &frontend.DiagnosticError{
						Info: frontend.Diagnostic{
							Code:     DiagnosticCodeFormatterCheck,
							Message:  "unterminated block comment",
							File:     filename,
							Line:     len(lines),
							Column:   1,
							Severity: "error",
						},
					}
				}
				commentLine = strings.TrimRight(lines[i], "\r")
				commentAt = 0
			}
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		anchor := nextLineCommentAnchor(line, anchorOccurrences)
		if len(pending) > 0 {
			out.before[codeLine] = append(out.before[codeLine], pending...)
			out.anchors[codeLine] = anchor
			pending = nil
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if protocolIndent >= 0 && indent <= protocolIndent {
			protocolIndent = -1
		}
		inProtocol := protocolIndent >= 0
		codeLine += formattedCodeLineCount(line, inProtocol)
		if isProtocolHeaderLine(strings.TrimSpace(line)) {
			protocolIndent = indent
		}
	}
	out.trailing = pending
	return out, nil
}

func formattedCodeLineCount(line string, inProtocol bool) int {
	trimmed := strings.TrimSpace(line)
	if isFunctionHeaderLine(trimmed) {
		modifiers := countFunctionModifiers(trimmed)
		if params := multilineFunctionParamCount(line); params > 0 {
			count := params + 2 + modifiers
			if strings.Contains(trimmed, " = ") {
				count++
			}
			return count
		}
		count := 1
		if modifiers > 0 &&
			(!inProtocol || utf8.RuneCountInString(line) > sourceFormatMaxVisibleWidth) {
			count += modifiers
		}
		if strings.Contains(trimmed, " = ") {
			count++
		}
		return count
	}

	if closure, ok := closureHeaderSegment(trimmed); ok {
		count := 1
		modifiers := countFunctionModifiers(closure)
		if modifiers > 0 {
			count += modifiers
		}
		if strings.Contains(closure, " = ") {
			count++
		}
		return count
	}

	return 1
}

func countFunctionModifiers(line string) int {
	count := 1
	if strings.Contains(line, " uses ") {
		count++
	}
	for _, clause := range []string{" noalloc", " noblock", " realtime", " nothrow", " budget("} {
		count += strings.Count(line, clause)
	}
	return count - 1
}

func isFunctionHeaderLine(trimmed string) bool {
	trimmed = strings.TrimPrefix(trimmed, "pub ")
	return strings.HasPrefix(trimmed, "func ") ||
		strings.HasPrefix(trimmed, "async func ") ||
		strings.HasPrefix(trimmed, "fun ") ||
		strings.HasPrefix(trimmed, "async fun ")
}

func isProtocolHeaderLine(trimmed string) bool {
	trimmed = strings.TrimPrefix(trimmed, "pub ")
	return strings.HasPrefix(trimmed, "protocol ") && strings.HasSuffix(trimmed, ":")
}

func multilineFunctionParamCount(line string) int {
	trimmed := strings.TrimSpace(line)
	open := strings.IndexByte(trimmed, '(')
	if open < 0 {
		return 0
	}
	close := matchingParen(trimmed, open)
	if close < 0 {
		return 0
	}
	params := topLevelCommaItemCount(trimmed[open+1 : close])
	if params == 0 {
		return 0
	}
	coreEnd := functionHeaderCoreEnd(trimmed, close+1)
	indentWidth := utf8.RuneCountInString(line[:len(line)-len(strings.TrimLeft(line, " \t"))])
	coreWidth := indentWidth + utf8.RuneCountInString(strings.TrimSpace(trimmed[:coreEnd]))
	if coreWidth <= sourceFormatMaxVisibleWidth {
		return 0
	}
	return params
}

func matchingParen(text string, open int) int {
	depth := 0
	for index := open; index < len(text); index++ {
		switch text[index] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func topLevelCommaItemCount(text string) int {
	if strings.TrimSpace(text) == "" {
		return 0
	}
	items := 1
	parenDepth := 0
	bracketDepth := 0
	angleDepth := 0
	for _, char := range text {
		switch char {
		case '(':
			parenDepth++
		case ')':
			parenDepth--
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
		case '<':
			angleDepth++
		case '>':
			if angleDepth > 0 {
				angleDepth--
			}
		case ',':
			if parenDepth == 0 && bracketDepth == 0 && angleDepth == 0 {
				items++
			}
		}
	}
	return items
}

func functionHeaderCoreEnd(text string, start int) int {
	parenDepth := 0
	bracketDepth := 0
	angleDepth := 0
	for index := start; index < len(text); index++ {
		if parenDepth == 0 && bracketDepth == 0 && angleDepth == 0 &&
			isFunctionHeaderSuffix(text[index:]) {
			return index
		}
		switch text[index] {
		case '(':
			parenDepth++
		case ')':
			parenDepth--
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
		case '<':
			angleDepth++
		case '>':
			if angleDepth > 0 {
				angleDepth--
			}
		}
	}
	return len(text)
}

func isFunctionHeaderSuffix(text string) bool {
	for _, prefix := range []string{
		" uses ",
		" noalloc",
		" noblock",
		" realtime",
		" nothrow",
		" budget(",
		" = ",
	} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func closureHeaderSegment(trimmed string) (string, bool) {
	fnAt := strings.Index(trimmed, "fn(")
	if fnAt < 0 {
		fnAt = strings.Index(trimmed, "fun(")
	}
	if fnAt < 0 {
		return "", false
	}
	assignAt := strings.LastIndex(trimmed[:fnAt], "=")
	if assignAt < 0 {
		return "", false
	}
	return strings.TrimSpace(trimmed[fnAt:]), true
}

func commentStart(line string) (int, bool) {
	inString := false
	escaped := false
	for i := 0; i+1 < len(line); i++ {
		ch := line[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch ch {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			continue
		}
		if ch == '/' && line[i+1] == '/' {
			return i, false
		}
		if ch == '/' && line[i+1] == '*' {
			return i, true
		}
	}
	return -1, false
}

func applyLineComments(formatted []byte, comments lineComments) []byte {
	if len(comments.before) == 0 && len(comments.trailing) == 0 {
		return formatted
	}
	lines := strings.Split(strings.TrimSuffix(string(formatted), "\n"), "\n")
	type anchoredGroup struct {
		sourceCodeLine int
		comments       []string
	}
	anchored := make(map[int][]anchoredGroup, len(comments.anchors))
	anchoredCodeLines := make(map[int]struct{}, len(comments.anchors))
	for codeLine, pending := range comments.before {
		anchor, ok := comments.anchors[codeLine]
		if !ok || anchor.selector == "" {
			continue
		}
		formattedCodeLine := 0
		ordinal := 0
		target := -1
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if anchor.matches(trimmed) {
				if ordinal == anchor.ordinal {
					target = formattedCodeLine
					break
				}
				ordinal++
			}
			formattedCodeLine++
		}
		if target < 0 {
			continue
		}
		anchored[target] = append(anchored[target], anchoredGroup{
			sourceCodeLine: codeLine,
			comments:       pending,
		})
		anchoredCodeLines[codeLine] = struct{}{}
	}
	for target := range anchored {
		sort.Slice(anchored[target], func(i, j int) bool {
			return anchored[target][i].sourceCodeLine < anchored[target][j].sourceCodeLine
		})
	}
	var b bytes.Buffer
	codeLine := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			for _, group := range anchored[codeLine] {
				indent := leadingWhitespace(line)
				for _, comment := range group.comments {
					b.WriteString(indent)
					b.WriteString(comment)
					b.WriteByte('\n')
				}
			}
			if _, moved := anchoredCodeLines[codeLine]; !moved {
				if pending := comments.before[codeLine]; len(pending) > 0 {
					indent := leadingWhitespace(line)
					for _, comment := range pending {
						b.WriteString(indent)
						b.WriteString(comment)
						b.WriteByte('\n')
					}
				}
			}
			codeLine++
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	for _, comment := range comments.trailing {
		b.WriteString(comment)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func leadingWhitespace(line string) string {
	for i, r := range line {
		if r != ' ' && r != '\t' {
			return line[:i]
		}
	}
	return line
}

type sourcePrinter struct {
	preserveNestedElse bool
	testFunction       string
	b                  bytes.Buffer
	closures           map[string]*frontend.FuncDecl
	emitSynthetic      map[string]struct{}
	targetGuards       []frontend.TargetGuard
}

type actorMethodGroup struct {
	At      frontend.Position
	Name    string
	Public  bool
	Fields  []frontend.StateFieldDecl
	Methods []*frontend.FuncDecl
}

func (p *sourcePrinter) file(file *frontend.FileAST) {
	p.closures = make(map[string]*frontend.FuncDecl, len(file.Funcs))
	p.emitSynthetic = make(map[string]struct{})
	p.targetGuards = file.TargetGuards
	for _, fn := range file.Funcs {
		if fn.Synthetic {
			p.closures[fn.Name] = fn
		}
	}

	if file.Module != "" {
		p.line(0, "module "+file.Module)
		p.blank()
	}
	for _, imp := range file.Imports {
		line := publicPrefix(imp.Public) + "import " + imp.Path
		if len(imp.Items) > 0 {
			line += ".{" + strings.Join(imp.Items, ", ") + "}"
		}
		if imp.Alias != "" {
			line += " as " + imp.Alias
		}
		p.line(0, line)
	}
	if len(file.Imports) > 0 {
		p.blank()
	}
	for _, source := range file.GlobalAssembly {
		p.line(0, "unsafe global_asm("+quoteTetraString([]byte(source))+")")
	}
	if len(file.GlobalAssembly) > 0 {
		p.blank()
	}
	for _, capsule := range file.Capsules {
		p.targetGuard(capsule.At)
		p.capsuleDecl(capsule)
		p.blank()
	}
	for _, alias := range file.TypeAliases {
		p.targetGuard(alias.At)
		keyword := "typealias "
		if len(alias.Type.Where) > 0 {
			keyword = "type "
		}
		header := publicPrefix(alias.Public) + keyword + alias.Name + " = "
		p.line(0, header+formatTypeRef(alias.Type)+formatWhere(alias.Type, "value"))
	}
	if len(file.TypeAliases) > 0 {
		p.blank()
	}
	for _, en := range file.Enums {
		p.targetGuard(en.At)
		p.enumDecl(en)
		p.blank()
	}
	for _, st := range file.Structs {
		p.targetGuard(st.At)
		p.structDecl(st)
		p.blank()
	}
	for _, proto := range file.Protocols {
		p.targetGuard(proto.At)
		p.protocolDecl(proto)
		p.blank()
	}
	for _, ext := range file.Extensions {
		p.targetGuard(ext.At)
		p.extensionDecl(ext)
		p.blank()
	}
	for _, impl := range file.Impls {
		p.targetGuard(impl.At)
		p.implDecl(impl)
		p.blank()
	}
	for _, st := range file.States {
		p.targetGuard(st.At)
		p.stateDecl(st)
		p.blank()
	}
	for _, view := range file.Views {
		p.targetGuard(view.At)
		p.viewDecl(view)
		p.blank()
	}
	for _, g := range file.Globals {
		p.targetGuard(g.At)
		p.globalDecl(g)
	}
	if len(file.Globals) > 0 {
		p.blank()
	}
	actorGroups, actorMethodNames := collectActorMethodGroups(file)
	for _, group := range actorGroups {
		p.targetGuard(group.At)
		p.actorDecl(group)
		p.blank()
	}
	service := ""
	for _, fn := range file.Funcs {
		if fn.ExtensionOf != "" || fn.Synthetic {
			continue
		}
		if _, ok := actorMethodNames[fn.Name]; ok {
			continue
		}
		if fn.Service != "" {
			if service != fn.Service {
				service = fn.Service
				p.line(0, "pub service "+service+":")
			}
			method := *fn
			method.Public = false
			p.funcDeclWithNameAt(&method, method.Name, 1)
		} else {
			p.funcDecl(fn)
		}
		p.blank()
	}
	for _, fn := range file.Funcs {
		if !fn.Synthetic {
			continue
		}
		if _, ok := p.emitSynthetic[fn.Name]; !ok {
			continue
		}
		p.funcDecl(fn)
		p.blank()
	}
	for _, test := range file.Tests {
		p.testDecl(test)
		p.blank()
	}
	out := p.b.String()
	p.b.Reset()
	p.b.WriteString(strings.TrimRight(out, "\n"))
	p.b.WriteByte('\n')
}

func collectActorMethodGroups(
	file *frontend.FileAST,
) ([]actorMethodGroup, map[string]struct{}) {
	methodNames := make(map[string]struct{})
	groupIndex := map[string]int{}
	var groups []actorMethodGroup
	if file != nil {
		for _, actor := range file.Actors {
			if actor == nil {
				continue
			}
			idx := len(groups)
			groupIndex[actor.Name] = idx
			groups = append(groups, actorMethodGroup{
				At:     actor.At,
				Name:   actor.Name,
				Public: actor.Public,
				Fields: append([]frontend.StateFieldDecl(nil), actor.Fields...),
			})
			for _, fn := range actor.Methods {
				if fn == nil {
					continue
				}
				groups[idx].Methods = append(groups[idx].Methods, fn)
				methodNames[fn.Name] = struct{}{}
			}
		}
	}
	for _, fn := range file.Funcs {
		actorName, _, ok := actorMethodName(fn)
		if !ok {
			continue
		}
		if _, exists := methodNames[fn.Name]; exists {
			continue
		}
		idx, exists := groupIndex[actorName]
		if !exists {
			idx = len(groups)
			groupIndex[actorName] = idx
			groups = append(groups, actorMethodGroup{At: fn.Pos, Name: actorName})
		}
		groups[idx].Methods = append(groups[idx].Methods, fn)
		methodNames[fn.Name] = struct{}{}
	}
	return groups, methodNames
}

func actorMethodName(fn *frontend.FuncDecl) (string, string, bool) {
	if fn.ExtensionOf != "" || fn.Synthetic {
		return "", "", false
	}
	parts := strings.Split(fn.Name, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func publicPrefix(public bool) string {
	if public {
		return "pub "
	}
	return ""
}

func (p *sourcePrinter) actorDecl(group actorMethodGroup) {
	p.line(0, publicPrefix(group.Public)+"actor "+group.Name+":")
	for _, field := range group.Fields {
		kw := "val"
		if field.Mutable {
			kw = "var"
		} else if field.Const {
			kw = "const"
		}
		line := kw + " " + field.Name + ": " + formatTypeRef(field.Type)
		if field.Init != nil {
			line += " = " + p.formatExpr(field.Init)
		}
		p.line(1, line)
	}
	for _, fn := range group.Methods {
		_, methodName, _ := actorMethodName(fn)
		p.memberDecl(fn, methodName, group.Public)
	}
}

func (p *sourcePrinter) protocolDecl(proto *frontend.ProtocolDecl) {
	p.line(0, publicPrefix(proto.Public)+"protocol "+proto.Name+":")
	p.associatedTypes(proto.AssociatedTypes)
	for _, req := range proto.Requirements {
		p.protocolRequirementDecl(req, 1)
	}
}

func (p *sourcePrinter) capsuleDecl(capsule *frontend.CapsuleDecl) {
	p.line(0, publicPrefix(capsule.Public)+"capsule "+capsule.Name+":")
	for _, entry := range capsule.Entries {
		p.line(1, entry.Key+": "+p.formatExpr(entry.Value))
	}
}

func (p *sourcePrinter) enumDecl(en *frontend.EnumDecl) {
	header := publicPrefix(en.Public) + formatRepresentation(en.Repr) + "enum " + en.Name
	p.line(0, header+formatTypeParameters(en.TypeParams, nil)+":")
	for _, c := range en.Cases {
		line := "case " + c.Name
		if len(c.Payload) > 0 {
			types := make([]string, 0, len(c.Payload))
			for _, typ := range c.Payload {
				types = append(types, formatTypeRef(typ))
			}
			line += "(" + strings.Join(types, ", ") + ")"
		}
		p.line(1, line)
	}
}

func (p *sourcePrinter) structDecl(st *frontend.StructDecl) {
	keyword := "struct "
	if st.Union {
		keyword = "union "
	}
	header := publicPrefix(st.Public) + formatRepresentation(st.Repr) + keyword + st.Name
	p.line(0, header+formatTypeParameters(st.TypeParams, nil)+":")
	for _, f := range st.Fields {
		p.line(1, publicPrefix(f.Public)+f.Name+": "+formatTypeRef(f.Type))
	}
}

func (p *sourcePrinter) stateDecl(st *frontend.StateDecl) {
	p.line(0, publicPrefix(st.Public)+"state "+st.Name+":")
	for _, field := range st.Fields {
		kw := "val"
		if field.Mutable {
			kw = "var"
		} else if field.Const {
			kw = "const"
		}
		p.line(
			1,
			kw+" "+field.Name+": "+formatTypeRef(
				field.Type,
			)+" = "+p.formatExpr(
				field.Init,
			),
		)
	}
}

func (p *sourcePrinter) viewDecl(view *frontend.ViewDecl) {
	p.line(
		0,
		publicPrefix(
			view.Public,
		)+"view "+view.Name+"(state: "+formatTypeRef(
			view.StateName,
		)+"):",
	)
	for _, binding := range view.Bindings {
		p.line(
			1,
			"bind "+binding.Name+": "+formatTypeRef(
				binding.Type,
			)+" = "+p.formatExpr(
				binding.Value,
			),
		)
	}
	for _, event := range view.Events {
		p.line(1, "event "+event.Name+" -> "+event.Command)
	}
	for _, cmd := range view.Commands {
		p.line(1, "command "+cmd.Name+":")
		p.stmts(cmd.Body, 2)
	}
	for _, style := range view.Styles {
		p.line(
			1,
			"style "+style.Name+": "+formatTypeRef(
				style.Type,
			)+" = "+p.formatExpr(
				style.Value,
			),
		)
	}
	for _, entry := range view.Accessibility {
		p.line(
			1,
			"accessibility "+entry.Name+": "+formatTypeRef(
				entry.Type,
			)+" = "+p.formatExpr(
				entry.Value,
			),
		)
	}
}

func (p *sourcePrinter) extensionDecl(ext *frontend.ExtensionDecl) {
	header := publicPrefix(ext.Public) + "extension"
	header += formatTypeParameters(ext.TypeParams, ext.TypeParamBounds)
	p.line(0, header+" "+formatTypeRef(ext.Target)+":")
	for _, fn := range ext.Methods {
		name := strings.TrimPrefix(fn.Name, fn.ExtensionOf+".")
		p.memberDecl(fn, name, ext.Public)
	}
}

func (p *sourcePrinter) memberDecl(fn *frontend.FuncDecl, name string, inheritedPublic bool) {
	member := *fn
	member.Public = fn.Public && !inheritedPublic
	p.funcDeclWithNameAt(&member, name, 1)
}

func (p *sourcePrinter) implDecl(impl *frontend.ImplDecl) {
	header := "impl" + formatTypeParameters(impl.TypeParams, impl.TypeParamBounds)
	header += " " + formatTypeRef(impl.Type) + ": " + formatTypeRef(impl.Protocol)
	if len(impl.AssociatedTypes) != 0 {
		header += ":"
	}
	p.line(0, header)
	p.associatedTypes(impl.AssociatedTypes)
}

func (p *sourcePrinter) associatedTypes(types []frontend.AssociatedTypeDecl) {
	for _, assoc := range types {
		line := "type " + assoc.Name
		if formatTypeRefPresent(assoc.Type) {
			line += " = " + formatTypeRef(assoc.Type)
		}
		p.line(1, line)
	}
}

func (p *sourcePrinter) globalDecl(g *frontend.GlobalDecl) {
	p.driverAttributes(0, g.Driver)
	if g.Extern != "" {
		p.line(0, publicPrefix(g.Public)+`extern "C":`)
		header := "static "
		if !g.Mutable {
			header += "const "
		}
		p.line(1, header+g.Name+": "+formatTypeRef(g.Type)+formatExternAlias(g.Name, g.Extern))
		return
	}
	kw := "val"
	if g.Mutable {
		kw = "var"
	} else if g.Const {
		kw = "const"
	}
	line := kw + " " + g.Name
	line = publicPrefix(g.Public) + line
	if formatTypeRefPresent(g.Type) {
		line += ": " + formatTypeRef(g.Type)
	}
	if g.Init != nil {
		line += " = " + p.formatExpr(g.Init)
	}
	p.line(0, line)
}

func (p *sourcePrinter) funcDecl(fn *frontend.FuncDecl) {
	p.targetGuard(fn.Pos)
	p.funcDeclWithName(fn, fn.Name)
}

func (p *sourcePrinter) funcDeclWithName(fn *frontend.FuncDecl, name string) {
	p.funcDeclWithNameAt(fn, name, 0)
}

func (p *sourcePrinter) funcDeclWithNameAt(
	fn *frontend.FuncDecl,
	name string,
	indent int,
) {
	p.driverAttributes(indent, fn.Driver)
	p.shaderAttributes(indent, fn.Shader)
	if fn.Extern != "" {
		p.externFunction(fn, indent)
		return
	}
	if fn.SurfaceTextIntrinsic != "" {
		p.line(indent, "@surface_text_intrinsic("+strconv.Quote(fn.SurfaceTextIntrinsic)+")")
		typeParams := formatTypeParameters(fn.TypeParams, fn.TypeParamBounds)
		header := p.functionHeaderLayout(
			"func", fn.Async, name+typeParams, fn.Params, fn.ReturnType,
			fn.ReturnOwnership, fn.HasThrows, fn.Throws,
		)
		if fn.Public {
			header.open = "pub " + header.open
		}
		if header.needsMultiline(indent, "") {
			p.emitMultilineFunctionHeader(indent, header, "")
		} else {
			p.line(indent, header.singleLine())
		}
		if len(fn.Uses) > 0 {
			p.line(indent, "uses "+strings.Join(fn.Uses, ", "))
		}
		for _, clause := range fn.SemanticClauses {
			p.line(indent, p.formatSemanticClause(clause))
		}
		return
	}
	derivedExport := fn.Driver.NoMangle || fn.Driver.LinkName != "" ||
		((fn.Driver.Interrupt || fn.Driver.Weak) && fn.ExportName == fn.Name)
	if fn.ExportName != "" && !derivedExport {
		p.line(indent, "@export("+strconv.Quote(fn.ExportName)+")")
	}
	typeParams := formatTypeParameters(fn.TypeParams, fn.TypeParamBounds)
	keyword := "func"
	if fn.Closure && !fn.Synthetic {
		keyword = "closure"
	}
	header := p.functionHeaderLayout(
		keyword,
		fn.Async,
		name+typeParams,
		fn.Params,
		fn.ReturnType,
		fn.ReturnOwnership,
		fn.HasThrows,
		fn.Throws,
	)
	if fn.Public {
		header.open = "pub " + header.open
	}
	p.emitFunctionHeaderWithModifiers(indent, header, fn.Uses, fn.SemanticClauses)
	p.stmts(fn.Body, indent+1)
}

func (p *sourcePrinter) protocolRequirementDecl(
	sig frontend.FuncSigDecl,
	indent int,
) {
	typeParams := ""
	if len(sig.TypeParams) > 0 {
		typeParams = "<" + strings.Join(sig.TypeParams, ", ") + ">"
	}
	header := p.functionHeaderLayout(
		"func",
		sig.Async,
		sig.Name+typeParams,
		sig.Params,
		sig.ReturnType,
		sig.ReturnOwnership,
		sig.HasThrows,
		sig.Throws,
	)
	if sig.HasDefault {
		p.emitFunctionHeaderWithModifiers(indent, header, sig.Uses, nil)
		p.stmts(sig.DefaultBody, indent+1)
		return
	}
	uses := append([]string(nil), sig.Uses...)
	sort.Strings(uses)
	usesLine := ""
	if len(uses) > 0 {
		usesLine = "uses " + strings.Join(uses, ", ")
	}
	if !header.needsMultiline(indent, "") {
		singleLine := header.singleLine()
		if usesLine == "" ||
			sourceLineWidth(indent, singleLine+" "+usesLine) <= sourceFormatMaxVisibleWidth {
			if usesLine != "" {
				singleLine += " " + usesLine
			}
			p.line(indent, singleLine)
			return
		}
		p.line(indent, singleLine)
		p.line(indent, usesLine)
		return
	}
	p.emitMultilineFunctionHeader(indent, header, "")
	if usesLine != "" {
		p.line(indent, usesLine)
	}
}

func (p *sourcePrinter) testDecl(test *frontend.TestDecl) {
	p.targetGuard(test.At)
	kind := "test"
	if test.Benchmark {
		kind = "bench"
	}
	p.line(0, kind+" "+strconv.Quote(test.Name)+":")
	p.stmts(test.Body, 1)
}

func (p *sourcePrinter) stmts(stmts []frontend.Stmt, indent int) {
	for _, stmt := range stmts {
		p.stmt(stmt, indent)
	}
}

func (p *sourcePrinter) ifStmt(s *frontend.IfStmt, indent int, prefix string) {
	if s.Comptime {
		prefix += " comptime"
	}
	p.emitExprStatement(indent, prefix+" ", s.Cond, ":")
	p.stmts(s.Then, indent+1)
	p.elseStmts(s.Else, indent)
}

func (p *sourcePrinter) ifLetStmt(s *frontend.IfLetStmt, indent int, prefix string) {
	binding := s.Name
	if s.Pattern != nil {
		binding = p.formatExpr(s.Pattern)
	}
	p.emitExprStatement(indent, prefix+" let "+binding+" = ", s.Value, ":")
	p.stmts(s.Then, indent+1)
	p.elseStmts(s.Else, indent)
}

func (p *sourcePrinter) elseStmts(stmts []frontend.Stmt, indent int) {
	if len(stmts) == 0 {
		return
	}
	if len(stmts) == 1 && !p.preserveNestedElse {
		switch nested := stmts[0].(type) {
		case *frontend.IfStmt:
			p.ifStmt(nested, indent, "else if")
			return
		case *frontend.IfLetStmt:
			p.ifLetStmt(nested, indent, "else if")
			return
		}
	}
	p.line(indent, "else:")
	p.stmts(stmts, indent+1)
}

func (p *sourcePrinter) emitMatchExprStatement(
	indent int,
	prefix string,
	expr frontend.Expr,
) bool {
	match, ok := expr.(*frontend.MatchExpr)
	if !ok {
		return false
	}
	p.line(indent, prefix+"match "+p.formatExpr(match.Value)+":")
	for _, c := range match.Cases {
		guard := ""
		if c.Guard != nil {
			guard = " if " + p.formatExpr(c.Guard)
		}
		if c.Default {
			p.line(indent, "case _"+guard+":")
		} else {
			p.line(indent, "case "+p.formatExpr(c.Pattern)+guard+":")
		}
		p.exprBlock(indent+1, c.Value)
	}
	return true
}

func (p *sourcePrinter) emitCatchExprStatement(
	indent int,
	prefix string,
	expr frontend.Expr,
) bool {
	catch, ok := expr.(*frontend.CatchExpr)
	if !ok {
		return false
	}
	p.line(indent, prefix+"catch "+p.formatExpr(catch.Call)+":")
	for _, c := range catch.Cases {
		guard := ""
		if c.Guard != nil {
			guard = " if " + p.formatExpr(c.Guard)
		}
		if c.Default {
			p.line(indent, "case _"+guard+":")
		} else {
			p.line(indent, "case "+p.formatExpr(c.Pattern)+guard+":")
		}
		p.exprBlock(indent+1, c.Value)
	}
	return true
}

func (p *sourcePrinter) emitDropMultilineExprStatement(
	indent int,
	expr frontend.Expr,
) bool {
	switch value := expr.(type) {
	case *frontend.MatchExpr:
		p.line(indent, "drop(match "+p.formatExpr(value.Value)+":")
		for _, matchCase := range value.Cases {
			guard := ""
			if matchCase.Guard != nil {
				guard = " if " + p.formatExpr(matchCase.Guard)
			}
			if matchCase.Default {
				p.line(indent+1, "case _"+guard+":")
			} else {
				p.line(indent+1, "case "+p.formatExpr(matchCase.Pattern)+guard+":")
			}
			p.exprBlock(indent+2, matchCase.Value)
		}
		p.line(indent, ")")
		return true
	case *frontend.CatchExpr:
		p.line(indent, "drop(catch "+p.formatExpr(value.Call)+":")
		for _, catchCase := range value.Cases {
			guard := ""
			if catchCase.Guard != nil {
				guard = " if " + p.formatExpr(catchCase.Guard)
			}
			if catchCase.Default {
				p.line(indent+1, "case _"+guard+":")
			} else {
				p.line(indent+1, "case "+p.formatExpr(catchCase.Pattern)+guard+":")
			}
			p.exprBlock(indent+2, catchCase.Value)
		}
		p.line(indent, ")")
		return true
	default:
		return false
	}
}

func (p *sourcePrinter) stmt(stmt frontend.Stmt, indent int) {
	switch s := stmt.(type) {
	case *frontend.PrintStmt:
		p.emitExprStatement(indent, "print(", s.Value, ")")
	case *frontend.ExpectStmt:
		if p.testFunction != "" {
			p.line(indent, "if !("+p.formatExpr(s.Cond)+"):")
			location := frontend.FormatPos(s.Pos())
			failure := "expect failed: " + p.formatExpr(s.Cond) + "\nstacktrace:\n  " +
				p.testFunction + " (" + location + ")\n"
			p.line(indent+1, "print("+strconv.Quote(failure)+")")
			p.line(indent+1, "return 1")
			return
		}
		p.emitExprStatement(indent, "expect ", s.Cond, "")
	case *frontend.ReturnStmt:
		if _, unit := s.Value.(*frontend.UnitExpr); unit {
			p.line(indent, "return")
			return
		}
		if p.emitClosureValueStatement(indent, "return ", s.Value) {
			return
		}
		if p.emitMatchExprStatement(indent, "return ", s.Value) {
			return
		}
		if p.emitCatchExprStatement(indent, "return ", s.Value) {
			return
		}
		p.emitExprStatement(indent, "return ", s.Value, "")
	case *frontend.ThrowStmt:
		if p.emitClosureValueStatement(indent, "throw ", s.Value) {
			return
		}
		p.emitExprStatement(indent, "throw ", s.Value, "")
	case *frontend.DeferStmt:
		p.line(indent, "defer:")
		p.stmts(s.Body, indent+1)
	case *frontend.BreakStmt:
		p.line(indent, "break")
	case *frontend.ContinueStmt:
		p.line(indent, "continue")
	case *frontend.LetStmt:
		kw := "let"
		if s.Mutable {
			kw = "var"
		} else if s.Const {
			kw = "const"
		}
		line := kw + " " + s.Name
		if formatTypeRefPresent(s.Type) {
			line += ": " + formatTypeRef(s.Type)
		}
		line += " = "
		if p.emitClosureValueStatement(indent, line, s.Value) {
			return
		}
		if p.emitMatchExprStatement(indent, line, s.Value) {
			return
		}
		if p.emitCatchExprStatement(indent, line, s.Value) {
			return
		}
		p.emitExprStatement(indent, line, s.Value, "")
	case *frontend.AssignStmt:
		if s.Op != 0 && s.CompoundValue != nil {
			prefix := p.formatExpr(s.Target) + " " + tokenOp(s.Op) + "= "
			p.emitExprStatement(indent, prefix, s.CompoundValue, "")
			return
		}
		formattedTarget := p.formatExpr(s.Target)
		if sourceLineWidth(indent, formattedTarget+" =") > sourceFormatMaxVisibleWidth {
			formattedTarget = p.formatExprForWidth(s.Target, indent, "", " =")
			targetLines := strings.Split(formattedTarget, "\n")
			for index, line := range targetLines {
				if index == len(targetLines)-1 {
					line += " ="
				}
				p.line(indent, line)
			}
			p.emitExprStatement(indent+1, "", s.Value, "")
			return
		}
		target := formattedTarget + " = "
		if p.emitClosureValueStatement(indent, target, s.Value) {
			return
		}
		if p.emitMatchExprStatement(indent, target, s.Value) {
			return
		}
		if p.emitCatchExprStatement(indent, target, s.Value) {
			return
		}
		p.emitExprStatement(indent, target, s.Value, "")
	case *frontend.IfStmt:
		p.ifStmt(s, indent, "if")
	case *frontend.IfLetStmt:
		p.ifLetStmt(s, indent, "if")
	case *frontend.WhileStmt:
		p.emitExprStatement(indent, "while ", s.Cond, ":")
		p.stmts(s.Body, indent+1)
	case *frontend.ForRangeStmt:
		if s.Iterable != nil {
			p.line(indent, "for "+s.Name+" in "+p.formatExpr(s.Iterable)+":")
		} else {
			p.line(indent, "for "+s.Name+" in "+p.formatExpr(s.Start)+"..<"+p.formatExpr(s.End)+":")
		}
		p.stmts(s.Body, indent+1)
	case *frontend.MatchStmt:
		p.line(indent, "match "+p.formatExpr(s.Value)+":")
		for _, c := range s.Cases {
			guard := ""
			if c.Guard != nil {
				guard = " if " + p.formatExpr(c.Guard)
			}
			if c.Default {
				p.line(indent, "case _"+guard+":")
			} else {
				p.line(indent, "case "+p.formatExpr(c.Pattern)+guard+":")
			}
			p.stmts(c.Body, indent+1)
		}
	case *frontend.UnsafeStmt:
		p.line(indent, "unsafe:")
		p.stmts(s.Body, indent+1)
	case *frontend.IslandStmt:
		p.line(indent, "island("+p.formatExpr(s.Size)+") as "+s.Name+":")
		p.stmts(s.Body, indent+1)
	case *frontend.FreeStmt:
		p.emitExprStatement(indent, "free(", s.Value, ")")
	case *frontend.DropStmt:
		if p.emitDropMultilineExprStatement(indent, s.Value) {
			return
		}
		p.emitExprStatement(indent, "drop(", s.Value, ")")
	case *frontend.ExprStmt:
		if p.emitClosureValueStatement(indent, "", s.Expr) {
			return
		}
		p.emitExprStatement(indent, "", s.Expr, "")
	}
}

func (p *sourcePrinter) line(indent int, s string) {
	p.b.WriteString(strings.Repeat(" ", indent*4))
	p.b.WriteString(s)
	p.b.WriteByte('\n')
}

func (p *sourcePrinter) exprBlock(indent int, expr frontend.Expr) {
	formatted := p.formatExprForWidth(expr, indent, "", "")
	for _, line := range strings.Split(formatted, "\n") {
		p.line(indent, line)
	}
}

func (p *sourcePrinter) emitExprStatement(
	indent int,
	prefix string,
	expr frontend.Expr,
	suffix string,
) {
	if expr == nil {
		p.line(indent, prefix+suffix)
		return
	}
	formatted := p.formatExprForWidth(expr, indent, prefix, suffix)
	lines := strings.Split(formatted, "\n")
	if strings.HasSuffix(prefix, "= ") &&
		sourceLineWidth(indent, prefix+lines[0]+suffix) > sourceFormatMaxVisibleWidth {
		p.line(indent, strings.TrimSuffix(prefix, " "))
		formatted = p.formatExprForWidth(expr, indent+1, "", suffix)
		lines = strings.Split(formatted, "\n")
		indent++
		prefix = ""
	}
	if suffix == ":" && len(lines) > 1 &&
		(strings.HasPrefix(prefix, "if ") || strings.HasPrefix(prefix, "else if ") ||
			strings.HasPrefix(prefix, "while ")) {
		for index := 1; index < len(lines); index++ {
			lines[index] = "   " + strings.TrimLeft(lines[index], " ")
		}
	}
	if len(lines) == 1 {
		p.line(indent, prefix+lines[0]+suffix)
		return
	}
	p.line(indent, prefix+lines[0])
	for index, line := range lines[1:] {
		if index == len(lines)-2 {
			line += suffix
		}
		p.line(indent, line)
	}
}

func (p *sourcePrinter) blank() {
	p.b.WriteByte('\n')
}

func formatTypeRefPresent(ref frontend.TypeRef) bool {
	if ref.Name != "" || ref.Elem != nil || ref.Return != nil {
		return true
	}
	if len(ref.Params) > 0 || len(ref.TypeArgs) > 0 {
		return true
	}
	switch ref.Kind {
	case frontend.TypeRefSlice,
		frontend.TypeRefArray,
		frontend.TypeRefOptional,
		frontend.TypeRefFunction,
		frontend.TypeRefRawPointer,
		frontend.TypeRefDynamic,
		frontend.TypeRefTuple:
		return true
	default:
		return false
	}
}

func formatWhere(ref frontend.TypeRef, subject string) string {
	var out strings.Builder
	for i, b := range ref.Where {
		if i == 0 {
			out.WriteString(" where ")
		} else {
			out.WriteString(" && ")
		}
		out.WriteString(subject + " " + b.Op + " ")
		if b.Negative {
			out.WriteByte('-')
		}
		out.WriteString(strconv.FormatUint(b.Magnitude, 10))
	}
	return out.String()
}

func formatTypeRef(ref frontend.TypeRef) string {
	if name, vector := frontend.FormatVectorType(ref, formatTypeRef); vector {
		return name
	}
	if name, grouped := frontend.FormatGroupedCollectionTypeV4(ref, formatTypeRef); grouped {
		return name
	}
	switch ref.Kind {
	case frontend.TypeRefSlice:
		return "[]" + formatTypeRef(*ref.Elem)
	case frontend.TypeRefArray:
		return "[" + strconv.Itoa(ref.Len) + "]" + formatTypeRef(*ref.Elem)
	case frontend.TypeRefOptional:
		return formatTypeRef(*ref.Elem) + "?"
	case frontend.TypeRefRawPointer:
		return frontend.RawPointerTypeName(ref, formatTypeRef(*ref.Elem))
	case frontend.TypeRefDynamic:
		return "dyn " + formatTypeRef(*ref.Elem)
	case frontend.TypeRefTuple:
		return formatTuple(formatTypeList(ref.TypeArgs))
	case frontend.TypeRefCFunction:
		return formatCFunctionType(ref)
	case frontend.TypeRefFunction:
		params := make([]string, 0, len(ref.Params))
		for i, param := range ref.Params {
			formatted := formatTypeRef(param)
			if i < len(ref.ParamOwnership) && ref.ParamOwnership[i] != "" {
				formatted = ref.ParamOwnership[i] + " " + formatted
			}
			params = append(params, formatted)
		}
		ret := "?"
		if ref.Return != nil {
			ret = formatTypeRef(*ref.Return)
			if ref.ReturnOwnership != "" {
				ret = ref.ReturnOwnership + " " + ret
			}
		}
		out := "fn(" + strings.Join(params, ", ") + ") -> " + ret
		if ref.Throws != nil {
			out += " throws " + formatTypeRef(*ref.Throws)
		}
		if len(ref.Uses) > 0 {
			out += " uses " + strings.Join(ref.Uses, ", ")
		}
		return out
	default:
		if len(ref.TypeArgs) == 0 {
			return ref.Name
		}
		return ref.Name + "<" + strings.Join(formatTypeList(ref.TypeArgs), ", ") + ">"
	}
}

const sourceFormatMaxVisibleWidth = 100

type functionHeaderLayout struct {
	open   string
	params []string
	close  string
}

func (h functionHeaderLayout) singleLine() string {
	return h.open + strings.Join(h.params, ", ") + h.close
}

func (h functionHeaderLayout) needsMultiline(indent int, terminal string) bool {
	return len(h.params) > 0 &&
		sourceLineWidth(indent, h.singleLine()+terminal) > sourceFormatMaxVisibleWidth
}

func sourceLineWidth(indent int, line string) int {
	return indent*4 + utf8.RuneCountInString(line)
}

func (p *sourcePrinter) functionHeaderLayout(
	keyword string,
	async bool,
	name string,
	params []frontend.ParamDecl,
	retType frontend.TypeRef,
	returnOwnership string,
	hasThrows bool,
	throws frontend.TypeRef,
) functionHeaderLayout {
	formattedParams := make([]string, 0, len(params))
	for _, param := range params {
		typ := formatTypeRef(param.Type) + formatWhere(param.Type, param.Name)
		if param.Ownership != "" {
			typ = param.Ownership + " " + typ
		}
		name := shaderParameterPrefix(param.Shader) + param.Name
		formattedParams = append(formattedParams, name+": "+typ)
	}

	open := keyword
	if async {
		open = "async " + open
	}
	if name != "" {
		open += " " + name
	}
	open += "("
	formattedReturn := formatTypeRef(retType)
	if returnOwnership != "" {
		formattedReturn = returnOwnership + " " + formattedReturn
	}
	close := ") -> " + formattedReturn
	if hasThrows {
		close += " throws " + formatTypeRef(throws)
	}
	return functionHeaderLayout{open: open, params: formattedParams, close: close}
}

func (p *sourcePrinter) functionHeader(
	keyword string,
	async bool,
	name string,
	params []frontend.ParamDecl,
	retType frontend.TypeRef,
	returnOwnership string,
	hasThrows bool,
	throws frontend.TypeRef,
) string {
	return p.functionHeaderLayout(
		keyword,
		async,
		name,
		params,
		retType,
		returnOwnership,
		hasThrows,
		throws,
	).singleLine()
}

func (p *sourcePrinter) emitFunctionHeaderWithModifiers(
	indent int,
	header functionHeaderLayout,
	uses []string,
	clauses []frontend.SemanticClause,
) {
	modifiers := p.functionModifiers(uses, clauses)
	terminal := ""
	if len(modifiers) == 0 {
		terminal = ":"
	}
	if !header.needsMultiline(indent, terminal) {
		p.emitHeaderWithModifiers(indent, header.singleLine(), uses, clauses)
		return
	}
	p.emitMultilineFunctionHeader(indent, header, terminal)
	for index, modifier := range modifiers {
		if index == len(modifiers)-1 {
			modifier += ":"
		}
		p.line(indent, modifier)
	}
}

func (p *sourcePrinter) emitMultilineFunctionHeader(
	indent int,
	header functionHeaderLayout,
	terminal string,
) {
	p.line(indent, header.open)
	for index, param := range header.params {
		if index < len(header.params)-1 {
			param += ","
		}
		p.line(indent+1, param)
	}
	p.line(indent, header.close+terminal)
}

func (p *sourcePrinter) emitHeaderWithModifiers(
	indent int,
	header string,
	uses []string,
	clauses []frontend.SemanticClause,
) {
	modifiers := p.functionModifiers(uses, clauses)
	if len(modifiers) == 0 {
		p.line(indent, header+":")
		return
	}

	p.line(indent, header)
	for i, mod := range modifiers {
		if i == len(modifiers)-1 {
			mod += ":"
		}
		p.line(indent, mod)
	}
}

func (p *sourcePrinter) functionModifiers(
	uses []string,
	clauses []frontend.SemanticClause,
) []string {
	out := make([]string, 0, len(clauses)+1)
	if len(uses) > 0 {
		sorted := append([]string(nil), uses...)
		sort.Strings(sorted)
		out = append(out, "uses "+strings.Join(sorted, ", "))
	}
	for _, clause := range clauses {
		out = append(out, p.formatSemanticClause(clause))
	}
	return out
}
