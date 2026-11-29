package compiler

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/internal/strictjson"
)

// compilerAsyncAuthorityInputV3 is private compiler input. The caller must
// supply the concrete P1 source and lifecycle certificates for the same
// checked world and PLIR transaction.
type compilerAsyncAuthorityInputV3 struct {
	build     checkedBuildWorld
	program   *plir.Program
	source    semantics.AsyncNativeAdmissionCertificateV3
	lifecycle plir.AsyncNativeLifecycleCertificateV3
}

type compilerAsyncAuthoritySourceV3 struct {
	name       string
	checked    *semantics.CheckedFunc
	leaf       *actors.AsyncSourceLeafV3
	origin     *linkcore.AsyncSourceOriginV3
	leafObject *tobj.Object
}

// compilerAsyncAuthorityOriginV3 is the private checked-source origin for P3.
// It remains unselected. The public linkcore capture cannot manufacture this
// compiler receipt.
type compilerAsyncAuthorityOriginV3 struct {
	input  compilerAsyncAuthorityInputV3
	source compilerAsyncAuthoritySourceV3
	seal   [32]byte
}

func prepareCompilerAsyncAuthorityOriginV3(
	input compilerAsyncAuthorityInputV3,
) (*compilerAsyncAuthorityOriginV3, error) {
	if input.build.world == nil || input.build.checked == nil || input.program == nil {
		return nil, fmt.Errorf("compiler async authority v3: checked transaction is absent")
	}
	if err := semantics.ValidateAsyncNativeAdmissionCertificateV3(
		input.build.checked,
		input.source,
	); err != nil {
		return nil, fmt.Errorf("compiler async authority v3: P1 source: %w", err)
	}
	if err := plir.ValidateAsyncNativeLifecycleCertificateV3(
		input.build.checked,
		input.program,
		input.source,
		input.lifecycle,
	); err != nil {
		return nil, fmt.Errorf("compiler async authority v3: P1 lifecycle: %w", err)
	}
	if input.source.FunctionID != input.lifecycle.FunctionID {
		return nil, fmt.Errorf("compiler async authority v3: P1 function identity changed")
	}
	checked, err := compilerAsyncCheckedSourceV3(
		input.build.checked,
		input.lifecycle.FunctionID,
	)
	if err != nil {
		return nil, err
	}
	signature, ok := input.build.checked.FuncSigs[input.lifecycle.FunctionID]
	if !ok || !signature.Async || signature.ReturnType != "Int" ||
		signature.ThrowsType != "" {
		return nil, fmt.Errorf(
			"compiler async authority v3: source is not the P3 scalar Int subset",
		)
	}
	leaf, err := actors.BuildAsyncSourceLeafV3(input.lifecycle)
	if err != nil {
		return nil, err
	}
	origin, err := linkcore.CaptureAsyncSourceOriginV3(leaf, input.lifecycle)
	if err != nil {
		return nil, err
	}
	input.source, err = cloneCompilerAsyncSourceCertificateV3(input.source)
	if err != nil {
		return nil, err
	}
	input.lifecycle, err = cloneCompilerAsyncLifecycleCertificateV3(input.lifecycle)
	if err != nil {
		return nil, err
	}
	receipt := &compilerAsyncAuthorityOriginV3{
		input: input,
		source: compilerAsyncAuthoritySourceV3{
			name:       input.lifecycle.FunctionID,
			checked:    checked,
			leaf:       leaf,
			origin:     origin,
			leafObject: origin.ObjectV3(),
		},
	}
	receipt.seal, err = compilerAsyncAuthorityOriginSealV3(receipt)
	if err != nil {
		return nil, err
	}
	return receipt, nil
}

func (receipt *compilerAsyncAuthorityOriginV3) verifyRetainedV3(
	input compilerAsyncAuthorityInputV3,
) error {
	if receipt == nil || receipt.input.build.world == nil ||
		receipt.input.build.checked == nil || receipt.input.program == nil ||
		receipt.source.leaf == nil || receipt.source.origin == nil ||
		receipt.source.leafObject == nil || receipt.seal == ([32]byte{}) {
		return fmt.Errorf("compiler async authority v3: retained receipt is incomplete")
	}
	if receipt.input.build.world != input.build.world ||
		receipt.input.build.checked != input.build.checked ||
		receipt.input.program != input.program ||
		!reflect.DeepEqual(receipt.input.source, input.source) ||
		!reflect.DeepEqual(receipt.input.lifecycle, input.lifecycle) {
		return fmt.Errorf("compiler async authority v3: retained transaction changed")
	}
	if err := semantics.ValidateAsyncNativeAdmissionCertificateV3(
		input.build.checked,
		input.source,
	); err != nil {
		return err
	}
	if err := plir.ValidateAsyncNativeLifecycleCertificateV3(
		input.build.checked,
		input.program,
		input.source,
		input.lifecycle,
	); err != nil {
		return err
	}
	checked, err := compilerAsyncCheckedSourceV3(
		input.build.checked,
		input.lifecycle.FunctionID,
	)
	if err != nil {
		return err
	}
	if receipt.source.name != input.lifecycle.FunctionID ||
		receipt.source.checked != checked ||
		receipt.source.origin.ObjectV3() != receipt.source.leafObject {
		return fmt.Errorf("compiler async authority v3: checked source identity changed")
	}
	if err := receipt.source.origin.VerifyReplayV3(
		receipt.source.leaf,
		input.lifecycle,
	); err != nil {
		return err
	}
	wire, err := tobj.MarshalObject(receipt.source.leafObject)
	if err != nil {
		return err
	}
	current, err := receipt.source.leaf.ObjectV3()
	if err != nil {
		return err
	}
	currentWire, err := tobj.MarshalObject(current)
	if err != nil || !bytes.Equal(wire, currentWire) {
		return fmt.Errorf("compiler async authority v3: retained leaf bytes changed: %v", err)
	}
	seal, err := compilerAsyncAuthorityOriginSealV3(receipt)
	if err != nil {
		return err
	}
	if seal != receipt.seal {
		return fmt.Errorf("compiler async authority v3: retained receipt changed")
	}
	return nil
}

func (receipt *compilerAsyncAuthorityOriginV3) linkSourceV3(
	input compilerAsyncAuthorityInputV3,
) (*linkcore.AsyncSourceOriginV3, *tobj.Object, error) {
	if err := receipt.verifyRetainedV3(input); err != nil {
		return nil, nil, err
	}
	return receipt.source.origin, receipt.source.leafObject, nil
}

func compilerAsyncCheckedSourceV3(
	checked *semantics.CheckedProgram,
	name string,
) (*semantics.CheckedFunc, error) {
	if checked == nil || name == "" {
		return nil, fmt.Errorf("compiler async authority v3: checked source is absent")
	}
	var result *semantics.CheckedFunc
	for index := range checked.Funcs {
		if checked.Funcs[index].Name != name {
			continue
		}
		if result != nil {
			return nil, fmt.Errorf(
				"compiler async authority v3: source %q is duplicated",
				name,
			)
		}
		result = &checked.Funcs[index]
	}
	if result == nil || result.Decl == nil || !result.Async {
		return nil, fmt.Errorf(
			"compiler async authority v3: checked async source %q is absent",
			name,
		)
	}
	return result, nil
}

func compilerAsyncAuthorityOriginSealV3(
	receipt *compilerAsyncAuthorityOriginV3,
) ([32]byte, error) {
	if receipt == nil || receipt.source.checked == nil ||
		receipt.source.origin == nil || receipt.source.leafObject == nil {
		return [32]byte{}, fmt.Errorf("compiler async authority v3: seal input is absent")
	}
	sourceWire, err := json.Marshal(receipt.input.source)
	if err != nil {
		return [32]byte{}, err
	}
	lifecycleWire, err := json.Marshal(receipt.input.lifecycle)
	if err != nil {
		return [32]byte{}, err
	}
	programWire, err := json.Marshal(receipt.input.program)
	if err != nil {
		return [32]byte{}, err
	}
	checkedWire, err := json.Marshal(receipt.source.checked.Decl)
	if err != nil {
		return [32]byte{}, err
	}
	leafWire, err := tobj.MarshalObject(receipt.source.leafObject)
	if err != nil {
		return [32]byte{}, err
	}
	wire, err := json.Marshal(struct {
		Name      string
		Source    [32]byte
		Lifecycle [32]byte
		Program   [32]byte
		Checked   [32]byte
		Leaf      [32]byte
		Entry     string
		Manifest  [32]byte
	}{
		receipt.source.name,
		sha256.Sum256(sourceWire),
		sha256.Sum256(lifecycleWire),
		sha256.Sum256(programWire),
		sha256.Sum256(checkedWire),
		sha256.Sum256(leafWire),
		receipt.source.origin.EntrySymbolV3(),
		receipt.source.origin.ManifestDigestV3(),
	})
	if err != nil {
		return [32]byte{}, fmt.Errorf("compiler async authority v3: seal: %w", err)
	}
	return sha256.Sum256(wire), nil
}

func cloneCompilerAsyncSourceCertificateV3(
	value semantics.AsyncNativeAdmissionCertificateV3,
) (semantics.AsyncNativeAdmissionCertificateV3, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return semantics.AsyncNativeAdmissionCertificateV3{}, err
	}
	var clone semantics.AsyncNativeAdmissionCertificateV3
	if err := strictjson.Decode(raw, &clone, strictjson.DefaultLimits()); err != nil {
		return semantics.AsyncNativeAdmissionCertificateV3{}, err
	}
	return clone, nil
}

func cloneCompilerAsyncLifecycleCertificateV3(
	value plir.AsyncNativeLifecycleCertificateV3,
) (plir.AsyncNativeLifecycleCertificateV3, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return plir.AsyncNativeLifecycleCertificateV3{}, err
	}
	var clone plir.AsyncNativeLifecycleCertificateV3
	if err := strictjson.Decode(raw, &clone, strictjson.DefaultLimits()); err != nil {
		return plir.AsyncNativeLifecycleCertificateV3{}, err
	}
	return clone, nil
}
