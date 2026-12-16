package driver

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/frontend/syntax"
)

func (p *sourcePrinter) targetGuard(at frontend.Position) {
	for _, guard := range p.targetGuards {
		if !sourcePositionBefore(guard.At, at) || !sourcePositionBefore(at, guard.End) {
			continue
		}
		var options []string
		if guard.OS != "" {
			options = append(options, "target_os = "+quoteTetraString([]byte(guard.OS)))
		}
		if guard.Arch != "" {
			options = append(options, "target_arch = "+quoteTetraString([]byte(guard.Arch)))
		}
		if guard.ABI != "" {
			options = append(options, "target_abi = "+quoteTetraString([]byte(guard.ABI)))
		}
		if guard.Freestanding {
			options = append(options, "freestanding")
		}
		if guard.MemoryV2 {
			options = append(options, `memory_runtime = "v2"`)
		}
		p.line(0, "@cfg("+strings.Join(options, ", ")+")")
	}
}

func sourcePositionBefore(a, b frontend.Position) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}

func sourceCallName(name string) string {
	if name == frontend.InlineAssemblyCall {
		return "asm"
	}
	return name
}

func (p *sourcePrinter) driverAttributes(indent int, d frontend.DriverAttributes) {
	if d.Section != "" {
		p.line(indent, "@section("+quoteTetraString([]byte(d.Section))+")")
	}
	if d.LinkName != "" {
		p.line(indent, "@link_name("+quoteTetraString([]byte(d.LinkName))+")")
	}
	if d.Align != 0 {
		p.line(indent, "@align("+strconv.FormatUint(uint64(d.Align), 10)+")")
	}
	if d.Inline != "" {
		p.line(indent, "@inline("+d.Inline+")")
	}
	for _, attr := range []struct {
		name string
		set  bool
	}{
		{"naked", d.Naked}, {"no_mangle", d.NoMangle}, {"used", d.Used},
		{"weak", d.Weak}, {"cold", d.Cold}, {"interrupt", d.Interrupt},
	} {
		if attr.set {
			p.line(indent, "@"+attr.name)
		}
	}
}

func (p *sourcePrinter) shaderAttributes(indent int, attrs frontend.ShaderAttributes) {
	if attrs.Stage != "" {
		p.line(indent, "@shader("+attrs.Stage+")")
	}
	if w := attrs.WorkgroupSize; w != [3]uint32{} {
		p.line(indent, fmt.Sprintf("@workgroup_size(%d, %d, %d)", w[0], w[1], w[2]))
	}
}

func shaderParameterPrefix(attrs frontend.ShaderParamAttributes) string {
	switch attrs.Kind {
	case "location":
		return fmt.Sprintf("@location(%d) ", attrs.Slot)
	case "binding":
		return fmt.Sprintf("@binding(%d, %d) ", attrs.Set, attrs.Slot)
	case "builtin":
		return "@builtin(" + attrs.Builtin + ") "
	}
	return ""
}

func formatRepresentation(repr string) string {
	if repr == "" || repr == frontend.StructReprDefault {
		return ""
	}
	return "repr(" + strings.ReplaceAll(repr, ",", ", ") + ") "
}

func formatTypeParameters(names []string, bounds []frontend.TypeParamBound) string {
	if len(names) == 0 {
		return ""
	}
	byName := make(map[string]frontend.TypeRef, len(bounds))
	for _, bound := range bounds {
		byName[bound.Name] = bound.Bound
	}
	formatted := make([]string, 0, len(names))
	for _, name := range names {
		if bound, ok := byName[name]; ok {
			name += ": " + formatTypeRef(bound)
		}
		formatted = append(formatted, name)
	}
	return "<" + strings.Join(formatted, ", ") + ">"
}

func formatTypeList(refs []frontend.TypeRef) []string {
	items := make([]string, 0, len(refs))
	for _, ref := range refs {
		items = append(items, formatTypeRef(ref))
	}
	return items
}

func formatExternAlias(name, symbol string) string {
	if name != symbol {
		return " as " + symbol
	}
	return ""
}

func (p *sourcePrinter) externFunction(fn *frontend.FuncDecl, indent int) {
	p.line(indent, publicPrefix(fn.Public)+`extern "C":`)
	header := p.functionHeaderLayout("func", false, fn.Name, fn.Params, fn.ReturnType,
		fn.ReturnOwnership, false, frontend.TypeRef{})
	if fn.Variadic {
		header.params = append(header.params, "...")
	}
	ending := formatExternAlias(fn.Name, fn.Extern)
	if len(fn.Uses) > 0 {
		ending += " uses " + strings.Join(fn.Uses, ", ")
	}
	if header.needsMultiline(indent+1, ending) {
		p.emitMultilineFunctionHeader(indent+1, header, ending)
	} else {
		p.line(indent+1, header.singleLine()+ending)
	}
}

func formatCFunctionType(ref frontend.TypeRef) string {
	args := formatTypeList(ref.Params)
	if ref.Variadic {
		args = append(args, "...")
	}
	return `extern "C" fn(` + strings.Join(args, ", ") + ") -> " + formatTypeRef(*ref.Return)
}

func formatTuple(parts []string) string {
	items := strings.Join(parts, ", ")
	if len(parts) == 1 {
		items += ","
	}
	return "(" + items + ")"
}

func quoteTetraChar(value rune) string {
	const escaped = "'\\"
	switch value {
	case '\n':
		return escaped + "n'"
	case '\r':
		return escaped + "r'"
	case '\t':
		return escaped + "t'"
	case '\\', '\'':
		return escaped + string(value) + "'"
	default:
		if !strconv.IsPrint(value) {
			return escaped + "u{" + strconv.FormatInt(int64(value), 16) + "}'"
		}
		return "'" + string(value) + "'"
	}
}

func formatFloat(value *frontend.FloatExpr) string {
	if !value.Explicit {
		return value.Spelling
	}
	if value.F32 {
		return value.Spelling + "f32"
	}
	return value.Spelling + "f64"
}

const (
	sourceCastPrecedence    = 11
	sourceUnaryPrecedence   = 12
	sourcePostfixPrecedence = 13
)

func sourceBinaryLeftPrecedence(precedence int) int {
	switch precedence {
	case exprPrecedence(frontend.TokenEqEq), exprPrecedence(frontend.TokenLess):
		return precedence + 1
	default:
		return precedence
	}
}

func wrapSourceExpr(source string, precedence, parent int) string {
	if precedence < parent {
		return "(" + source + ")"
	}
	return source
}

func (p *sourcePrinter) formatCoreCall(call *frontend.CallExpr, parent int) (string, bool) {
	switch call.Name {
	case frontend.AddressOfCall:
		source := "&" + p.formatExprPrec(call.Args[0], sourceUnaryPrecedence)
		return wrapSourceExpr(source, sourceUnaryPrecedence, parent), true
	case frontend.CastCall:
		out := p.formatExprPrec(call.Args[0], sourceCastPrecedence) +
			" as " + formatTypeRef(call.TypeArgs[0])
		return wrapSourceExpr(out, sourceCastPrecedence, parent), true
	case frontend.ArrayLiteralCall:
		return "[" + strings.Join(p.formatArguments(call), ", ") + "]", true
	case frontend.VectorLiteralCall:
		return formatTypeRef(call.TypeArgs[0]) + "(" + strings.Join(p.formatArguments(call), ", ") +
			")", true
	case frontend.TupleLiteralCall, frontend.TuplePatternCall:
		return formatTuple(p.formatArguments(call)), true
	case frontend.OrPatternCall:
		return strings.Join(p.formatArguments(call), " | "), true
	case frontend.UntilPatternCall:
		return strings.Join(p.formatArguments(call), "..<"), true
	case frontend.ThroughPatternCall:
		return strings.Join(p.formatArguments(call), "..="), true
	case frontend.SomePatternCall:
		return "some(" + p.formatExpr(call.Args[0]) + ")", true
	}
	if frontend.IsLayoutQuery(call.Name) {
		args := append(formatTypeList(call.TypeArgs), p.formatArguments(call)...)
		return call.Name + "(" + strings.Join(args, ", ") + ")", true
	}
	if member, ok := strings.CutPrefix(call.Name, frontend.TypeMemberCall); ok {
		dot := strings.LastIndexByte(member, '.')
		types := "<" + strings.Join(formatTypeList(call.TypeArgs), ", ") + ">"
		args := strings.Join(p.formatArguments(call), ", ")
		return member[:dot] + types + member[dot:] + "(" + args + ")", true
	}
	if variant, ok := strings.CutPrefix(call.Name, frontend.EnumPatternPrefix); ok {
		name := formatTypeRef(call.TypeArgs[0]) + "." + variant
		return name + "(" + strings.Join(p.formatArguments(call), ", ") + ")", true
	}
	return "", false
}

func (p *sourcePrinter) formatArguments(call *frontend.CallExpr) []string {
	args := make([]string, 0, len(call.Args))
	for i, arg := range call.Args {
		value := p.formatExpr(arg)
		if i < len(call.ArgLabels) && call.ArgLabels[i] != "" {
			value = call.ArgLabels[i] + ": " + value
		}
		args = append(args, value)
	}
	return args
}
