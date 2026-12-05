package compiler

import (
	"strconv"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"unicode/utf8"
)

type sourceDocKind uint8

const (
	sourceDocText sourceDocKind = iota
	sourceDocConcat
	sourceDocSoftBreak
	sourceDocBreakText
	sourceDocNest
	sourceDocGroup
)

type sourceDoc struct {
	kind   sourceDocKind
	text   string
	indent int
	parts  []sourceDoc
}

func textDoc(text string) sourceDoc {
	return sourceDoc{kind: sourceDocText, text: text}
}

func concatDocs(parts ...sourceDoc) sourceDoc {
	return sourceDoc{kind: sourceDocConcat, parts: parts}
}

func softBreakDoc(flat string) sourceDoc {
	return sourceDoc{kind: sourceDocSoftBreak, text: flat}
}

func breakTextDoc(text string) sourceDoc {
	return sourceDoc{kind: sourceDocBreakText, text: text}
}

func nestDoc(indent int, doc sourceDoc) sourceDoc {
	return sourceDoc{kind: sourceDocNest, indent: indent, parts: []sourceDoc{doc}}
}

func groupDoc(doc sourceDoc) sourceDoc {
	return sourceDoc{kind: sourceDocGroup, parts: []sourceDoc{doc}}
}

func joinDocs(parts []sourceDoc, separator sourceDoc) sourceDoc {
	if len(parts) == 0 {
		return textDoc("")
	}
	joined := make([]sourceDoc, 0, len(parts)*2-1)
	for index, part := range parts {
		if index > 0 {
			joined = append(joined, separator)
		}
		joined = append(joined, part)
	}
	return concatDocs(joined...)
}

type sourceDocCommand struct {
	indent int
	flat   bool
	doc    sourceDoc
}

func renderSourceDoc(doc sourceDoc, startColumn, baseColumn, maximum int) string {
	commands := []sourceDocCommand{{doc: doc}}
	var out strings.Builder
	column := startColumn
	for len(commands) > 0 {
		last := len(commands) - 1
		command := commands[last]
		commands = commands[:last]
		switch command.doc.kind {
		case sourceDocText:
			out.WriteString(command.doc.text)
			column = sourceDocTextColumn(command.doc.text, column)
		case sourceDocConcat:
			commands = pushSourceDocs(commands, command, command.doc.parts)
		case sourceDocSoftBreak:
			if command.flat {
				out.WriteString(command.doc.text)
				column += utf8.RuneCountInString(command.doc.text)
				continue
			}
			out.WriteByte('\n')
			out.WriteString(strings.Repeat(" ", command.indent))
			column = baseColumn + command.indent
		case sourceDocBreakText:
			if !command.flat {
				out.WriteString(command.doc.text)
				column += utf8.RuneCountInString(command.doc.text)
			}
		case sourceDocNest:
			commands = append(commands, sourceDocCommand{
				indent: command.indent + command.doc.indent,
				flat:   command.flat,
				doc:    command.doc.parts[0],
			})
		case sourceDocGroup:
			flatCommands := append([]sourceDocCommand(nil), commands...)
			flatCommands = append(flatCommands, sourceDocCommand{
				indent: command.indent,
				flat:   true,
				doc:    command.doc.parts[0],
			})
			flat := sourceDocFits(
				maximum-column,
				flatCommands,
			)
			commands = append(commands, sourceDocCommand{
				indent: command.indent,
				flat:   flat,
				doc:    command.doc.parts[0],
			})
		}
	}
	return out.String()
}

func pushSourceDocs(
	commands []sourceDocCommand,
	parent sourceDocCommand,
	parts []sourceDoc,
) []sourceDocCommand {
	for index := len(parts) - 1; index >= 0; index-- {
		commands = append(commands, sourceDocCommand{
			indent: parent.indent,
			flat:   parent.flat,
			doc:    parts[index],
		})
	}
	return commands
}

func sourceDocFits(remaining int, commands []sourceDocCommand) bool {
	for remaining >= 0 && len(commands) > 0 {
		last := len(commands) - 1
		command := commands[last]
		commands = commands[:last]
		switch command.doc.kind {
		case sourceDocText:
			if strings.Contains(command.doc.text, "\n") {
				return true
			}
			remaining -= utf8.RuneCountInString(command.doc.text)
		case sourceDocConcat:
			commands = pushSourceDocs(commands, command, command.doc.parts)
		case sourceDocSoftBreak:
			if !command.flat {
				return true
			}
			remaining -= utf8.RuneCountInString(command.doc.text)
		case sourceDocBreakText:
			if !command.flat {
				remaining -= utf8.RuneCountInString(command.doc.text)
			}
		case sourceDocNest, sourceDocGroup:
			commands = append(commands, sourceDocCommand{
				indent: command.indent + sourceDocNestIndent(command.doc),
				flat:   command.flat || command.doc.kind == sourceDocGroup,
				doc:    command.doc.parts[0],
			})
		}
	}
	return remaining >= 0
}

func sourceDocNestIndent(doc sourceDoc) int {
	if doc.kind == sourceDocNest {
		return doc.indent
	}
	return 0
}

func sourceDocTextColumn(text string, current int) int {
	lastNewline := strings.LastIndexByte(text, '\n')
	if lastNewline < 0 {
		return current + utf8.RuneCountInString(text)
	}
	return utf8.RuneCountInString(text[lastNewline+1:])
}

func (p *sourcePrinter) formatExprForWidth(
	expr frontend.Expr,
	indent int,
	prefix string,
	suffix string,
) string {
	maximum := sourceFormatMaxVisibleWidth - utf8.RuneCountInString(suffix)
	return renderSourceDoc(
		p.exprDoc(expr, 0),
		indent*4+utf8.RuneCountInString(prefix),
		indent*4,
		maximum,
	)
}

func (p *sourcePrinter) exprDoc(expr frontend.Expr, parent int) sourceDoc {
	switch value := expr.(type) {
	case *frontend.NumberExpr:
		return textDoc(value.Literal.CanonicalSpelling())
	case *frontend.BoolLitExpr:
		return textDoc(strconv.FormatBool(value.Value))
	case *frontend.NoneLitExpr:
		return textDoc("none")
	case *frontend.SomePatternExpr:
		return textDoc("some(" + value.Name + ")")
	case *frontend.EnumCasePatternExpr:
		if !value.HasPayload {
			return textDoc(value.TypeName + "." + value.CaseName)
		}
		return textDoc(
			value.TypeName + "." + value.CaseName + "(" +
				strings.Join(value.Bindings, ", ") + ")",
		)
	case *frontend.StringLitExpr:
		return textDoc(quoteTetraString(value.Value))
	case *frontend.IdentExpr:
		return textDoc(value.Name)
	case *frontend.UnaryExpr:
		return p.prefixExprDoc(tokenOp(value.Op), value.X, parent)
	case *frontend.TryExpr:
		return p.prefixExprDoc("try ", value.X, parent)
	case *frontend.AwaitExpr:
		return p.prefixExprDoc("await ", value.X, parent)
	case *frontend.BinaryExpr:
		precedence := exprPrecedence(value.Op)
		operands, operators := flattenSourceBinary(value, precedence)
		parts := make([]sourceDoc, 0, len(operands)*2-1)
		parts = append(parts, p.exprDoc(operands[0], sourceBinaryLeftPrecedence(precedence)))
		for index, operator := range operators {
			parts = append(parts,
				textDoc(" "+tokenOp(operator)),
				nestDoc(4, concatDocs(
					softBreakDoc(" "),
					p.exprDoc(operands[index+1], precedence+1),
				)),
			)
		}
		doc := groupDoc(concatDocs(parts...))
		if precedence < parent {
			return concatDocs(textDoc("("), doc, textDoc(")"))
		}
		return doc
	case *frontend.CallExpr:
		if source, ok := p.formatCoreCall(value, parent); ok {
			return textDoc(source)
		}
		args := make([]sourceDoc, 0, len(value.Args))
		for index, arg := range value.Args {
			doc := p.exprDoc(arg, 0)
			if index < len(value.ArgLabels) && value.ArgLabels[index] != "" {
				doc = concatDocs(textDoc(value.ArgLabels[index]+": "), doc)
			}
			args = append(args, doc)
		}
		name := sourceCallName(value.Name)
		if len(value.TypeArgs) > 0 {
			typeArgs := make([]string, 0, len(value.TypeArgs))
			for _, arg := range value.TypeArgs {
				typeArgs = append(typeArgs, formatTypeRef(arg))
			}
			name += "<" + strings.Join(typeArgs, ", ") + ">"
		}
		return sourceCallDoc(name, args, false)
	case *frontend.StructLitExpr:
		fields := make([]sourceDoc, 0, len(value.Fields))
		for _, field := range value.Fields {
			fields = append(fields, concatDocs(
				textDoc(field.Name+": "),
				p.exprDoc(field.Value, 0),
			))
		}
		return sourceCallDoc(formatTypeRef(value.Type), fields, true)
	case *frontend.FieldAccessExpr:
		return concatDocs(p.exprDoc(value.Base, sourcePostfixPrecedence), textDoc("."+value.Field))
	case *frontend.IndexExpr:
		return concatDocs(
			p.exprDoc(value.Base, sourcePostfixPrecedence),
			textDoc("["),
			p.exprDoc(value.Index, 0),
			textDoc("]"),
		)
	default:
		return textDoc(p.formatExprPrec(expr, parent))
	}
}

func (p *sourcePrinter) prefixExprDoc(prefix string, operand frontend.Expr, parent int) sourceDoc {
	doc := concatDocs(textDoc(prefix), p.exprDoc(operand, sourceUnaryPrecedence))
	if sourceUnaryPrecedence < parent {
		return concatDocs(textDoc("("), doc, textDoc(")"))
	}
	return doc
}

func flattenSourceBinary(
	expr *frontend.BinaryExpr,
	precedence int,
) ([]frontend.Expr, []frontend.TokenType) {
	operands := []frontend.Expr{expr.Right}
	operators := []frontend.TokenType{expr.Op}
	left := expr.Left
	for {
		binary, ok := left.(*frontend.BinaryExpr)
		if !ok || exprPrecedence(binary.Op) != precedence ||
			sourceBinaryLeftPrecedence(precedence) != precedence {
			break
		}
		operands = append(operands, binary.Right)
		operators = append(operators, binary.Op)
		left = binary.Left
	}
	operands = append(operands, left)
	for leftIndex, rightIndex := 0, len(operands)-1; leftIndex < rightIndex; {
		operands[leftIndex], operands[rightIndex] = operands[rightIndex], operands[leftIndex]
		leftIndex++
		rightIndex--
	}
	for leftIndex, rightIndex := 0, len(operators)-1; leftIndex < rightIndex; {
		operators[leftIndex], operators[rightIndex] = operators[rightIndex], operators[leftIndex]
		leftIndex++
		rightIndex--
	}
	return operands, operators
}

func sourceCallDoc(name string, args []sourceDoc, trailingComma bool) sourceDoc {
	if len(args) == 0 {
		return textDoc(name + "()")
	}
	separator := concatDocs(textDoc(","), softBreakDoc(" "))
	last := textDoc("")
	if trailingComma {
		last = breakTextDoc(",")
	}
	return groupDoc(concatDocs(
		textDoc(name+"("),
		nestDoc(4, concatDocs(
			softBreakDoc(""),
			joinDocs(args, separator),
			last,
		)),
		softBreakDoc(""),
		textDoc(")"),
	))
}
