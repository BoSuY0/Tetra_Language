//go:build linux && amd64

package actorprogramrt

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
)

func composedPayloadCodeForTestV2(
	t *testing.T, providerBytes, leafBytes uint64,
) ([]byte, [3]int) {
	t.Helper()
	registry, err := buildProgramRegistryFragmentV2()
	if err != nil {
		t.Fatal(err)
	}
	provider, err := buildProviderDirectoryFragmentV2()
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := buildLeafDirectoryFragmentV2()
	if err != nil {
		t.Fatal(err)
	}
	e := &nativeEmitterV2{}
	e.mov(3, regSP)
	for _, step := range []struct {
		label     string
		codeBase  uint64
		codeBytes uint64
	}{
		{"registry", 0, 0},
		{"provider_directory", providerFixtureCodeV2, providerBytes},
		{"leaf_directory", leafFixtureCodeV2, leafBytes},
	} {
		e.imm64(regDI, directoryFixtureLocatorV2)
		e.imm64(regSI, step.codeBase)
		e.imm64(regDX, step.codeBytes)
		e.branch(step.label, 0xe8)
		e.imm32(regCX, 0)
		e.cmp(regAX, regCX)
		e.branch("failure", 0x0f, 0x85)
		e.cmp(regSP, 3)
		e.branch("failure", 0x0f, 0x85)
	}
	e.imm32(regDI, 0)
	e.branch("exit", 0xe9)
	e.label("failure")
	e.imm32(regDI, 99)
	e.label("exit")
	e.imm32(regAX, 231)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	appendPayloadFragmentV2(e, "registry", registry)
	appendPayloadFragmentV2(e, "provider_directory", provider)
	appendPayloadFragmentV2(e, "leaf_directory", leaf)
	code, err := finishOwnedPayloadChecksV2(e)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) > actorprogram.ProviderMaxOwnedCodeBytesV2 {
		t.Fatalf("composed payload Code exceeds owned bound: %d", len(code))
	}
	return code, [3]int{len(registry.code), len(provider.code), len(leaf.code)}
}

func runComposedPayloadNativeV2(
	t *testing.T, code []byte, provider, leaf directoryNativeFixtureV2, valid bool,
) {
	t.Helper()
	page := append([]byte(nil), leaf.page...)
	copy(page[352:384], provider.directory[40:72])
	rehashLocatorForTestV2(page)
	image := nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{
		{directoryFixtureLocatorV2, page},
		{leaf.registryBase, leaf.registry},
		{provider.directoryBase, provider.directory},
		{leaf.directoryBase, leaf.directory},
		{leaf.codeBase, leaf.code},
		{provider.codeBase, provider.code},
	})
	path := filepath.Join(t.TempDir(), "composed-payload")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		status = exit.ExitCode()
	}
	want := 0
	if !valid {
		want = 99
	}
	if ctx.Err() != nil || len(output) != 0 || status != want {
		t.Fatalf("composed valid=%v status=%d want=%d timeout=%v output=%q",
			valid, status, want, ctx.Err(), output)
	}
}

func TestPayloadChecksV2ComposedNativeAndBound(t *testing.T) {
	provider := providerDirectoryFixtureV2(t, 11)
	leaf := leafDirectoryFixtureV2(t, mixedProgramRegistryForTestV2(t), 0)
	code, fragments := composedPayloadCodeForTestV2(
		t, uint64(len(provider.code)), uint64(len(leaf.code)),
	)
	t.Logf("owned Code bytes=%d; registry=%d provider=%d leaf=%d",
		len(code), fragments[0], fragments[1], fragments[2])
	runComposedPayloadNativeV2(t, code, provider, leaf, true)
	t.Run("P61_corruption", func(t *testing.T) {
		f := leaf
		f.registry = append([]byte(nil), leaf.registry...)
		f.registry[128+32] ^= 1
		runComposedPayloadNativeV2(t, code, provider, f, false)
	})
	t.Run("provider_corruption", func(t *testing.T) {
		f := provider
		f.directory = append([]byte(nil), provider.directory...)
		f.directory[128+56] ^= 1
		runComposedPayloadNativeV2(t, code, f, leaf, false)
	})
	t.Run("leaf_corruption", func(t *testing.T) {
		f := leaf
		f.code = append([]byte(nil), leaf.code...)
		f.code[0] ^= 1
		runComposedPayloadNativeV2(t, code, provider, f, false)
	})
	t.Run("max_P61_and_leaf_rows", func(t *testing.T) {
		maxLeaf := leafDirectoryFixtureV2(t, programRegistryForTestV2(t, 1, 4096), 0)
		maxCode, _ := composedPayloadCodeForTestV2(
			t, uint64(len(provider.code)), uint64(len(maxLeaf.code)),
		)
		runComposedPayloadNativeV2(t, maxCode, provider, maxLeaf, true)
	})
}
