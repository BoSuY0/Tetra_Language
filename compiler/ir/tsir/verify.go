package tsir

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"tetra_language/compiler/ir/renderir"
)

// Verify checks the executable semantics, including the exact capability and
// memory requirements, without consulting the original compiler or sources.
func Verify(p Program) error {
	if p.Allow&(SurfaceLibrary|ServiceLibrary) != 0 || len(p.Units) != 0 || p.LibraryDigest != "" {
		return verifyUnits(p)
	}
	if p.Allow & ^(IO|Surface) != 0 {
		return fmt.Errorf("TSIR: unsupported capability mask %d", p.Allow)
	}
	if len(p.Functions) == 0 || len(p.Functions) > MaxFunctions {
		return fmt.Errorf("TSIR: invalid function count")
	}
	funcs := make(map[string]*Function, len(p.Functions))
	for i := range p.Functions {
		f := &p.Functions[i]
		if !validName(f.Name) || i != 0 && p.Functions[i-1].Name >= f.Name {
			return fmt.Errorf("TSIR: invalid or unordered function %q", f.Name)
		}
		if f.Uses & ^(p.Allow|Mem|Alloc) != 0 {
			return fmt.Errorf("TSIR: %q uses capabilities missing from allow", f.Name)
		}
		funcs[f.Name] = f
	}
	main := funcs[p.Main]
	if main == nil || len(main.Params) != 0 || main.Generic != nil || main.Result > I32 {
		return fmt.Errorf("TSIR: invalid entry point")
	}
	for _, f := range p.Functions {
		if err := verifyFunction(f, funcs); err != nil {
			return fmt.Errorf("TSIR: function %q: %w", f.Name, err)
		}
	}
	if _, err := memoryGraph(p); err != nil {
		return err
	}
	return verifyRender(p.Render, p.TargetCaps)
}

func validName(s string) bool {
	if len(s) == 0 || len(s) > 512 {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" || strings.HasPrefix(part, "__tetra_") {
			return false
		}
		for i, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
				c == '_' || i > 0 && c >= '0' && c <= '9') {
				return false
			}
		}
	}
	return true
}

func verifyParams(p []Type, max int) bool {
	return len(p) <= max && !slices.ContainsFunc(p, func(t Type) bool {
		return t != I32 && t != I64 && !t.IsBuffer()
	})
}

func verifyFunction(f Function, funcs map[string]*Function) error {
	if !verifyParams(f.Params, MaxParams) || f.Result > MutableWords ||
		(f.Result == Multiple && (len(f.Results) < 2 || !verifyParams(f.Results, MaxParams))) ||
		(f.Result != Multiple && len(f.Results) != 0) ||
		slices.ContainsFunc(f.ReturnTypes(), func(t Type) bool { return t.IsBuffer() && !t.IsOwner() }) {
		return fmt.Errorf("invalid signature")
	}
	if f.Generic != nil {
		g := f.Generic
		suffix, ok := strings.CutPrefix(f.Name, g.Template+"__")
		parts := strings.Split(suffix, "__")
		if !validName(g.Template) || !ok || len(parts) != len(g.Arguments) ||
			len(g.Arguments) > 16 || slices.ContainsFunc(g.Arguments, func(t Type) bool {
			return t != I32
		}) {
			return fmt.Errorf("invalid generic specialization")
		}
		seen := make(map[string]bool, len(parts))
		for _, part := range parts {
			param, ok := strings.CutSuffix(part, "_i32")
			if !ok || !validName(param) || strings.Contains(param, ".") || seen[param] {
				return fmt.Errorf("generic instance name does not match its types")
			}
			seen[param] = true
		}
	}
	if len(f.Blocks) == 0 || len(f.Blocks) > MaxBlocks ||
		!slices.Equal(f.Blocks[0].Params, f.Params) {
		return fmt.Errorf("invalid entry block")
	}
	seen := make([]bool, len(f.Blocks))
	roots := make([]map[Ref]Ref, len(f.Blocks))
	seen[0] = true
	queue := []uint32{0}
	for i := 0; i < len(queue); i++ {
		b := queue[i]
		block := f.Blocks[b]
		scope := bufferScope{roots: roots[b]}
		values, err := verifyBlock(f, block, funcs, &scope)
		if err != nil {
			return fmt.Errorf("block %d: %w", b, err)
		}
		t := block.End
		if t.Kind == Return || t.Kind == ReturnMany {
			continue
		}
		edges := []Edge{t.Next}
		if t.Kind == Branch {
			edges = append(edges, t.Zero)
		}
		for _, e := range edges {
			incoming := scope.edgeRoots(e.Args, values)
			if seen[e.Block] {
				if !maps.Equal(roots[e.Block], incoming) {
					return fmt.Errorf("block %d has inconsistent buffer origins", e.Block)
				}
			} else {
				seen[e.Block], roots[e.Block] = true, incoming
				queue = append(queue, e.Block)
			}
		}
	}
	if len(queue) != len(f.Blocks) {
		return fmt.Errorf("unreachable block")
	}
	return nil
}

func verifyBlock(
	f Function, b Block, funcs map[string]*Function, scope *bufferScope,
) ([]Type, error) {
	if !verifyParams(b.Params, MaxParams) || len(b.Code) > MaxBody {
		return nil, fmt.Errorf("too many values or invalid block parameter")
	}
	values := append([]Type(nil), b.Params...)
	// Keep the recorded entry roots unchanged for checks of later edges.
	scope.roots = maps.Clone(scope.roots)
	scope.add(values, 0)
	arg := func(r Ref, need Type) bool {
		return r != 0 && uint64(r) <= uint64(len(values)) && values[r-1] == need && scope.live(r)
	}
	args := func(refs []Ref, types []Type) bool {
		if len(refs) != len(types) {
			return false
		}
		for i, r := range refs {
			if !arg(r, types[i]) {
				return false
			}
		}
		return true
	}
	for i, in := range b.Code {
		t, params, err := instruction(f, in, values, funcs)
		if err != nil {
			return nil, fmt.Errorf("instruction %d: %w", i, err)
		}
		if in.Op == Call || in.Op == SurfaceExchange || in.Op == SurfaceWait {
			if err := scope.call(in.Args, values, params); err != nil {
				return nil, fmt.Errorf("instruction %d has invalid SSA operands: %w", i, err)
			}
		} else if !args(in.Args, params) {
			return nil, fmt.Errorf("instruction %d has invalid SSA operands", i)
		}
		if in.Op == DropBuffer {
			if err := scope.drop(in.Args[0]); err != nil {
				return nil, fmt.Errorf("instruction %d: %w", i, err)
			}
		}
		if in.Op == WindowBuffer {
			scope.view(Ref(len(values)+1), in.Args[0], params[0])
		}
		if t == Multiple {
			scope.add(funcs[in.Name].Results, len(values))
			values = append(values, funcs[in.Name].Results...)
		} else {
			if t.IsOwner() {
				scope.owners = append(scope.owners, Ref(len(values)+1))
			}
			values = append(values, t)
		}
		if len(values) > MaxParams+MaxBody {
			return nil, fmt.Errorf("too many values in block")
		}
	}

	edge := func(e Edge) bool {
		return e.Block > 0 && uint64(e.Block) < uint64(len(f.Blocks)) &&
			args(e.Args, f.Blocks[e.Block].Params) && scope.transfer(e.Args, values)
	}
	empty := func(e Edge) bool { return e.Block == 0 && len(e.Args) == 0 }
	t := b.End
	if t.Kind != ReturnMany && len(t.Values) != 0 {
		return nil, fmt.Errorf("unexpected tuple return values")
	}
	switch t.Kind {
	case Return:
		ok := f.Result == Void && t.Value == 0 && len(scope.owners) == 0 ||
			f.Result != Void && f.Result != Multiple && arg(t.Value, f.Result) &&
				scope.transfer([]Ref{t.Value}, values)
		if ok && empty(t.Next) && empty(t.Zero) {
			return values, nil
		}
	case ReturnMany:
		if f.Result == Multiple && t.Value == 0 && args(t.Values, f.Results) &&
			scope.transfer(t.Values, values) && empty(t.Next) && empty(t.Zero) {
			return values, nil
		}
	case Jump:
		if t.Value == 0 && edge(t.Next) && empty(t.Zero) {
			return values, nil
		}
	case Branch:
		if arg(t.Value, I32) && edge(t.Next) && edge(t.Zero) {
			return values, nil
		}
	}
	return nil, fmt.Errorf("invalid terminator or cross-block value")
}

var wordOperands = [...]Type{I32, I32}

func instruction(
	f Function, in Instr, values []Type, funcs map[string]*Function,
) (Type, []Type, error) {
	if in.Op != Const && in.Int != 0 || in.Op != Call && in.Name != "" ||
		in.Op != Write && in.Op != LiteralBuffer && in.Text != "" ||
		in.Op != Scalar && in.Numeric != (Numeric{}) ||
		in.Op != ConstWide && in.Op != ConstUnsigned && in.Bits != 0 ||
		in.Op != NewBuffer && in.Buffer != Void {
		return Void, nil, fmt.Errorf("unexpected instruction field")
	}
	switch in.Op {
	case Const:
		return I32, nil, nil
	case ConstUnsigned:
		if in.Bits > 1<<32-1 {
			return Void, nil, fmt.Errorf("unsigned constant exceeds 32 bits")
		}
		return I32, nil, nil
	case ConstWide:
		return I64, nil, nil
	case Scalar:
		sig, ok := in.Numeric.Op.Check(in.Numeric.Kind, in.Numeric.Aux)
		if !ok {
			return Void, nil, fmt.Errorf("invalid scalar operation or representation")
		}
		params := [2]Type{Carrier(sig.Operands[0]), Carrier(sig.Operands[1])}
		return Carrier(sig.Result), params[:sig.Arity], nil
	case Neg:
		return I32, wordOperands[:1], nil
	case Add, Sub, Mul, Div, Mod, Eq, Ne, Lt, Le, Gt, Ge:
		return I32, wordOperands[:], nil
	case Call:
		callee := funcs[in.Name]
		if callee == nil || callee.Uses & ^f.Uses != 0 {
			return Void, nil, fmt.Errorf("unresolved or effectful call to %q", in.Name)
		}
		return callee.Result, callee.Params, nil
	case Write:
		if f.Uses&IO == 0 || len(in.Text) > MaxLiteral {
			return Void, nil, fmt.Errorf("stdout requires uses io and a bounded literal")
		}
		return Void, nil, nil
	case LiteralBuffer:
		if len(in.Text) > MaxLiteral {
			return Void, nil, fmt.Errorf("byte literal exceeds the memory limit")
		}
		return ReadBytes, nil, nil
	case NewBuffer:
		if f.Uses&(Mem|Alloc) != Mem|Alloc || !in.Buffer.IsOwner() {
			return Void, nil, fmt.Errorf("buffer allocation requires uses alloc, mem and an owner type")
		}
		return in.Buffer, wordOperands[:1], nil
	case ReadBuffer, WriteBuffer, DropBuffer, WindowBuffer:
		return bufferInstruction(f, in, values)
	case SurfaceExchange, SurfaceWait:
		if f.Uses&(Mem|Surface) != Mem|Surface {
			return Void, nil, fmt.Errorf("Surface exchange requires uses mem, surface")
		}
		if in.Op == SurfaceWait {
			return I32, []Type{ReadWords}, nil
		}
		return I32, []Type{ReadWords, ReadBytes, MutableBytes}, nil
	default:
		return Void, nil, fmt.Errorf("unknown opcode %d", in.Op)
	}
}

func verifyRender(m renderir.Module, caps renderir.TargetCaps) error {
	if caps.PixelFormat != "" && !caps.PixelFormat.Valid() {
		return fmt.Errorf("TSIR: invalid TargetCaps pixel format")
	}
	if len(m.Kernels) == 0 && (len(m.Passes) != 0 || caps != (renderir.TargetCaps{})) {
		return fmt.Errorf("TSIR: render metadata requires kernels")
	}
	for i, k := range m.Kernels {
		if i > 0 && m.Kernels[i-1].Name >= k.Name {
			return fmt.Errorf("TSIR: unordered render kernels")
		}
		if k.Stage == renderir.Compute && !caps.HasCompute {
			return fmt.Errorf("TSIR: compute kernel needs TargetCaps.has_compute")
		}
	}
	for i, p := range m.Passes {
		if i > 0 && m.Passes[i-1].Name >= p.Name {
			return fmt.Errorf("TSIR: unordered render passes")
		}
		if p.Color != "" && p.Color != caps.PixelFormat {
			return fmt.Errorf("TSIR: render pass conflicts with TargetCaps pixel format")
		}
	}
	if err := renderir.Validate(m); err != nil {
		return fmt.Errorf("TSIR: %w", err)
	}
	return nil
}
