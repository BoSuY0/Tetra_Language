package tsir

import (
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/ir/renderir"
)

// Verify checks the executable semantics, including the exact capability and
// memory requirements, without consulting the original compiler or sources.
func Verify(p Program) error {
	if p.Allow & ^IO != 0 {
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
		if f.Uses & ^p.Allow != 0 {
			return fmt.Errorf("TSIR: %q uses capabilities missing from allow", f.Name)
		}
		funcs[f.Name] = f
	}
	main := funcs[p.Main]
	if main == nil || len(main.Params) != 0 || main.Generic != nil {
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
	return len(p) <= max && !slices.ContainsFunc(p, func(t Type) bool { return t != I32 })
}

func verifyFunction(f Function, funcs map[string]*Function) error {
	if !verifyParams(f.Params, 6) || f.Result > I32 {
		return fmt.Errorf("invalid signature")
	}
	if f.Generic != nil {
		g := f.Generic
		suffix, ok := strings.CutPrefix(f.Name, g.Template+"__")
		parts := strings.Split(suffix, "__")
		if !validName(g.Template) || !ok || len(parts) != len(g.Arguments) ||
			!verifyParams(g.Arguments, 16) {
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
	for b, block := range f.Blocks {
		if err := verifyBlock(f, block, funcs); err != nil {
			return fmt.Errorf("block %d: %w", b, err)
		}
	}
	seen := make([]bool, len(f.Blocks))
	seen[0] = true
	queue := []uint32{0}
	for i := 0; i < len(queue); i++ {
		t := f.Blocks[queue[i]].End
		if t.Kind == Return {
			continue
		}
		edges := []Edge{t.Next}
		if t.Kind == Branch {
			edges = append(edges, t.Zero)
		}
		for _, e := range edges {
			if !seen[e.Block] {
				seen[e.Block] = true
				queue = append(queue, e.Block)
			}
		}
	}
	if len(queue) != len(f.Blocks) {
		return fmt.Errorf("unreachable block")
	}
	return nil
}

func verifyBlock(f Function, b Block, funcs map[string]*Function) error {
	if !verifyParams(b.Params, MaxParams) || len(b.Code) > MaxBody {
		return fmt.Errorf("too many values or invalid block parameter")
	}
	values := append([]Type(nil), b.Params...)
	arg := func(r Ref) bool {
		return r != 0 && uint64(r) <= uint64(len(values)) && values[r-1] == I32
	}
	for i, in := range b.Code {
		t, n, err := instruction(f, in, funcs)
		if err != nil {
			return fmt.Errorf("instruction %d: %w", i, err)
		}
		if len(in.Args) != n || slices.ContainsFunc(in.Args, func(r Ref) bool { return !arg(r) }) {
			return fmt.Errorf("instruction %d has invalid SSA operands", i)
		}
		values = append(values, t)
	}

	edge := func(e Edge) bool {
		return e.Block > 0 && uint64(e.Block) < uint64(len(f.Blocks)) &&
			len(e.Args) == len(f.Blocks[e.Block].Params) &&
			!slices.ContainsFunc(e.Args, func(r Ref) bool { return !arg(r) })
	}
	empty := func(e Edge) bool { return e.Block == 0 && len(e.Args) == 0 }
	t := b.End
	switch t.Kind {
	case Return:
		ok := (f.Result == Void && t.Value == 0) || (f.Result == I32 && arg(t.Value))
		if ok && empty(t.Next) && empty(t.Zero) {
			return nil
		}
	case Jump:
		if t.Value == 0 && edge(t.Next) && empty(t.Zero) {
			return nil
		}
	case Branch:
		if arg(t.Value) && edge(t.Next) && edge(t.Zero) {
			return nil
		}
	}
	return fmt.Errorf("invalid terminator or cross-block value")
}

func instruction(f Function, in Instr, funcs map[string]*Function) (Type, int, error) {
	if in.Op != Const && in.Int != 0 || in.Op != Call && in.Name != "" ||
		in.Op != Write && in.Text != "" {
		return Void, 0, fmt.Errorf("unexpected instruction field")
	}
	switch in.Op {
	case Const:
		return I32, 0, nil
	case Neg:
		return I32, 1, nil
	case Add, Sub, Mul, Div, Mod, Eq, Ne, Lt, Le, Gt, Ge:
		return I32, 2, nil
	case Call:
		callee := funcs[in.Name]
		if callee == nil || callee.Uses & ^f.Uses != 0 {
			return Void, 0, fmt.Errorf("unresolved or effectful call to %q", in.Name)
		}
		return callee.Result, len(callee.Params), nil
	case Write:
		if f.Uses&IO == 0 || len(in.Text) > MaxLiteral {
			return Void, 0, fmt.Errorf("stdout requires uses io and a bounded literal")
		}
		return Void, 0, nil
	default:
		return Void, 0, fmt.Errorf("unknown opcode %d", in.Op)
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
