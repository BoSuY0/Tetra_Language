package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/version"
)

func TestCacheKeyIncludesCompilerVersion(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))

	got := cacheKey("app.game", "linux-x64", "release-opt", srcHash, depHash)

	want := expectedCacheKey("app.game", "linux-x64", "release-opt", srcHash, depHash)
	if got != want {
		t.Fatalf("cacheKey mismatch: got %s want %s", got, want)
	}
}

func TestCacheKeyIncludesCompilerCacheABI(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))

	got := cacheKey("app.game", "linux-x64", "release-opt", srcHash, depHash)
	want := expectedCacheKeyWithCompilerCacheABI(
		"app.game",
		"linux-x64",
		"release-opt",
		srcHash,
		depHash,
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
	if !strings.Contains(compilerCacheABIVersion, semantics.FunctionContractSchemaV3) {
		t.Fatalf(
			"compilerCacheABIVersion = %q, want semantic function-contract v3 discriminator",
			compilerCacheABIVersion,
		)
	}
}

func TestCacheKeyIncludesTargetAndBuildTag(t *testing.T) {
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))

	base := cacheKey("app.game", "linux-x64", "release-opt", srcHash, depHash)
	if got := cacheKey("app.game", "windows-x64", "release-opt", srcHash, depHash); got == base {
		t.Fatalf("cache key did not change when target changed: %s", got)
	}
	if got := cacheKey("app.game", "linux-x64", "debug-info", srcHash, depHash); got == base {
		t.Fatalf("cache key did not change when build tag changed: %s", got)
	}
}

func TestLoadCachedObjectTreatsCorruptEntryAsMissAndRemovesIt(t *testing.T) {
	root := t.TempDir()
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	path := cachePath(root, "linux-x64", "release-opt", "app.game", srcHash, depHash)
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
	obj := &tobj.Object{
		Target:       "linux-x64",
		Module:       "app.game",
		SrcHash:      srcHash,
		WorldSigHash: depHash,
		Code:         []byte{0xc3},
		Symbols:      []tobj.Symbol{{Name: "main", Offset: 0}},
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
	module, target, buildTag string,
	srcHash, depHash [32]byte,
) string {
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
	h.Write(srcHash[:])
	h.Write(depHash[:])
	return hex.EncodeToString(h.Sum(nil))
}

func expectedCacheKeyWithCompilerCacheABI(
	module, target, buildTag string,
	srcHash, depHash [32]byte,
) string {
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
	h.Write(srcHash[:])
	h.Write(depHash[:])
	return hex.EncodeToString(h.Sum(nil))
}
