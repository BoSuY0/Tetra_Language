package semantics

import (
	"strings"
	"tetra_language/compiler/internal/frontend"
)

// receiverCall splits value calls while leaving qualified module and static
// type calls unchanged. Nested receivers already occupy the first argument.
func receiverCall(
	e *frontend.CallExpr, isValue func(string) bool,
) (name string, receiver frontend.Expr, prepend bool) {
	if method, ok := strings.CutPrefix(e.Name, "__method."); ok {
		if len(e.Args) != 0 {
			return method, e.Args[0], false
		}
		return "", nil, false
	}
	parts := strings.Split(e.Name, ".")
	if len(parts) < 2 || !isValue(parts[0]) {
		return "", nil, false
	}
	receiver = &frontend.IdentExpr{At: e.At, Name: parts[0]}
	for _, name := range parts[1 : len(parts)-1] {
		receiver = &frontend.FieldAccessExpr{At: e.At, Base: receiver, Field: name}
	}
	return parts[len(parts)-1], receiver, true
}

func applyReceiverCall(
	e *frontend.CallExpr, qualified string, receiver frontend.Expr, prepend bool,
) {
	e.Name = qualified
	if prepend {
		e.Args = append([]frontend.Expr{receiver}, e.Args...)
		if len(e.ArgLabels) > 0 {
			e.ArgLabels = append([]string{""}, e.ArgLabels...)
		}
	}
}

func rewriteConcreteReceiverCall(
	e *frontend.CallExpr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	funcs map[string]FuncSig, infer func(frontend.Expr) (string, error),
) {
	if _, ok, _ := resolveFunctionFieldCall(e.Name, locals); ok {
		return
	}
	name, receiver, prepend := receiverCall(e, func(root string) bool {
		_, local := locals[root]
		_, global := globals[root]
		return local || global
	})
	if receiver == nil {
		return
	}
	typ, err := infer(receiver)
	if err != nil {
		return
	}
	qualified := typ + "." + name
	if _, ok := funcs[qualified]; ok {
		applyReceiverCall(e, qualified, receiver, prepend)
	}
}
