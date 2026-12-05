package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func checkDriverDeclarations(file *frontend.FileAST, triple string, freestanding bool) error {
	for _, g := range file.Globals {
		if g.Driver.NeedsELFLayout() && !freestanding {
			return fmt.Errorf("%s: global layout attributes require a freestanding target", file.Path)
		}
		if g.Driver.NoMangle && g.Driver.LinkName != "" {
			return fmt.Errorf("%s: choose @no_mangle or @link_name", frontend.FormatPos(g.At))
		}
	}
	for _, f := range file.Funcs {
		d := f.Driver
		if d.NeedsELFLayout() && !freestanding {
			return fmt.Errorf("%s: driver attributes require a freestanding target", file.Path)
		}
		if d.Naked && (d.Interrupt || len(f.Params) != 0 || f.Async || f.HasThrows ||
			f.ReturnType.Name != "void" || !nakedBody(f.Body)) {
			return fmt.Errorf("%s: @naked requires a void function with one unsafe asm statement",
				frontend.FormatPos(f.Pos))
		}
		if d.Interrupt && (triple != "x86_64-freestanding" || f.Async || f.HasThrows || d.Weak) {
			return fmt.Errorf("%s: @interrupt requires a freestanding x86-64 function",
				frontend.FormatPos(f.Pos))
		}
		if (d.Interrupt || d.Naked) && (len(f.TypeParams) != 0 || d.Inline == "always") {
			return fmt.Errorf("%s: interrupt and naked functions cannot be generic or inline",
				frontend.FormatPos(f.Pos))
		}
	}
	return nil
}

func nakedBody(body []frontend.Stmt) bool {
	if len(body) != 1 {
		return false
	}
	u, ok := body[0].(*frontend.UnsafeStmt)
	if !ok || len(u.Body) != 1 {
		return false
	}
	s, ok := u.Body[0].(*frontend.ExprStmt)
	if !ok {
		return false
	}
	call, ok := s.Expr.(*frontend.CallExpr)
	return ok && call.Name == frontend.InlineAssemblyCall && len(call.Args) == 1
}

func CheckInterruptSignatures(checked *CheckedProgram) error {
	for _, f := range checked.Funcs {
		if f.Decl == nil || !f.Decl.Driver.Interrupt {
			continue
		}
		at := frontend.FormatPos(f.Decl.Pos)
		sig := checked.FuncSigs[f.Name]
		if !sig.HasNoAlloc || !sig.HasNoBlock || !sig.HasRealtime {
			return fmt.Errorf("%s: @interrupt requires noalloc, noblock and realtime", at)
		}
		if sig.ReturnType != "void" || len(sig.ParamTypes) < 1 || len(sig.ParamTypes) > 2 ||
			len(sig.ParamTypes) == 2 && sig.ParamTypes[1] != "u64" {
			return fmt.Errorf("%s: invalid @interrupt signature", at)
		}
		name, mutable, raw := RawPointerElement(sig.ParamTypes[0])
		if !raw || mutable || !strings.HasSuffix("."+name, ".InterruptStackFrame") {
			return fmt.Errorf("%s: @interrupt requires *const InterruptStackFrame", at)
		}
		layout, err := LayoutOf(name, checked.Types)
		if err != nil || len(layout.Fields) != 5 || layout.Size != 40 || layout.Align != 8 {
			return fmt.Errorf("%s: InterruptStackFrame needs five u64 fields", at)
		}
		for i, field := range layout.Fields {
			if field.Type != "u64" || field.ByteOffset != 8*i {
				return fmt.Errorf("%s: InterruptStackFrame needs five consecutive u64 fields", at)
			}
		}
	}
	return nil
}
