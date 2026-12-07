package semantics

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/runtimeabi"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

func TestSurfaceTextIntrinsicSignaturesCarryAuthenticatedCertificatesV1(t *testing.T) {
	path := filepath.Join("../../..", "packages/tetra-surface/lib/core/widgets/text_editor.tetra")
	world, err := module.LoadWorld(path)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	checked, err := CheckWorldOpt(world, CheckOptions{ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}

	for _, name := range runtimeabi.SurfaceTextIntrinsicFunctionNamesV1() {
		sig, ok := checked.FuncSigs[name]
		if !ok || sig.SurfaceTextIntrinsicV1 == nil {
			t.Fatalf("%s is missing its Surface Text certificate", name)
		}
		if err := runtimeabi.ValidateSurfaceTextIntrinsicCertificateV1(
			*sig.SurfaceTextIntrinsicV1,
		); err != nil {
			t.Fatalf("%s certificate: %v", name, err)
		}
		contract, err := ProjectFunctionContractV1(name, sig)
		if err != nil {
			t.Fatalf("project %s: %v", name, err)
		}
		if contract.SurfaceTextIntrinsicV1 == nil ||
			contract.SurfaceTextIntrinsicV1.Digest != sig.SurfaceTextIntrinsicV1.Digest {
			t.Fatalf("%s function contract lost its certificate", name)
		}
		if err := ValidateFunctionContractV1(contract); err != nil {
			t.Fatalf("validate %s contract: %v", name, err)
		}
	}
}

func TestSurfaceTextIntrinsicCertificateIsRequiredByFunctionContractDigestV1(t *testing.T) {
	path := filepath.Join("../../..", "packages/tetra-surface/lib/core/widgets/text_editor.tetra")
	world, err := module.LoadWorld(path)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(world, CheckOptions{ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	name := runtimeabi.SurfaceTextIntrinsicModuleV1 + ".open"
	sig := checked.FuncSigs[name]
	withCertificate, err := ProjectFunctionContractV1(name, sig)
	if err != nil {
		t.Fatal(err)
	}
	without := semanticsmodel.CloneFuncSig(sig)
	without.SurfaceTextIntrinsicV1 = nil
	withoutCertificate, err := ProjectFunctionContractV1(name, without)
	if err != nil {
		t.Fatal(err)
	}
	if withCertificate.Digest == withoutCertificate.Digest {
		t.Fatal("function contract digest did not authenticate the certificate")
	}

	tampered := semanticsmodel.CloneFuncSig(sig)
	tampered.SurfaceTextIntrinsicV1.Digest = "sha256:bad"
	if err := semanticsmodel.ValidateFuncSigContract(name, tampered, checked.Types); err == nil {
		t.Fatal("tampered Surface Text certificate was accepted")
	}
}
