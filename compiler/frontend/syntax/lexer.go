package frontend

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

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
	TokenOptionalDot
	TokenCoalesce
	TokenInterpolation
)

type token struct {
	typ         TokenType
	pos         Position
	lit         string
	str         []byte
	stringParts []stringPart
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
		switch l.peek() {
		case '.':
			l.advance()
			return token{typ: TokenOptionalDot, pos: pos, lit: "?."}, nil
		case '?':
			l.advance()
			return token{typ: TokenCoalesce, pos: pos, lit: "??"}, nil
		}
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
