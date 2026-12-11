// Package shader checks the pure shader subset of the Tetra syntax tree.
package shader

import (
	"fmt"

	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
)

// CheckFile checks shaders independently of the host declarations in a source file.
// Kernel names in the result are local to the file's module.
func CheckFile(file *frontend.FileAST, caps ir.TargetCaps) (ir.Module, error) {
	var module ir.Module
	names := make(map[string]bool)
	for _, fn := range file.Funcs {
		_, seen := names[fn.Name]
		if seen && (names[fn.Name] || fn.Shader.Stage != "") {
			return ir.Module{}, errorAt(fn.Pos, "duplicate shader or host function %q", fn.Name)
		}
		if fn.Shader.Stage == "" {
			names[fn.Name] = false
			continue
		}
		names[fn.Name] = true
		k, err := CheckKernel(fn, caps)
		if err != nil {
			return ir.Module{}, err
		}
		module.Kernels = append(module.Kernels, k)
	}
	return module, nil
}

func CheckKernel(fn *frontend.FuncDecl, caps ir.TargetCaps) (ir.Kernel, error) {
	if caps.PixelFormat == "" {
		caps.PixelFormat = ir.RGBA32F
	}
	if !caps.PixelFormat.Valid() {
		return ir.Kernel{}, errorAt(fn.Pos, "unknown TargetCaps pixel format %q", caps.PixelFormat)
	}
	if fn.Async || fn.HasThrows || len(fn.Uses) != 0 || len(fn.SemanticClauses) != 0 ||
		fn.Extern != "" || fn.ExportName != "" || fn.SurfaceTextIntrinsic != "" ||
		fn.Driver != (frontend.DriverAttributes{}) || fn.ExtensionOf != "" || fn.Closure ||
		fn.ReturnOwnership != "" || len(fn.TypeParams) != 0 {
		return ir.Kernel{}, errorAt(fn.Pos, "@shader functions must have a pure, concrete header")
	}
	c := checker{caps: caps, kernel: ir.Kernel{
		Name: fn.Name, Stage: ir.Stage(fn.Shader.Stage), WorkgroupSize: fn.Shader.WorkgroupSize,
	}}
	if c.kernel.Stage == ir.Compute && c.kernel.WorkgroupSize == [3]uint32{} {
		c.kernel.WorkgroupSize = [3]uint32{1, 1, 1}
	}
	if err := c.outputs(fn.ReturnType); err != nil {
		return ir.Kernel{}, err
	}
	env := &scope{names: make(map[string]symbol)}
	if err := c.parameters(fn.Params, env); err != nil {
		return ir.Kernel{}, err
	}
	b := code{checker: &c, block: &c.kernel.Body, env: env}
	done, err := b.statements(fn.Body)
	if err != nil {
		return ir.Kernel{}, err
	}
	if !done && c.kernel.Stage == ir.Compute {
		c.kernel.Body.Return = &ir.Return{}
	}
	if err := ir.ValidateKernel(c.kernel); err != nil {
		return ir.Kernel{}, errorAt(fn.Pos, "%v", err)
	}
	return c.kernel, nil
}

type checker struct {
	caps   ir.TargetCaps
	kernel ir.Kernel
	lastID ir.Value
}

func (c *checker) outputs(ref frontend.TypeRef) error {
	if ref.Kind == frontend.TypeRefNamed && ref.Name == "void" && len(ref.TypeArgs) == 0 {
		return nil
	}
	refs := []frontend.TypeRef{ref}
	if ref.Kind == frontend.TypeRefTuple && c.kernel.Stage == ir.Vertex {
		refs = ref.TypeArgs
	}
	for _, t := range refs {
		out, err := valueType(t)
		if err != nil {
			return err
		}
		c.kernel.Outputs = append(c.kernel.Outputs, out)
	}
	return nil
}

type symbol struct {
	result operand
	read   ir.Op
	slot   uint32
	kind   ir.BindingKind
}

type scope struct {
	parent *scope
	names  map[string]symbol
}

func (s *scope) lookup(name string) (symbol, bool) {
	for s != nil {
		if v, ok := s.names[name]; ok {
			return v, true
		}
		s = s.parent
	}
	return symbol{}, false
}

func valueType(ref frontend.TypeRef) (ir.Type, error) {
	switch {
	case ref.Kind == frontend.TypeRefNamed && len(ref.TypeArgs) == 0:
		switch t := ir.Type(ref.Name); t {
		case ir.Bool, ir.F32, ir.I32, ir.U32, ir.Vec2, ir.Vec3, ir.Vec4, ir.Mat4:
			return t, nil
		}
	case ref.Kind == frontend.TypeRefVector && ref.Elem != nil &&
		ref.Elem.Kind == frontend.TypeRefNamed && len(ref.Elem.TypeArgs) == 0:
		if ref.Elem.Name == "u32" && ref.Len == 3 {
			return ir.UVec3, nil
		}
		if ref.Elem.Name == "f32" {
			switch ref.Len {
			case 2:
				return ir.Vec2, nil
			case 3:
				return ir.Vec3, nil
			case 4:
				return ir.Vec4, nil
			}
		}
	}
	return ir.Void, errorAt(ref.At, "unsupported shader value type %q", ref.Name)
}

func errorAt(pos frontend.Position, format string, args ...any) error {
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		File: pos.File, Line: pos.Line, Column: pos.Col, Message: fmt.Sprintf(format, args...),
	}}
}
