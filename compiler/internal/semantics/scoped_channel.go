package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

const (
	ScopedChannelOpen    = "core.__channel_open_internal"
	ScopedChannelControl = "core.__channel_control_internal"
	ScopedChannelSend    = "core.__channel_send_internal"
	ScopedChannelReceive = "core.__channel_receive_internal"
)

// These primitives lend caller-owned storage to the current native scope.
// The caller must retain both backings until that scope drains. The ordinary
// library API keeps the owners in its lexical scope and does not expose aliases.
func checkScopedChannel(
	e *frontend.CallExpr, types map[string]*TypeInfo, module string, imports map[string]string,
	state *regionState, effects *effectContext, check func(frontend.Expr) (string, error),
) (string, int, error) {
	pos := frontend.FormatPos(e.At)
	if state == nil || state.async || !state.explicitMemoryRuntimeV2 || !state.inUnsafe() {
		return "", regionNone, fmt.Errorf(
			"%s: %s requires unsafe, synchronous code and explicit Memory runtime v2", pos, e.Name,
		)
	}
	if len(e.TypeArgs) != 1 || len(e.ArgLabels) != 0 {
		return "", regionNone, fmt.Errorf("%s: %s expects one element type", pos, e.Name)
	}
	elem, err := resolveTypeName(&e.TypeArgs[0], module, imports)
	if err != nil {
		return "", regionNone, err
	}
	backing := "[]" + elem
	if _, err := ensureCanonicalCollectionTypeInfoV1(backing, types); err != nil {
		return "", regionNone, err
	}
	if _, ok := CollectionCapacityLimit(backing, types); !ok {
		return "", regionNone, fmt.Errorf("%s: channel has no flat backing for %q", pos, elem)
	}
	if err := effects.require(e.At, "mem"); err != nil {
		return "", regionNone, err
	}
	want := []string{"u64", "cap.mem"}
	result := "[]i32"
	switch e.Name {
	case ScopedChannelOpen:
		if err := effects.require(e.At, "io"); err != nil {
			return "", regionNone, err
		}
		want = []string{"TaskScope", "[]i32", backing, "cap.mem"}
		result = "u64"
	case ScopedChannelSend, ScopedChannelReceive:
		want = []string{"u64", "i32", backing, "cap.mem"}
		result = "bool"
	}
	if len(e.Args) != len(want) {
		return "", regionNone, fmt.Errorf("%s: %s expects %d arguments", pos, e.Name, len(want))
	}
	for i, arg := range e.Args {
		name, err := check(arg)
		if err != nil {
			return "", regionNone, err
		}
		if name != want[i] {
			return "", regionNone, fmt.Errorf("%s: %s argument %d must be %s", pos, e.Name, i+1, want[i])
		}
	}
	e.TypeArgs[0].Name = elem
	e.ResolvedType = result
	return result, regionNone, nil
}
