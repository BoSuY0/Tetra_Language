package tsir

import (
	"fmt"
	"slices"
	"strings"

	f "tetra_language/compiler/frontend/syntax"
)

// Units retain structured control flow until imported record layouts are bound.
// Each definition produces one value, statement or region. Operands reference
// earlier definitions, starting at 1. Zero denotes an absent optional operand.
type Unit struct {
	Name       string
	MemoryPlan string
	Code       []Definition
}

type Definition struct {
	Op     string
	Name   string
	Type   string
	Bits   uint64
	Labels []string
	Args   []Ref
}

const (
	maxUnits     = 256
	maxUnitDepth = 128
	maxUnitArgs  = 4096
)

func (e *encoder) unit(u Unit) {
	e.text(u.Name)
	e.text(u.MemoryPlan)
	putList(e, u.Code, func(v Definition) {
		e.text(v.Op)
		e.text(v.Name)
		e.text(v.Type)
		e.putWide(v.Bits)
		putList(e, v.Labels, e.text)
		e.refs(v.Args)
	})
}

func (d *decoder) unit() Unit {
	u := Unit{Name: d.text(512), MemoryPlan: d.text(uint32(len(planPrefix)) + 64)}
	u.Code = getList(d, maxWireNodes, func() Definition {
		v := Definition{Op: d.text(32)}
		if v.Op == "bytes" {
			v.Name = d.text(MaxLiteral)
		} else {
			v.Name = d.text(512)
		}
		v.Type = d.text(512)
		v.Bits = d.wide()
		v.Labels = getList(d, maxUnitArgs, func() string { return d.text(512) })
		v.Args = d.refs(maxUnitArgs)
		return v
	})
	return u
}

func (u *Unit) define(v Definition) Ref {
	u.Code = append(u.Code, v)
	return Ref(len(u.Code))
}

func unitType(t f.TypeRef) (string, error) {
	if len(t.Where) != 0 {
		return "", fmt.Errorf("structured Surface units cannot encode where contracts")
	}
	switch t.Kind {
	case f.TypeRefNamed:
		if len(t.TypeArgs) == 0 && (t.Name == "" || validName(t.Name)) {
			return t.Name, nil
		}
	case f.TypeRefSlice, f.TypeRefOptional:
		if t.Elem != nil && t.Elem.Kind == f.TypeRefNamed {
			elem, err := unitType(*t.Elem)
			if t.Kind == f.TypeRefSlice {
				return "[]" + elem, err
			}
			return "?" + elem, err
		}
	}
	return "", fmt.Errorf("unsupported portable type %q", t.Name)
}

// CompileUnit lowers a portable application module, excluding provider code.
// There is no source text, target guard, path or native object in the unit.
func CompileUnit(file *f.FileAST) (Unit, error) {
	u := Unit{Name: file.Module}
	if !validName(file.Module) || strings.HasPrefix(file.Module, "lib.") ||
		len(file.TargetGuards)+len(file.GlobalAssembly)+len(file.Capsules)+len(file.Enums)+
			len(file.States)+len(file.Views)+len(file.Actors)+len(file.Protocols)+
			len(file.TypeAliases)+len(file.Extensions)+len(file.Impls)+len(file.Tests) != 0 {
		return u, fmt.Errorf("unsupported declarations in %q", file.Module)
	}
	var defs []Ref
	for _, imp := range file.Imports {
		if imp.Public || len(imp.Items) != 0 {
			return u, fmt.Errorf("expected a module import")
		}
		defs = append(defs, u.define(Definition{Op: "import", Name: imp.Path, Type: imp.Alias}))
	}
	for _, s := range file.Structs {
		if len(s.TypeParams) != 0 || s.Union || s.Repr != "" && s.Repr != f.StructReprDefault {
			return u, fmt.Errorf("unsupported record layout %q", s.Name)
		}
		record := Definition{Op: "record", Name: s.Name, Bits: bit(s.Public)}
		for _, field := range s.Fields {
			typ, err := unitType(field.Type)
			if err != nil {
				return u, err
			}
			record.Args = append(record.Args, u.define(Definition{
				Op: "field", Name: field.Name, Type: typ, Bits: bit(field.Public),
			}))
		}
		defs = append(defs, u.define(record))
	}
	for _, g := range file.Globals {
		if g.Mutable || !g.Const || g.Extern != "" || g.Driver != (f.DriverAttributes{}) {
			return u, fmt.Errorf("expected an immutable constant %q", g.Name)
		}
		typ, err := unitType(g.Type)
		if err != nil {
			return u, err
		}
		init, err := u.lower(g.Init)
		if err != nil {
			return u, err
		}
		defs = append(defs, u.define(Definition{
			Op: "constant", Name: g.Name, Type: typ, Bits: bit(g.Public), Args: []Ref{init},
		}))
	}
	for _, fn := range file.Funcs {
		if fn.Extern != "" || fn.ExportName != "" || fn.SurfaceTextIntrinsic != "" ||
			fn.Driver != (f.DriverAttributes{}) || fn.Shader.Stage != "" || fn.Async ||
			fn.Variadic || fn.Synthetic || fn.Closure || fn.ExtensionOf != "" ||
			fn.ReturnOwnership != "" || len(fn.TypeParams) != 0 {
			return u, fmt.Errorf("unsupported function declaration %q", fn.Name)
		}
		typ, err := unitType(fn.ReturnType)
		if err != nil {
			return u, err
		}
		body := Definition{Op: "fn", Name: fn.Name, Type: typ, Bits: bit(fn.Public),
			Labels: slices.Clone(fn.Uses)}
		if fn.Service != "" {
			body.Labels = append(body.Labels, "service:"+fn.Service)
		}
		if fn.HasThrows {
			ex, err := unitType(fn.Throws)
			if err != nil {
				return u, err
			}
			body.Labels = append(body.Labels, "throws:"+ex)
		}
		for _, clause := range fn.SemanticClauses {
			value, err := u.lower(clause.Value)
			if err != nil {
				return u, err
			}
			body.Args = append(body.Args, u.define(Definition{
				Op: "clause", Name: clause.Name, Args: []Ref{value},
			}))
		}
		for _, p := range fn.Params {
			t := p.Type
			t.Where = nil
			typ, err := unitType(t)
			if err != nil {
				return u, err
			}
			value, err := u.lower(p.Default)
			if err != nil {
				return u, err
			}
			args := []Ref{value}
			for _, b := range p.Type.Where {
				args = append(args, u.define(Definition{
					Op: "bound", Name: b.Op, Bits: b.Magnitude, Type: fmt.Sprint(b.Negative),
				}))
			}
			body.Args = append(body.Args, u.define(Definition{
				Op: "param", Name: p.Name, Type: typ, Labels: []string{p.Ownership}, Args: args,
			}))
		}
		code, err := u.region(fn.Body)
		if err != nil {
			return u, fmt.Errorf("%s: %w", fn.Name, err)
		}
		body.Args = append(body.Args, code)
		defs = append(defs, u.define(body))
	}
	u.define(Definition{Op: "module", Args: defs})
	return u, nil
}

func bit(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}

func (u *Unit) region(body []f.Stmt) (Ref, error) {
	r := Definition{Op: "region"}
	for _, s := range body {
		id, err := u.lower(s)
		if err != nil {
			return 0, err
		}
		r.Args = append(r.Args, id)
	}
	return u.define(r), nil
}
