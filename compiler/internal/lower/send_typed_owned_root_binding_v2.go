package lower

import (
	"fmt"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// Kernel-combined entry owns initialization and teardown. Its actor dispatch
// still needs the compiler's two-slot process accessor. The frozen ACTIVE init
// re-entry rule returns the original root pair after the profile identity
// proof; it does not attach a worker, create a domain, or replace the root.
func AppendSendTypedOwnedRootBindingV2(checked *semantics.CheckedProgram,
	target string, options buildapi.BuildOptions, objects []*tobj.Object,
	codegen func([]ir.IRFunc, [][]byte) (*tobj.Object, error),
	attest func(*tobj.Object) error,
) ([]*tobj.Object, error) {
	if checked == nil || options.InterfaceOnly || options.Emit != buildapi.EmitExe {
		return objects, nil
	}
	needed := false
	for _, fn := range checked.Funcs {
		needed = needed || fn.ExplicitMemoryRuntimeV2 && len(fn.SendTypedOwnedV2) != 0
	}
	if !needed {
		return objects, nil
	}
	if target != "linux-x64" || !options.MemoryRuntimeV2 ||
		options.Runtime != buildapi.RuntimeBuiltin || codegen == nil || attest == nil {
		return nil, fmt.Errorf(
			"compiler: owned typed mailbox lacks its checked native process-root adapter",
		)
	}
	for _, object := range objects {
		for _, symbol := range object.Symbols {
			if symbol.Name == runtimeabi.MemoryRuntimeV2ProcessBindingSymbol {
				return nil, fmt.Errorf("compiler: owned typed mailbox process-root adapter already exists")
			}
		}
	}
	binding := ir.IRFunc{
		Name: runtimeabi.MemoryRuntimeV2ProcessBindingSymbol, ReturnSlots: 2,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRMemoryV2Init},
			{Kind: ir.IRJmpIfZero, Label: 0},
			{Kind: ir.IRCall, Name: "__tetra_actor_owned_fatal_v2"},
			{Kind: ir.IRConstI32}, {Kind: ir.IRConstI32}, {Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 0},
			{Kind: ir.IRMemoryV2ProcessBinding}, {Kind: ir.IRReturn},
		},
	}
	if err := VerifyFunc(binding); err != nil {
		return nil, err
	}
	object, err := codegen([]ir.IRFunc{binding}, nil)
	if err != nil {
		return nil, err
	}
	object.Target, object.Module = target, "__send_typed_owned_root_binding_v2"
	if err := attest(object); err != nil {
		return nil, err
	}
	return append(objects, object), nil
}
