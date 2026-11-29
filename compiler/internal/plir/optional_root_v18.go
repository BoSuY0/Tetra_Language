package plir

import "tetra_language/compiler/internal/semantics"

// optionalRootBuiltinMakeV18 reports a builtin slice allocation, under its
// core name or an alias, that lowering births inline: core.make_u8, make_u16,
// make_i32 and make_bool. A slice root born straight from one of these enters
// the guarded slot lane; lowering proves the inline birth against the staged
// slot copy (optionalRootBuiltinBirthV18 in lower).
func optionalRootBuiltinMakeV18(name string) bool {
	if resolved, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		return true
	}
	return false
}
