package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/entryledger"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/version"
)

func TestCacheKeyIncludesCompilerVersion(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	profile := cacheProfileForTest(t, "linux-x64", 0)

	got, err := cacheKey(
		"app.game", "linux-x64", "release-opt", srcHash, depHash, profile,
	)
	if err != nil {
		t.Fatal(err)
	}

	want := expectedCacheKey(
		t, "app.game", "linux-x64", "release-opt", srcHash, depHash, profile,
	)
	if got != want {
		t.Fatalf("cacheKey mismatch: got %s want %s", got, want)
	}
}

func TestCacheKeyIncludesCompilerCacheABI(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	profile := cacheProfileForTest(t, "linux-x64", 0)

	got, err := cacheKey(
		"app.game", "linux-x64", "release-opt", srcHash, depHash, profile,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := expectedCacheKeyWithCompilerCacheABI(
		t,
		"app.game",
		"linux-x64",
		"release-opt",
		srcHash,
		depHash,
		profile,
	)
	if got != want {
		t.Fatalf(
			"cacheKey mismatch without compiler cache ABI discriminator: got %s want %s",
			got,
			want,
		)
	}
}

func TestCompilerCacheABIVersionDocumentsActorRefAndMemoryCallABIV3(t *testing.T) {
	if !strings.Contains(compilerCacheABIVersion, "actor-ref-v2") {
		t.Fatalf(
			"compilerCacheABIVersion = %q, want actor-ref-v2 ABI discriminator",
			compilerCacheABIVersion,
		)
	}
	if !strings.Contains(compilerCacheABIVersion, tobj.MemoryPlanSchemaV2) ||
		!strings.Contains(compilerCacheABIVersion, tobj.MemoryLoweringSchemaV2) ||
		!strings.Contains(compilerCacheABIVersion, tobj.ObjectRequirementProfileSchemaV1) {
		t.Fatalf(
			"compilerCacheABIVersion = %q, want memory schema discriminators",
			compilerCacheABIVersion,
		)
	}
	if !strings.Contains(compilerCacheABIVersion, callabi.LinuxX64CallABISchemaV3) ||
		!strings.Contains(compilerCacheABIVersion, callabi.MemoryCallABIContractDigestV3) {
		t.Fatalf(
			"compilerCacheABIVersion = %q, want Memory CallABI v3 discriminators",
			compilerCacheABIVersion,
		)
	}
	if !strings.Contains(compilerCacheABIVersion, semantics.FunctionContractSchemaV4) {
		t.Fatalf(
			"compilerCacheABIVersion = %q, want semantic function-contract v4 discriminator",
			compilerCacheABIVersion,
		)
	}
	if !strings.Contains(compilerCacheABIVersion, "tobj-v9-codegen-variant-emitted-isa") {
		t.Fatalf(
			"compilerCacheABIVersion = %q, want TOBJ v9 emitted ISA attestation",
			compilerCacheABIVersion,
		)
	}
}

func TestCacheKeyIncludesTargetAndBuildTag(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	linuxProfile := cacheProfileForTest(t, "linux-x64", 0)
	windowsProfile := cacheProfileForTest(t, "windows-x64", 0)

	base, err := cacheKey(
		"app.game", "linux-x64", "release-opt", srcHash, depHash, linuxProfile,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := cacheKey(
		"app.game", "windows-x64", "release-opt", srcHash, depHash, windowsProfile,
	); err != nil || got == base {
		t.Fatalf("cache key did not change when target changed: %s", got)
	}
	if got, err := cacheKey(
		"app.game", "linux-x64", "debug-info", srcHash, depHash, linuxProfile,
	); err != nil || got == base {
		t.Fatalf("cache key did not change when build tag changed: %s", got)
	}
}

func TestCacheKeyIncludesExactObjectContractTable(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	baseProfile := cacheProfileForTest(t, "linux-x64", 0)
	memoryProfile := cacheProfileForTest(
		t,
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	base, err := cacheKey(
		"app.game", "linux-x64", "release-opt", srcHash, depHash, baseProfile,
	)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := cacheKey(
		"app.game", "linux-x64", "release-opt", srcHash, depHash, memoryProfile,
	)
	if err != nil {
		t.Fatal(err)
	}
	if changed == base {
		t.Fatal("cache key ignored exact TOBJ v8 object-contract table")
	}
}

func TestRuntimeObjectManifestV1CacheKeyBindsEveryTrustRootComponent(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	profile := cacheProfileForTest(t, "linux-x64", 0)
	identity, err := currentRuntimeTrustCacheIdentityV1("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	base, err := cacheKeyWithRuntimeTrustIdentityV1(
		"app.game", "linux-x64", "release-opt", srcHash, depHash, profile, identity,
	)
	if err != nil {
		t.Fatal(err)
	}
	mutations := []func(runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1{
		func(value runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1 {
			value.ManifestDigest[0] ^= 1
			return value
		},
		func(value runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1 {
			value.ProducerSetDigest[0] ^= 1
			return value
		},
		func(value runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1 {
			value.ArchitectureDigest[0] ^= 1
			return value
		},
		func(value runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1 {
			value.RegistrySchemaDigest[0] ^= 1
			return value
		},
		func(value runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1 {
			value.ObjectFormat = "TOBJ-v7"
			return value
		},
		func(value runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1 {
			value.TargetID++
			return value
		},
		func(value runtimeTrustCacheIdentityV1) runtimeTrustCacheIdentityV1 {
			value.TransformVersion++
			return value
		},
	}
	for index, mutate := range mutations {
		changed, err := cacheKeyWithRuntimeTrustIdentityV1(
			"app.game", "linux-x64", "release-opt", srcHash, depHash, profile, mutate(identity),
		)
		if err != nil {
			t.Fatalf("mutation %d: %v", index, err)
		}
		if changed == base {
			t.Fatalf("runtime trust cache component mutation %d did not change the key", index)
		}
	}
}

func TestLoadCachedObjectTreatsCorruptEntryAsMissAndRemovesIt(t *testing.T) {
	root := t.TempDir()
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	profile := cacheProfileForTest(t, "linux-x64", 0)
	path, err := cachePath(
		root, "linux-x64", "release-opt", "app.game", srcHash, depHash, profile,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir cache dir: %v", err)
	}
	if err := os.WriteFile(path, []byte("not-a-valid-tobj"), 0o644); err != nil {
		t.Fatalf("write corrupt cache entry: %v", err)
	}

	obj, hit, err := LoadCachedObject(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		"memory-plan:sha256:test",
		"",
		profile,
	)
	if err != nil {
		t.Fatalf("load corrupt cache entry: %v", err)
	}
	if hit || obj != nil {
		t.Fatalf("corrupt cache entry should be a miss, hit=%v obj=%#v", hit, obj)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt cache entry should be removed, stat err=%v", err)
	}
}

func TestLoadCachedObjectRequiresMemoryAttestation(t *testing.T) {
	root := t.TempDir()
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	profile := cacheProfileForTest(t, "linux-x64", 0)
	obj := &tobj.Object{
		Target:             "linux-x64",
		Module:             "app.game",
		SrcHash:            srcHash,
		WorldSigHash:       depHash,
		Code:               []byte{0xc3},
		RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1, Offset: 0,
		}},
	}
	if err := StoreCachedObject(root, "linux-x64", "release-opt", obj); err != nil {
		t.Fatalf("store unattested object: %v", err)
	}
	if got, hit, err := LoadCachedObject(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		"memory-plan:sha256:expected",
		"",
		profile,
	); err != nil || hit || got != nil {
		t.Fatalf("unattested object hit=%v obj=%#v err=%v, want miss", hit, got, err)
	}

	obj.MemoryPlanSchema = tobj.MemoryPlanSchemaV2
	obj.MemoryPlanDigest = "memory-plan:sha256:expected"
	obj.MemoryLoweringSchema = tobj.MemoryLoweringSchemaV2
	obj.MemoryLoweringDigest = "lowering:sha256:actual"
	if err := StoreCachedObject(root, "linux-x64", "release-opt", obj); err != nil {
		t.Fatalf("store attested object: %v", err)
	}
	if got, hit, err := LoadCachedObject(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		"memory-plan:sha256:expected",
		"lowering:sha256:mismatch",
		profile,
	); err != nil || hit || got != nil {
		t.Fatalf("mismatched lowering hit=%v obj=%#v err=%v, want miss", hit, got, err)
	}
	got, hit, err := LoadCachedObject(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		"memory-plan:sha256:expected",
		"lowering:sha256:actual",
		profile,
	)
	if err != nil || !hit || got == nil {
		t.Fatalf("attested object hit=%v obj=%#v err=%v, want hit", hit, got, err)
	}
}

func TestMemoryAttestationRejectsPreviousTOBJVersion(t *testing.T) {
	obj := &tobj.Object{
		Version:              6,
		MemoryPlanSchema:     tobj.MemoryPlanSchemaV2,
		MemoryPlanDigest:     "memory-plan:sha256:expected",
		MemoryLoweringSchema: tobj.MemoryLoweringSchemaV2,
		MemoryLoweringDigest: "lowering:sha256:expected",
	}
	if memoryAttestationMatches(
		obj,
		"memory-plan:sha256:expected",
		"lowering:sha256:expected",
	) {
		t.Fatal("previous TOBJ version was accepted as a current cache entry")
	}
}

func TestBuildTypeSigMapIncludesI64Scalar(t *testing.T) {
	got, err := BuildTypeSigMap(map[string]*semantics.TypeInfo{
		"i64": {Name: "i64", Kind: semantics.TypeI64, SlotCount: 1},
	})
	if err != nil {
		t.Fatalf("BuildTypeSigMap: %v", err)
	}
	if got["i64"] != "i64" {
		t.Fatalf("i64 type signature = %q, want i64", got["i64"])
	}
}

func expectedCacheKey(
	t *testing.T,
	module, target, buildTag string,
	srcHash, depHash [32]byte,
	profile tobj.ObjectRequirementProfileV1,
) string {
	t.Helper()
	h := sha256.New()
	h.Write([]byte(module))
	h.Write([]byte{0})
	h.Write([]byte(target))
	h.Write([]byte{0})
	h.Write([]byte(buildTag))
	h.Write([]byte{0})
	h.Write([]byte(version.CompilerVersion))
	h.Write([]byte{0})
	h.Write([]byte(compilerCacheABIVersion))
	h.Write([]byte{0})
	compilerDigest, err := entryledger.CompilerDigest()
	if err != nil {
		t.Fatal(err)
	}
	h.Write([]byte("compiler-executable-sha256-v1"))
	h.Write([]byte{0})
	h.Write([]byte(compilerDigest))
	h.Write([]byte{0})
	h.Write(srcHash[:])
	h.Write(depHash[:])
	tableBytes, err := tobj.ObjectContractTableBytesV1(profile)
	if err != nil {
		t.Fatal(err)
	}
	h.Write(tableBytes)
	identity, err := currentRuntimeTrustCacheIdentityV1(target)
	if err != nil {
		t.Fatal(err)
	}
	identityBytes, err := runtimeTrustCacheIdentityBytesV1(identity)
	if err != nil {
		t.Fatal(err)
	}
	h.Write(identityBytes)
	return hex.EncodeToString(h.Sum(nil))
}

func expectedCacheKeyWithCompilerCacheABI(
	t *testing.T,
	module, target, buildTag string,
	srcHash, depHash [32]byte,
	profile tobj.ObjectRequirementProfileV1,
) string {
	t.Helper()
	h := sha256.New()
	h.Write([]byte(module))
	h.Write([]byte{0})
	h.Write([]byte(target))
	h.Write([]byte{0})
	h.Write([]byte(buildTag))
	h.Write([]byte{0})
	h.Write([]byte(version.CompilerVersion))
	h.Write([]byte{0})
	h.Write([]byte(compilerCacheABIVersion))
	h.Write([]byte{0})
	compilerDigest, err := entryledger.CompilerDigest()
	if err != nil {
		t.Fatal(err)
	}
	h.Write([]byte("compiler-executable-sha256-v1"))
	h.Write([]byte{0})
	h.Write([]byte(compilerDigest))
	h.Write([]byte{0})
	h.Write(srcHash[:])
	h.Write(depHash[:])
	tableBytes, err := tobj.ObjectContractTableBytesV1(profile)
	if err != nil {
		t.Fatal(err)
	}
	h.Write(tableBytes)
	identity, err := currentRuntimeTrustCacheIdentityV1(target)
	if err != nil {
		t.Fatal(err)
	}
	identityBytes, err := runtimeTrustCacheIdentityBytesV1(identity)
	if err != nil {
		t.Fatal(err)
	}
	h.Write(identityBytes)
	return hex.EncodeToString(h.Sum(nil))
}

func cacheProfileForTest(
	t *testing.T,
	target string,
	requirements tobj.ObjectRequirementV1,
) tobj.ObjectRequirementProfileV1 {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(target, requirements)
	if err != nil {
		t.Fatal(err)
	}
	return profile
}
