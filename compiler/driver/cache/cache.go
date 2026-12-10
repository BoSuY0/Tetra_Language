package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/codegenvariant"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/driver/entryledger/capture"
	"tetra_language/compiler/driver/version"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

const compilerCacheABIVersion = ("linux-x64-memory-runtime-abi-v10-actor-ref-v2-" +
	tobj.MemoryPlanSchemaV2 + "-" + tobj.MemoryLoweringSchemaV2 + "-" +
	tobj.ObjectFormatIdentityV9 + "-" + tobj.ObjectRequirementProfileSchemaV1 + "-" +
	tobj.ObjectContractRegistrySchemaDigestV1 + "-" +
	tobj.StructuredScopeObjectDigestV1 + "-" +
	callabi.LinuxX64CallABISchemaV3 + "-" + callabi.MemoryCallABIContractDigestV3 + "-" +
	callabi.PrivacyCallABIContractDigestV1 + "-" +
	semantics.FunctionContractSchemaV4 + "-tobj-v9-codegen-variant-emitted-isa-native-ssa-homes")

// CodegenCacheVariant is a validated discriminator for machine-code inputs
// that are not represented by source, target, build tag, or object contracts.
// The zero value is invalid so target-specific consumers must opt in.
type CodegenCacheVariant struct {
	discriminator string
}

func NewCodegenCacheVariant(discriminator string) (CodegenCacheVariant, error) {
	if discriminator == "" || strings.TrimSpace(discriminator) != discriminator {
		return CodegenCacheVariant{}, fmt.Errorf(
			"codegen cache variant: discriminator must be non-empty and canonical",
		)
	}
	if strings.ContainsRune(discriminator, '\x00') {
		return CodegenCacheVariant{}, fmt.Errorf(
			"codegen cache variant: discriminator contains NUL",
		)
	}
	if len(discriminator) > 1024 {
		return CodegenCacheVariant{}, fmt.Errorf(
			"codegen cache variant: discriminator exceeds 1024 bytes",
		)
	}
	return CodegenCacheVariant{discriminator: discriminator}, nil
}

func (variant CodegenCacheVariant) Discriminator() string {
	return variant.discriminator
}

func (variant CodegenCacheVariant) validate() error {
	validated, err := NewCodegenCacheVariant(variant.discriminator)
	if err != nil {
		return err
	}
	if validated != variant {
		return fmt.Errorf("codegen cache variant: non-canonical value")
	}
	return nil
}

func cacheDir(root, target string) (string, error) {
	image, imageSet := os.LookupEnv("TETRA_VERIFY_IMAGE_ROOT")
	scratch, scratchSet := os.LookupEnv("TETRA_VERIFY_CACHE_ROOT")
	if !imageSet && !scratchSet {
		return filepath.Join(root, ".tetra_cache", target), nil
	}
	if !imageSet || !scratchSet || image == "" || scratch == "" {
		return "", fmt.Errorf("verify cache redirect requires both roots")
	}
	for _, path := range []string{image, scratch} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return "", fmt.Errorf("verify cache redirect root is not an absolute clean path")
		}
		resolved, err := filepath.EvalSymlinks(path)
		info, statErr := os.Stat(path)
		if err != nil || statErr != nil || resolved != path || !info.IsDir() {
			return "", fmt.Errorf("verify cache redirect root is not a real directory: %s", path)
		}
	}
	inside, err := filepath.Rel(image, scratch)
	if err != nil || !strings.HasPrefix(inside, ".cache"+string(filepath.Separator)) {
		return "", fmt.Errorf("verify cache scratch root is outside image scratch")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		rel, relErr := filepath.Rel(image, absolute)
		if relErr == nil && (rel == ".." ||
			strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return filepath.Join(root, ".tetra_cache", target), nil
		}
		return "", fmt.Errorf("verify cache source root is unavailable: %w", err)
	}
	rel, err := filepath.Rel(image, resolved)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join(root, ".tetra_cache", target), nil
	}
	// The image's .cache tree is its writable scratch, so a source root there (a
	// test's temporary project) keeps its own cache directory.
	if rel == ".cache" || strings.HasPrefix(rel, ".cache"+string(filepath.Separator)) {
		return filepath.Join(root, ".tetra_cache", target), nil
	}
	return filepath.Join(scratch, rel, ".tetra_cache", target), nil
}

func cacheKey(
	module, target, buildTag string,
	srcHash, depSigHash [32]byte,
	requirementProfile tobj.ObjectRequirementProfileV1,
) (string, error) {
	identity, err := currentRuntimeTrustCacheIdentityV1(target)
	if err != nil {
		return "", err
	}
	return cacheKeyWithRuntimeTrustIdentityV1(
		module,
		target,
		buildTag,
		srcHash,
		depSigHash,
		requirementProfile,
		identity,
	)
}

func cacheKeyForCodegenVariant(
	module, target, buildTag string,
	srcHash, depSigHash [32]byte,
	variant CodegenCacheVariant,
	requirementProfiles ...tobj.ObjectRequirementProfileV1,
) (string, error) {
	if err := variant.validate(); err != nil {
		return "", err
	}
	requirementProfile, err := codegenRequirementProfile(
		target,
		requirementProfiles,
	)
	if err != nil {
		return "", err
	}
	identity, err := currentRuntimeTrustCacheIdentityV1(target)
	if err != nil {
		return "", err
	}
	return cacheKeyWithVariantAndRuntimeTrustIdentityV1(
		module,
		target,
		buildTag,
		srcHash,
		depSigHash,
		requirementProfile,
		variant.discriminator,
		identity,
	)
}

func cacheKeyWithRuntimeTrustIdentityV1(
	module, target, buildTag string,
	srcHash, depSigHash [32]byte,
	requirementProfile tobj.ObjectRequirementProfileV1,
	identity runtimeTrustCacheIdentityV1,
) (string, error) {
	return cacheKeyWithVariantAndRuntimeTrustIdentityV1(
		module,
		target,
		buildTag,
		srcHash,
		depSigHash,
		requirementProfile,
		"",
		identity,
	)
}

func cacheKeyWithVariantAndRuntimeTrustIdentityV1(
	module, target, buildTag string,
	srcHash, depSigHash [32]byte,
	requirementProfile tobj.ObjectRequirementProfileV1,
	codegenVariant string,
	identity runtimeTrustCacheIdentityV1,
) (string, error) {
	tableBytes, err := tobj.ObjectContractTableBytesV1(requirementProfile)
	if err != nil {
		return "", fmt.Errorf("cache object contract table: %w", err)
	}
	if requirementProfile.Target != target {
		return "", fmt.Errorf(
			"cache object contract target %q does not match %q",
			requirementProfile.Target,
			target,
		)
	}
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
		return "", fmt.Errorf("compiler cache identity: %w", err)
	}
	h.Write([]byte("compiler-executable-sha256-v1"))
	h.Write([]byte{0})
	h.Write([]byte(compilerDigest))
	h.Write([]byte{0})
	if codegenVariant != "" {
		h.Write([]byte("codegen-cache-variant-v1"))
		h.Write([]byte{0})
		h.Write([]byte(codegenVariant))
		h.Write([]byte{0})
	}
	h.Write(srcHash[:])
	h.Write(depSigHash[:])
	h.Write(tableBytes)
	identityBytes, err := runtimeTrustCacheIdentityBytesV1(identity)
	if err != nil {
		return "", err
	}
	h.Write(identityBytes)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cachePath(
	root, target, buildTag, module string,
	srcHash, depSigHash [32]byte,
	requirementProfile tobj.ObjectRequirementProfileV1,
) (string, error) {
	modPath := moduleToCachePath(module)
	key, err := cacheKey(
		module,
		target,
		buildTag,
		srcHash,
		depSigHash,
		requirementProfile,
	)
	if err != nil {
		return "", err
	}
	dir, err := cacheDir(root, target)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, modPath, key+".tobj"), nil
}

func cachePathForCodegenVariant(
	root, target, buildTag, module string,
	srcHash, depSigHash [32]byte,
	variant CodegenCacheVariant,
	requirementProfiles ...tobj.ObjectRequirementProfileV1,
) (string, error) {
	key, err := cacheKeyForCodegenVariant(
		module,
		target,
		buildTag,
		srcHash,
		depSigHash,
		variant,
		requirementProfiles...,
	)
	if err != nil {
		return "", err
	}
	dir, err := cacheDir(root, target)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, moduleToCachePath(module), key+".tobj"), nil
}

func moduleToCachePath(module string) string {
	if module == "" {
		return "_root"
	}
	return filepath.FromSlash(strings.ReplaceAll(module, ".", "/"))
}

func LoadCachedObject(
	root, target, buildTag, module string,
	srcHash, depSigHash [32]byte,
	expectedMemoryPlanDigest string,
	expectedMemoryLoweringDigest string,
	expectedRequirementProfile tobj.ObjectRequirementProfileV1,
) (*tobj.Object, bool, error) {
	path, err := cachePath(
		root,
		target,
		buildTag,
		module,
		srcHash,
		depSigHash,
		expectedRequirementProfile,
	)
	if err != nil {
		return nil, false, err
	}
	return loadCachedObjectAtPath(
		path,
		target,
		module,
		srcHash,
		depSigHash,
		expectedMemoryPlanDigest,
		expectedMemoryLoweringDigest,
		expectedRequirementProfile,
		"",
		false,
	)
}

// LoadCachedObjectForCodegenVariant reads only an object produced for the
// specified codegen discriminator. A different target-feature policy is a
// cache miss even when all source and dependency inputs are equal.
func LoadCachedObjectForCodegenVariant(
	root, target, buildTag, module string,
	srcHash, depSigHash [32]byte,
	variant CodegenCacheVariant,
	expectedMemoryPlanDigest string,
	expectedMemoryLoweringDigest string,
	expectedRequirementProfiles ...tobj.ObjectRequirementProfileV1,
) (*tobj.Object, bool, error) {
	expectedRequirementProfile, err := codegenRequirementProfile(
		target,
		expectedRequirementProfiles,
	)
	if err != nil {
		return nil, false, err
	}
	path, err := cachePathForCodegenVariant(
		root,
		target,
		buildTag,
		module,
		srcHash,
		depSigHash,
		variant,
		expectedRequirementProfile,
	)
	if err != nil {
		return nil, false, err
	}
	return loadCachedObjectAtPath(
		path,
		target,
		module,
		srcHash,
		depSigHash,
		expectedMemoryPlanDigest,
		expectedMemoryLoweringDigest,
		expectedRequirementProfile,
		variant.discriminator,
		debugBuildTag(buildTag),
	)
}

func loadCachedObjectAtPath(
	path, target, module string,
	srcHash, depSigHash [32]byte,
	expectedMemoryPlanDigest string,
	expectedMemoryLoweringDigest string,
	expectedRequirementProfile tobj.ObjectRequirementProfileV1,
	expectedCodegenCacheVariant string,
	debug bool,
) (*tobj.Object, bool, error) {
	var obj *tobj.Object
	var err error
	var raw []byte
	if debug || capture.Active() {
		raw, err = os.ReadFile(path)
		if err == nil {
			capture.Read(path, raw, nil)
			obj, err = tobj.ParseObject(raw)
		} else if os.IsNotExist(err) {
			capture.Lookup(path, err)
		} else {
			capture.Read(path, nil, err)
		}
	} else {
		obj, err = tobj.ReadObject(path)
	}
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		// Cache entries can be truncated/corrupted by interrupted writes; treat
		// parse failures as misses so incremental builds can self-heal.
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return nil, false, err
		}
		_ = os.Remove(path)
		return nil, false, nil
	}
	if obj.Target != target || obj.Module != module {
		return nil, false, nil
	}
	if obj.SrcHash != srcHash || obj.WorldSigHash != depSigHash {
		return nil, false, nil
	}
	if obj.CodegenCacheVariant != expectedCodegenCacheVariant {
		_ = os.Remove(path)
		return nil, false, nil
	}
	if err := codegenvariant.ValidateIntelTargetBinding(
		obj.Target,
		obj.CodegenCacheVariant,
	); err != nil {
		_ = os.Remove(path)
		return nil, false, nil
	}
	if err := x64.ValidatePersistedEmittedISARequirement(
		obj.EmittedISARequirement,
		obj.CodegenCacheVariant,
	); err != nil {
		_ = os.Remove(path)
		return nil, false, nil
	}
	if !memoryAttestationMatches(
		obj,
		expectedMemoryPlanDigest,
		expectedMemoryLoweringDigest,
	) {
		return nil, false, nil
	}
	if !objectRequirementProfileMatches(obj, expectedRequirementProfile) {
		return nil, false, nil
	}
	if debug && !loadDebugSidecar(path, raw, obj) {
		return nil, false, nil
	}
	return obj, true, nil
}

func objectRequirementProfileMatches(
	obj *tobj.Object,
	expected tobj.ObjectRequirementProfileV1,
) bool {
	if obj == nil || obj.RequirementProfile == nil {
		return false
	}
	actualBytes, err := tobj.ObjectContractTableBytesV1(*obj.RequirementProfile)
	if err != nil {
		return false
	}
	expectedBytes, err := tobj.ObjectContractTableBytesV1(expected)
	if err != nil {
		return false
	}
	return obj.RequirementProfile.Target == expected.Target &&
		bytes.Equal(actualBytes, expectedBytes)
}

func memoryAttestationMatches(
	obj *tobj.Object,
	expectedMemoryPlanDigest string,
	expectedMemoryLoweringDigest string,
) bool {
	if obj == nil {
		return false
	}
	if obj.WireVersion() != tobj.CurrentObjectVersion() {
		return false
	}
	if obj.MemoryPlanSchema != tobj.MemoryPlanSchemaV2 ||
		obj.MemoryLoweringSchema != tobj.MemoryLoweringSchemaV2 {
		return false
	}
	if strings.TrimSpace(expectedMemoryPlanDigest) == "" ||
		obj.MemoryPlanDigest != expectedMemoryPlanDigest {
		return false
	}
	if strings.TrimSpace(obj.MemoryLoweringDigest) == "" {
		return false
	}
	if strings.TrimSpace(expectedMemoryLoweringDigest) != "" &&
		obj.MemoryLoweringDigest != expectedMemoryLoweringDigest {
		return false
	}
	return true
}

func StoreCachedObject(root, target, buildTag string, obj *tobj.Object) error {
	if obj == nil {
		return fmt.Errorf("missing object")
	}
	if obj.RequirementProfile == nil {
		return fmt.Errorf("missing object contract table")
	}
	if obj.CodegenCacheVariant != "" {
		return fmt.Errorf(
			"legacy cache store cannot store codegen cache variant %q",
			obj.CodegenCacheVariant,
		)
	}
	if err := x64.ValidatePersistedEmittedISARequirement(
		obj.EmittedISARequirement,
		obj.CodegenCacheVariant,
	); err != nil {
		return fmt.Errorf("cached object emitted ISA requirement: %w", err)
	}
	path, err := cachePath(
		root,
		target,
		buildTag,
		obj.Module,
		obj.SrcHash,
		obj.WorldSigHash,
		*obj.RequirementProfile,
	)
	if err != nil {
		return err
	}
	return storeCachedObjectAtPath(path, obj, false)
}

// StoreCachedObjectForCodegenVariant stores an object under the exact codegen
// discriminator that produced its machine bytes.
func StoreCachedObjectForCodegenVariant(
	root, target, buildTag string,
	variant CodegenCacheVariant,
	obj *tobj.Object,
) error {
	if obj == nil {
		return fmt.Errorf("missing object")
	}
	if obj.RequirementProfile == nil {
		return fmt.Errorf("missing object contract table")
	}
	if obj.Target != target {
		return fmt.Errorf(
			"cached object target %q does not match cache target %q",
			obj.Target,
			target,
		)
	}
	if obj.CodegenCacheVariant != variant.Discriminator() {
		return fmt.Errorf(
			"cached object codegen variant %q does not match cache variant %q",
			obj.CodegenCacheVariant,
			variant.Discriminator(),
		)
	}
	if err := codegenvariant.ValidateIntelTargetBinding(
		target,
		obj.CodegenCacheVariant,
	); err != nil {
		return fmt.Errorf("cached object: %w", err)
	}
	if err := x64.ValidatePersistedEmittedISARequirement(
		obj.EmittedISARequirement,
		obj.CodegenCacheVariant,
	); err != nil {
		return fmt.Errorf("cached object emitted ISA requirement: %w", err)
	}
	path, err := cachePathForCodegenVariant(
		root,
		target,
		buildTag,
		obj.Module,
		obj.SrcHash,
		obj.WorldSigHash,
		variant,
		*obj.RequirementProfile,
	)
	if err != nil {
		return err
	}
	return storeCachedObjectAtPath(path, obj, debugBuildTag(buildTag))
}

func codegenRequirementProfile(
	target string,
	profiles []tobj.ObjectRequirementProfileV1,
) (tobj.ObjectRequirementProfileV1, error) {
	if len(profiles) > 1 {
		return tobj.ObjectRequirementProfileV1{}, fmt.Errorf(
			"codegen cache variant: expected at most one object contract table",
		)
	}
	if len(profiles) == 1 {
		if profiles[0].Target != target {
			return tobj.ObjectRequirementProfileV1{}, fmt.Errorf(
				"codegen cache object contract target %q does not match %q",
				profiles[0].Target,
				target,
			)
		}
		return profiles[0], nil
	}
	return tobj.NewObjectRequirementProfileV1(target, 0)
}

func storeCachedObjectAtPath(path string, obj *tobj.Object, debug bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(dir, ".tmp-*.tobj")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tobj.WriteObject(tmpPath, obj); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if debug {
		wire, err := os.ReadFile(tmpPath)
		if err == nil {
			err = storeDebugSidecar(path, wire, obj)
		}
		if err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func WorldSigHash(checked *semantics.CheckedProgram) [32]byte {
	var sigs []string
	for name, sig := range checked.FuncSigs {
		sigs = append(sigs, formatFuncSig(name, sig))
	}
	sort.Strings(sigs)
	h := sha256.New()
	for _, sig := range sigs {
		h.Write([]byte(sig))
		h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func BuildSigMap(checked *semantics.CheckedProgram) map[string]semantics.FuncSig {
	sigMap := make(map[string]semantics.FuncSig, len(checked.FuncSigs))
	for name, sig := range checked.FuncSigs {
		sigMap[name] = sig
	}
	return sigMap
}

func ModuleDepSigHash(
	module string,
	funcs []ir.IRFunc,
	sigMap map[string]semantics.FuncSig,
) ([32]byte, error) {
	deps := make(map[string]struct{})
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRCall {
				continue
			}
			targetModule := ModuleOf(instr.Name)
			if targetModule == module {
				continue
			}
			deps[instr.Name] = struct{}{}
		}
	}

	entries := make([]string, 0, len(deps))
	for name := range deps {
		sig, ok := sigMap[name]
		if !ok {
			return [32]byte{}, fmt.Errorf("missing signature for '%s'", name)
		}
		entries = append(entries, formatFuncSig(name, sig))
	}
	sort.Strings(entries)

	h := sha256.New()
	for _, entry := range entries {
		h.Write([]byte(entry))
		h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out, nil
}

func BuildTypeSigMap(types map[string]*semantics.TypeInfo) (map[string]string, error) {
	sigs := make(map[string]string, len(types))
	state := make(map[string]int)
	var build func(name string) (string, error)
	build = func(name string) (string, error) {
		if sig, ok := sigs[name]; ok {
			return sig, nil
		}
		if state[name] == 1 {
			return "", fmt.Errorf("recursive type '%s'", name)
		}
		state[name] = 1
		info, ok := types[name]
		if !ok {
			return "", fmt.Errorf("missing type '%s'", name)
		}
		var sig string
		switch info.Kind {
		case semantics.TypeI32:
			sig = "i32"
		case semantics.TypeI64:
			sig = "i64"
		case semantics.TypeU32:
			sig = "u32"
		case semantics.TypeU8:
			sig = "u8"
		case semantics.TypeU16, semantics.TypeI8, semantics.TypeI16, semantics.TypeU64,
			semantics.TypeF32, semantics.TypeF64, semantics.TypeChar, semantics.TypeUnit:
			sig = info.Name
		case semantics.TypeBool:
			sig = "bool"
		case semantics.TypePtr:
			sig = "ptr"
		case semantics.TypeStr:
			sig = "str"
		case semantics.TypeSlice:
			elemSig, err := build(info.ElemType)
			if err != nil {
				return "", err
			}
			sig = "[]" + elemSig
		case semantics.TypeArray:
			elemSig, err := build(info.ElemType)
			if err != nil {
				return "", err
			}
			sig = fmt.Sprintf("[%d]%s", info.ArrayLen, elemSig)
		case semantics.TypeStruct, semantics.TypeUnion:
			if info.Dynamic != nil {
				encoded, err := json.Marshal(info.Dynamic)
				if err != nil {
					return "", err
				}
				sig = "dynamic:" + string(encoded)
				break
			}
			parts := make([]string, 0, len(info.Fields))
			for _, field := range info.Fields {
				fieldSig, err := build(field.TypeName)
				if err != nil {
					return "", err
				}
				part := field.Name + ":" + fieldSig
				if field.Private {
					part = "private " + part
				}
				parts = append(parts, part)
			}
			sig = "struct{" + strings.Join(parts, ",") + "}"
			if info.Kind == semantics.TypeUnion {
				sig = "union{" + strings.Join(parts, ",") + "}"
			}
			if info.Repr != "" && info.Repr != frontend.StructReprDefault {
				sig = "repr(" + info.Repr + ")" + sig
			}
		case semantics.TypeIsland:
			sig = "island"
		case semantics.TypeCap:
			sig = info.Name
		case semantics.TypeActor:
			sig = "actor"
		case semantics.TypeEnum:
			parts := make([]string, 0, len(info.EnumCases))
			for _, c := range info.EnumCases {
				parts = append(parts, c.Name+"("+strings.Join(c.PayloadTypes, ",")+")")
			}
			sig = "enum{" + strings.Join(parts, ",") + "}"
			if info.Repr != "" {
				sig = "repr(" + info.Repr + ")" + sig
			}
		case semantics.TypeOptional:
			elemSig, err := build(info.ElemType)
			if err != nil {
				return "", err
			}
			sig = "optional{" + elemSig + "}"
		case semantics.TypeOpaque:
			sig = fmt.Sprintf(
				"opaque{name=%s,slots=%d,compiler_owned=%t,affine=%t,phantom=%s,invariant=%s}",
				info.Name,
				info.SlotCount,
				info.CompilerOwned,
				info.Affine,
				strings.Join(info.PhantomArgs, ","),
				strings.Join(info.InvariantArgs, ","),
			)
		default:
			return "", fmt.Errorf("unknown type kind")
		}
		if info.DropMethod != "" {
			sig += ";drop=" + info.DropMethod
		}
		sigs[name] = sig
		state[name] = 2
		return sig, nil
	}
	for name := range types {
		if _, err := build(name); err != nil {
			return nil, err
		}
	}
	return sigs, nil
}

func DepSigHashFromDeps(
	callees []string,
	typeDeps []string,
	sigMap map[string]semantics.FuncSig,
	typeSigMap map[string]string,
) ([32]byte, error) {
	return DepSigHashFromDepsWithInterfaceHashes(
		callees,
		typeDeps,
		sigMap,
		typeSigMap,
		nil,
	)
}

func DepSigHashFromDepsWithInterfaceHashes(
	callees []string,
	typeDeps []string,
	sigMap map[string]semantics.FuncSig,
	typeSigMap map[string]string,
	interfaceHashes map[string]string,
) ([32]byte, error) {
	entries := make([]string, 0, len(callees)+len(typeDeps))
	interfaceModules := map[string]struct{}{}
	for _, name := range callees {
		sig, ok := sigMap[name]
		if !ok {
			return [32]byte{}, fmt.Errorf("missing signature for '%s'", name)
		}
		entries = append(entries, formatFuncSig(name, sig))
		if mod := ModuleOf(name); mod != "" {
			interfaceModules[mod] = struct{}{}
		}
	}
	for _, name := range typeDeps {
		sig, ok := typeSigMap[name]
		if !ok {
			return [32]byte{}, fmt.Errorf("missing type signature for '%s'", name)
		}
		entries = append(entries, formatTypeSig(name, sig))
		if mod := ModuleOf(name); mod != "" {
			interfaceModules[mod] = struct{}{}
		}
	}
	for module := range interfaceModules {
		if hash := interfaceHashes[module]; hash != "" {
			entries = append(entries, "interface:"+module+"="+hash)
		}
	}
	sort.Strings(entries)

	h := sha256.New()
	for _, entry := range entries {
		h.Write([]byte(entry))
		h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out, nil
}

func ModuleOf(fullName string) string {
	idx := strings.LastIndex(fullName, ".")
	if idx == -1 {
		return ""
	}
	return fullName[:idx]
}

func formatFuncSig(name string, sig semantics.FuncSig) string {
	contractDigest, err := semantics.FunctionContractDigest(name, sig)
	if err != nil {
		contractDigest = "invalid:" + err.Error()
	}
	logicalCallABI := "none"
	requiresMemDomain := false
	requiresPrivacyContext := false
	for _, effect := range sig.Effects {
		switch effect {
		case "mem":
			requiresMemDomain = true
		case "privacy":
			requiresPrivacyContext = true
		}
	}
	if requiresMemDomain || requiresPrivacyContext {
		logicalCallABI, err = callabi.DeriveLogicalCallABIDigestV3(
			callabi.LogicalCallABIRequestV3{
				FunctionContractDigest: contractDigest,
				RequiresMemDomain:      requiresMemDomain,
				RequiresPrivacyContext: requiresPrivacyContext,
			},
		)
		if err != nil {
			logicalCallABI = "invalid:" + err.Error()
		}
	}
	params := make([]string, len(sig.ParamTypes))
	for i, typ := range sig.ParamTypes {
		ownership := ""
		if i < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[i]
		}
		if ownership != "" {
			params[i] = ownership + " " + typ
		} else {
			params[i] = typ
		}
	}
	prefix := "func"
	if sig.Async {
		prefix = "async func"
	}
	if sig.Generic {
		prefix = "generic " + prefix
	}
	throws := ""
	if sig.ThrowsType != "" {
		throws = " throws " + sig.ThrowsType
	}
	scope := ""
	if sig.HasScopedIsland && sig.ReleaseContractLocal {
		scope = " scoped_island"
	}
	return fmt.Sprintf(
		"%s:%s(%s)->%s%s uses %s contract %s memory_call_abi %s logical_call_abi %s%s",
		prefix,
		name,
		strings.Join(params, ","),
		sig.ReturnType,
		throws,
		strings.Join(sig.Effects, ","),
		contractDigest,
		callabi.MemoryCallABIContractDigestV3,
		logicalCallABI,
		scope,
	)
}

func formatTypeSig(name, sig string) string {
	return "type:" + name + "=" + sig
}
