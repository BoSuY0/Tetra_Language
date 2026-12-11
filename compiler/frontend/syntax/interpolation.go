package frontend

import (
	"encoding/hex"
	"path/filepath"
)

// InterpolationModule supplies checked Display and StringBuf operations.
const InterpolationModule = "__tetra.interpolation"

const InterpolationFunctionPrefix = "$interpolate_"

func (p *parser) parseInterpolation() (Expr, error) {
	tok := p.cur
	if err := p.next(); err != nil {
		return nil, err
	}
	p.recordFormatSpan(formatString, tok, tok)
	if p.interpolation.Line == 0 {
		p.interpolation = tok.pos
	}
	fn := &FuncDecl{
		Pos: tok.pos, Synthetic: true,
		ReturnType: TypeRef{At: tok.pos, Kind: TypeRefNamed, Name: "String"},
		Uses:       []string{"alloc", "mem", "io"},
	}
	var args, text []Expr
	for _, part := range tok.stringParts {
		if !part.expression {
			if len(part.text) != 0 {
				text = append(text, &StringLitExpr{At: part.at, Value: part.text})
			}
			continue
		}
		expr, err := p.parseInterpolationPart(part)
		if err != nil {
			return nil, diagnosticErrorf(part.at, "invalid string interpolation: %s", err)
		}
		args = append(args, expr)
		text = append(text, addInterpolationHole(fn, part.at))
	}
	file := hex.EncodeToString([]byte(filepath.Base(tok.pos.File)))
	fn.Name = InterpolationFunctionPrefix + file + "_" + itoa(len(p.interpolationDecls))
	result := interpolationResult(fn, text)
	fn.Body = append(fn.Body, &ReturnStmt{At: tok.pos, Value: result})
	p.interpolationDecls = append(p.interpolationDecls, fn)
	return p.parsePostfix(&CallExpr{At: tok.pos, Name: fn.Name, Args: args})
}

func addInterpolationHole(fn *FuncDecl, at Position) Expr {
	index := itoa(len(fn.Params))
	typeParam, input, output := "T"+index, "input"+index, "piece"+index
	fn.TypeParams = append(fn.TypeParams, typeParam)
	fn.TypeParamBounds = append(fn.TypeParamBounds, TypeParamBound{
		Name: typeParam, At: at,
		Bound: TypeRef{At: at, Kind: TypeRefNamed, Name: "lib.core.fmt.Display"},
	})
	fn.Params = append(fn.Params, ParamDecl{
		At: at, Name: input, Ownership: "borrow",
		Type: TypeRef{At: at, Kind: TypeRefNamed, Name: typeParam},
	})
	step := interpolationStep(fn)
	fn.Body = append(fn.Body, &LetStmt{
		At: step, Name: output,
		Value: interpolationCall(step, "display", &IdentExpr{At: at, Name: input}),
	})
	return &IdentExpr{At: step, Name: output}
}

// Bind the intermediate owners before borrowing them. Pair adjacent pieces
// to avoid copying the same long prefix once per hole.
func interpolationResult(fn *FuncDecl, pieces []Expr) Expr {
	if len(pieces) == 1 {
		return pieces[0]
	}
	mid := len(pieces) / 2
	left := interpolationResult(fn, pieces[:mid])
	right := interpolationResult(fn, pieces[mid:])
	name := "joined" + itoa(len(fn.Body))
	at := interpolationStep(fn)
	fn.Body = append(fn.Body, &LetStmt{
		At: at, Name: name, Value: interpolationCall(at, "join", left, right),
	})
	return &IdentExpr{At: at, Name: name}
}

// Release lowering locates generated statements by their source positions.
// Assign each allocation its own position within this synthetic function.
func interpolationStep(fn *FuncDecl) Position {
	at := fn.Pos
	at.Col += len(fn.Body) + 1
	return at
}

func interpolationCall(at Position, name string, args ...Expr) *CallExpr {
	return &CallExpr{At: at, Name: InterpolationModule + "." + name, Args: args}
}

func (p *parser) parseInterpolationPart(part stringPart) (Expr, error) {
	l := newLexer(part.text, part.at.File)
	l.line, l.col = part.at.Line, part.at.Col
	sub := *p
	sub.l = l
	sub.prev = token{}
	sub.suppressStructLiteral = false
	sub.formatSurface = nil
	var err error
	if sub.cur, err = l.nextToken(); err != nil {
		return nil, err
	}
	if sub.peek, err = l.nextToken(); err != nil {
		return nil, err
	}
	expr, err := sub.parseExpr()
	if err != nil {
		return nil, err
	}
	if sub.cur.typ != TokenEOF {
		return nil, sub.unexpected("end of interpolation")
	}
	p.optionalSeq, p.closureSeq = sub.optionalSeq, sub.closureSeq
	p.closureDecls = sub.closureDecls
	p.interpolationDecls = sub.interpolationDecls
	return expr, nil
}
