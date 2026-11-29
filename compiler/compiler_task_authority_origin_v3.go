package compiler

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
)

// taskAuthorityCompilerInputV3 exists only inside the compiler package. It
// names one already checked, lowered and re-emitted build transaction. A
// caller-supplied CheckedProgram or stage-1 builder result cannot construct it
// through a linker API.
type taskAuthorityCompilerInputV3 struct {
	build         checkedBuildWorld
	lowering      *lower.ProgramResult
	memoryState   *memorypipeline.State
	plan          moduleBuildPlan
	selection     buildnative.CodegenSelection
	options       BuildOptions
	linkedObjects []linkedObject
	sourceNames   []string
}

type taskAuthorityCompilerSourceV3 struct {
	name         string
	module       string
	checked      *semantics.CheckedFunc
	moduleObject *tobj.Object
	moduleWire   []byte
	leaf         *actors.TaskOwnedSourceLeafV3
	origin       *linkcore.TaskSourceLeafOriginV3
	leafObject   *tobj.Object
}

// taskAuthorityCompilerOriginV3 is compiler-owned replay evidence. It remains
// private and unselected. The final linker binding is also only evidence until
// packages A and B join the private production creator.
type taskAuthorityCompilerOriginV3 struct {
	input         taskAuthorityCompilerInputV3
	witness       *p68CheckedSourceWitnessV3
	witnessAnchor *p68CheckedSourceWitnessV3
	sources       []taskAuthorityCompilerSourceV3
	seal          [32]byte
}

func prepareTaskAuthorityCompilerOriginV3(
	input taskAuthorityCompilerInputV3,
) (*taskAuthorityCompilerOriginV3, error) {
	if input.build.world == nil || input.build.checked == nil ||
		input.lowering == nil || input.memoryState == nil ||
		len(input.sourceNames) != 1 || input.sourceNames[0] == "" {
		return nil, fmt.Errorf("Task compiler origin: exact single source is absent")
	}
	if len(input.linkedObjects) != 0 || len(input.options.LinkObjectPaths) != 0 {
		return nil, fmt.Errorf("Task compiler origin: external source objects are not allowed")
	}
	witness, err := prepareP68CheckedSourceWitnessV3(
		input.build.world,
		input.build.checked,
		input.lowering,
		input.memoryState,
		input.plan,
		input.selection,
		input.options,
		input.linkedObjects,
	)
	if err != nil {
		return nil, err
	}
	if err := witness.verifyRetainedV3(
		input.build.world,
		input.build.checked,
		input.lowering,
		input.memoryState,
		input.plan,
		input.selection,
		input.options,
		input.linkedObjects,
	); err != nil {
		return nil, err
	}
	name := input.sourceNames[0]
	checked, err := taskAuthorityCheckedSourceV3(input.build.checked, name)
	if err != nil {
		return nil, err
	}
	module, ok := witness.modules[checked.Module]
	if !ok || module.object == nil || len(module.wire) == 0 ||
		input.plan.ObjectsByModule[checked.Module] != module.object {
		return nil, fmt.Errorf(
			"Task compiler origin: source module %q has no checked re-emission",
			checked.Module,
		)
	}
	leaf, err := actors.BuildTaskOwnedSourceLeafV3(input.build.checked, name)
	if err != nil {
		return nil, err
	}
	origin, err := linkcore.CaptureTaskSourceLeafOriginV3(
		leaf,
		input.build.checked,
	)
	if err != nil {
		return nil, err
	}
	input.sourceNames = append([]string(nil), input.sourceNames...)
	receipt := &taskAuthorityCompilerOriginV3{
		input: input, witness: witness, witnessAnchor: witness,
		sources: []taskAuthorityCompilerSourceV3{{
			name: name, module: checked.Module, checked: checked,
			moduleObject: module.object, moduleWire: bytes.Clone(module.wire),
			leaf: leaf, origin: origin, leafObject: origin.ObjectV3(),
		}},
	}
	receipt.seal, err = taskAuthorityCompilerOriginSealV3(receipt)
	if err != nil {
		return nil, err
	}
	return receipt, nil
}

func taskAuthorityCheckedSourceV3(
	checked *semantics.CheckedProgram,
	name string,
) (*semantics.CheckedFunc, error) {
	if checked == nil || name == "" {
		return nil, fmt.Errorf("Task compiler origin: checked source is absent")
	}
	var result *semantics.CheckedFunc
	for index := range checked.Funcs {
		if checked.Funcs[index].Name != name {
			continue
		}
		if result != nil {
			return nil, fmt.Errorf("Task compiler origin: source %q is duplicated", name)
		}
		result = &checked.Funcs[index]
	}
	if result == nil || result.Decl == nil {
		return nil, fmt.Errorf("Task compiler origin: checked source %q is absent", name)
	}
	return result, nil
}

func (receipt *taskAuthorityCompilerOriginV3) verifyRetainedV3(
	input taskAuthorityCompilerInputV3,
) error {
	if receipt == nil || receipt.witness == nil ||
		receipt.witness != receipt.witnessAnchor || len(receipt.sources) != 1 ||
		receipt.seal == ([32]byte{}) || input.build.world == nil ||
		input.build.checked == nil || input.lowering == nil || input.memoryState == nil {
		return fmt.Errorf("Task compiler origin: retained receipt is incomplete")
	}
	if receipt.input.build.world != input.build.world ||
		receipt.input.build.checked != input.build.checked ||
		receipt.input.lowering != input.lowering ||
		receipt.input.memoryState != input.memoryState ||
		len(receipt.input.sourceNames) != 1 || len(input.sourceNames) != 1 ||
		receipt.input.sourceNames[0] != input.sourceNames[0] ||
		len(receipt.input.linkedObjects) != len(input.linkedObjects) {
		return fmt.Errorf("Task compiler origin: retained build transaction changed")
	}
	if err := receipt.witness.verifyRetainedV3(
		receipt.input.build.world,
		receipt.input.build.checked,
		receipt.input.lowering,
		receipt.input.memoryState,
		receipt.input.plan,
		receipt.input.selection,
		receipt.input.options,
		receipt.input.linkedObjects,
	); err != nil {
		return fmt.Errorf("Task compiler origin: retained build receipt: %w", err)
	}
	if err := receipt.witness.verifyRetainedV3(
		input.build.world,
		input.build.checked,
		input.lowering,
		input.memoryState,
		input.plan,
		input.selection,
		input.options,
		input.linkedObjects,
	); err != nil {
		return err
	}
	source := &receipt.sources[0]
	checked, err := taskAuthorityCheckedSourceV3(input.build.checked, input.sourceNames[0])
	if err != nil {
		return err
	}
	module, ok := receipt.witness.modules[source.module]
	if !ok || source.name != input.sourceNames[0] || source.checked != checked ||
		source.module != checked.Module || source.moduleObject == nil ||
		module.object != source.moduleObject ||
		input.plan.ObjectsByModule[source.module] != source.moduleObject ||
		!bytes.Equal(module.wire, source.moduleWire) {
		return fmt.Errorf("Task compiler origin: checked source module identity changed")
	}
	currentModuleWire, err := tobj.MarshalObject(source.moduleObject)
	if err != nil || !bytes.Equal(currentModuleWire, source.moduleWire) {
		return fmt.Errorf("Task compiler origin: retained module object changed: %v", err)
	}
	if source.leaf == nil || source.origin == nil ||
		source.leafObject == nil || source.origin.ObjectV3() != source.leafObject {
		return fmt.Errorf("Task compiler origin: stage-1 source artifact is absent")
	}
	if err := source.origin.VerifyReplayV3(source.leaf, input.build.checked); err != nil {
		return err
	}
	seal, err := taskAuthorityCompilerOriginSealV3(receipt)
	if err != nil {
		return err
	}
	if seal != receipt.seal {
		return fmt.Errorf("Task compiler origin: retained source receipt changed")
	}
	return nil
}

func (receipt *taskAuthorityCompilerOriginV3) linkSourcesV3(
	input taskAuthorityCompilerInputV3,
) ([]*linkcore.TaskSourceLeafOriginV3, []*tobj.Object, error) {
	if err := receipt.verifyRetainedV3(input); err != nil {
		return nil, nil, err
	}
	origins := make([]*linkcore.TaskSourceLeafOriginV3, len(receipt.sources))
	objects := make([]*tobj.Object, len(receipt.sources))
	for index := range receipt.sources {
		origins[index] = receipt.sources[index].origin
		objects[index] = receipt.sources[index].leafObject
	}
	return origins, objects, nil
}

func taskAuthorityCompilerOriginSealV3(
	receipt *taskAuthorityCompilerOriginV3,
) ([32]byte, error) {
	if receipt == nil || receipt.witness == nil || len(receipt.sources) != 1 {
		return [32]byte{}, fmt.Errorf("Task compiler origin: seal input is absent")
	}
	source := receipt.sources[0]
	if source.origin == nil || source.leafObject == nil ||
		source.origin.ObjectV3() != source.leafObject {
		return [32]byte{}, fmt.Errorf("Task compiler origin: source seal input is absent")
	}
	leafWire, err := tobj.MarshalObject(source.leafObject)
	if err != nil {
		return [32]byte{}, err
	}
	wire, err := json.Marshal(struct {
		Name, Module string
		World        []byte
		Options      []byte
		ModuleWire   []byte
		LeafWire     []byte
		Entry        string
		Manifest     [32]byte
	}{
		source.name,
		source.module,
		receipt.witness.worldWire,
		receipt.witness.optionsWire,
		source.moduleWire,
		leafWire,
		source.origin.EntrySymbolV3(),
		source.origin.ManifestDigestV3(),
	})
	if err != nil {
		return [32]byte{}, fmt.Errorf("Task compiler origin: seal: %w", err)
	}
	return sha256.Sum256(wire), nil
}
