package frontend

import (
	"fmt"
	"strings"
)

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
	start, err := p.parseConditionExpr()
	if err != nil {
		return nil, err
	}
	var end Expr
	var iterable Expr
	if p.cur.typ == TokenRangeUntil {
		if err := p.next(); err != nil {
			return nil, err
		}
		end, err = p.parseConditionExpr()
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
		if vector, handled, err := p.tryParseVectorLiteral(name, pos); handled {
			return vector, err
		}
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
