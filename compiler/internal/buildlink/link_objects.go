package buildlink

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/version"
)

type LinkedObject struct {
	Path        string
	Object      *tobj.Object
	ContentHash [32]byte
}

// InterfaceValidationOptions selects a checked compiler-internal ABI mode.
// It is passed by the compiler build boundary, never inferred from an object.
type InterfaceValidationOptions struct {
	InheritedMemoryCallABIV3 bool
}

func ReadLinkObjects(paths []string, target string) ([]LinkedObject, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	var linked []LinkedObject
	seenPaths := make(map[string]string, len(paths))
	seenSymbols := make(map[string]LinkedObject)
	for _, path := range paths {
		if path == "" {
			continue
		}
		pathKey, err := filepath.Abs(path)
		if err != nil {
			pathKey = filepath.Clean(path)
		}
		if first, exists := seenPaths[pathKey]; exists {
			return nil, fmt.Errorf("duplicate link object path: %s and %s", first, path)
		}
		seenPaths[pathKey] = path
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read link object %s: %w", path, err)
		}
		obj, err := tobj.ReadObject(path)
		if err != nil {
			return nil, fmt.Errorf("read link object %s: %w", path, err)
		}
		if obj.Target == "" {
			return nil, fmt.Errorf("link object has no target: %s", path)
		}
		if obj.Target != target {
			return nil, fmt.Errorf(
				"link object target mismatch: got=%s want=%s (%s)",
				obj.Target,
				target,
				path,
			)
		}
		if obj.Module == "" {
			return nil, fmt.Errorf("link object has no module identity: %s", path)
		}
		if obj.CompilerVersion != "" && obj.CompilerVersion != version.CompilerVersion {
			return nil, fmt.Errorf(
				"link object compiler version mismatch: got=%s want=%s (%s)",
				obj.CompilerVersion,
				version.CompilerVersion,
				path,
			)
		}
		if err := RejectTrustedRuntimeOnlyRelocations(obj, path); err != nil {
			return nil, err
		}
		current := LinkedObject{Path: path, Object: obj, ContentHash: sha256.Sum256(raw)}
		if err := ValidateLinkedObjectSymbols(current, seenSymbols); err != nil {
			return nil, err
		}
		linked = append(linked, current)
	}
	return linked, nil
}

func RejectTrustedRuntimeOnlyRelocations(obj *tobj.Object, path string) error {
	if obj == nil {
		return nil
	}
	for _, reloc := range obj.Relocs {
		if reloc.Kind == tobj.RelocImportCallRel32 {
			return fmt.Errorf(
				"link object dynamic import relocations are trusted-runtime-only: %s",
				path,
			)
		}
	}
	return nil
}

func ValidateLinkedObjectSymbols(current LinkedObject, seen map[string]LinkedObject) error {
	if current.Object == nil {
		return nil
	}
	local := make(map[string]struct{}, len(current.Object.Symbols))
	for _, sym := range current.Object.Symbols {
		if sym.Name == "" {
			return fmt.Errorf("link object has empty symbol name: %s", current.Path)
		}
		if _, exists := local[sym.Name]; exists {
			return fmt.Errorf("duplicate symbol '%s' inside link object %s", sym.Name, current.Path)
		}
		local[sym.Name] = struct{}{}
		if first, exists := seen[sym.Name]; exists {
			return fmt.Errorf(
				"duplicate symbol '%s' in link objects: %s and %s",
				sym.Name,
				first.Path,
				current.Path,
			)
		}
		seen[sym.Name] = current
	}
	return nil
}

func ValidateInterfaceImplementationProviders(
	world *module.World,
	checked *semantics.CheckedProgram,
	linked []LinkedObject,
) error {
	return ValidateInterfaceImplementationProvidersWithOptions(
		world, checked, linked, InterfaceValidationOptions{},
	)
}

func ValidateInterfaceImplementationProvidersWithOptions(
	world *module.World,
	checked *semantics.CheckedProgram,
	linked []LinkedObject,
	opt InterfaceValidationOptions,
) error {
	modules := SortedInterfaceModules(world)
	if len(modules) == 0 {
		return nil
	}
	providers := make(map[string]LinkedObject, len(modules))
	interfaceSet := make(map[string]struct{}, len(modules))
	for _, moduleName := range modules {
		interfaceSet[moduleName] = struct{}{}
	}
	for _, linked := range linked {
		obj := linked.Object
		if obj == nil {
			continue
		}
		if _, ok := interfaceSet[obj.Module]; !ok {
			continue
		}
		if first, exists := providers[obj.Module]; exists {
			return fmt.Errorf(
				"duplicate implementation object for interface module '%s': %s and %s",
				obj.Module,
				first.Path,
				linked.Path,
			)
		}
		if obj.PublicAPIHash == "" {
			return fmt.Errorf(
				"implementation object for interface module '%s' has no public API hash: %s",
				obj.Module,
				linked.Path,
			)
		}
		want := world.InterfaceHashes[obj.Module]
		if want == "" {
			return fmt.Errorf("missing interface hash for module '%s'", obj.Module)
		}
		if obj.PublicAPIHash != want {
			return fmt.Errorf(
				"public API hash mismatch for interface module '%s': object %s, interface %s (%s)",
				obj.Module,
				obj.PublicAPIHash,
				want,
				linked.Path,
			)
		}
		if err := ValidateInterfaceImplementationSymbolsWithOptions(
			world,
			checked,
			obj.Module,
			obj,
			linked.Path,
			opt,
		); err != nil {
			return err
		}
		providers[obj.Module] = linked
	}
	for _, moduleName := range modules {
		if _, ok := providers[moduleName]; !ok {
			return fmt.Errorf(
				("missing implementation object for interface module '%s'; pass --" +
					"link-object with a matching TOBJ"),
				moduleName,
			)
		}
	}
	return nil
}

func ValidateInterfaceImplementationSymbols(
	world *module.World,
	checked *semantics.CheckedProgram,
	moduleName string,
	obj *tobj.Object,
	path string,
) error {
	return ValidateInterfaceImplementationSymbolsWithOptions(
		world, checked, moduleName, obj, path, InterfaceValidationOptions{},
	)
}

func ValidateInterfaceImplementationSymbolsWithOptions(
	world *module.World,
	checked *semantics.CheckedProgram,
	moduleName string,
	obj *tobj.Object,
	path string,
	opt InterfaceValidationOptions,
) error {
	symbols := make(map[string]tobj.Symbol, len(obj.Symbols))
	for _, sym := range obj.Symbols {
		symbols[sym.Name] = sym
	}
	for _, name := range UnsupportedInterfaceModuleGenericSymbols(world, moduleName) {
		return fmt.Errorf(
			("implementation object for interface module '%s' cannot satisfy " +
				"generic export '%s'; precompiled link objects require monomorphic " +
				"exported functions (%s)"),
			moduleName,
			name,
			path,
		)
	}
	for _, name := range ExpectedInterfaceModuleSymbols(world, moduleName) {
		sym, ok := symbols[name]
		if !ok {
			return fmt.Errorf(
				"implementation object for interface module '%s' missing exported symbol '%s' (%s)",
				moduleName,
				name,
				path,
			)
		}
		if !sym.HasSignature {
			return fmt.Errorf(
				"implementation object for interface module '%s' symbol '%s' missing signature metadata (%s)",
				moduleName,
				name,
				path,
			)
		}
		if checked == nil || checked.FuncSigs == nil {
			continue
		}
		want, ok := checked.FuncSigs[name]
		if !ok {
			continue
		}
		wantParamSlots := want.ParamSlots
		wantReturnSlots := want.ReturnSlots
		var wantCallABI *callABIExpectation
		if obj != nil && obj.Target == "linux-x64" {
			if opt.InheritedMemoryCallABIV3 && hasMemoryEffect(want) {
				if err := physicalabi.ValidateInheritedMemoryValueSignatureV3(
					name, want, checked.Types,
				); err != nil {
					return fmt.Errorf("interface %w", err)
				}
				abi, err := physicalabi.DeriveLinuxX64CheckedFunctionV3(
					name, want, checked.Types, checked.ReleaseDescriptors,
					physicalabi.LinuxX64TetraFunctionV3,
				)
				if err != nil {
					return fmt.Errorf("interface function '%s' physical ABI v3: %w", name, err)
				}
				wantParamSlots = abi.PhysicalParamSlots
				wantReturnSlots = abi.ResultSlotCount
				wantCallABI = &callABIExpectation{digest: abi.Digest}
			} else {
				abi, err := physicalabi.DeriveLinuxX64FunctionWithReleaseDescriptors(
					name,
					want,
					checked.Types,
					checked.ReleaseDescriptors,
				)
				if err != nil {
					return fmt.Errorf("interface function '%s' physical ABI: %w", name, err)
				}
				if abi != nil {
					wantParamSlots = abi.PhysicalParamSlots
					wantReturnSlots = abi.ResultSlotCount
					wantCallABI = &callABIExpectation{digest: abi.Digest}
				}
			}
		}
		if sym.ParamSlots != wantParamSlots || sym.ReturnSlots != wantReturnSlots {
			return fmt.Errorf(
				("implementation object for interface module '%s' symbol '%s' " +
					"signature mismatch: params=%d want=%d returns=%d want=%d (%s)"),
				moduleName,
				name,
				sym.ParamSlots,
				wantParamSlots,
				sym.ReturnSlots,
				wantReturnSlots,
				path,
			)
		}
		if err := validateInterfaceSymbolContractDigest(
			moduleName,
			name,
			want,
			sym,
			obj,
			path,
		); err != nil {
			return err
		}
		if err := validateInterfaceSymbolCallABIDigest(
			moduleName,
			name,
			wantCallABI,
			sym,
			obj,
			path,
		); err != nil {
			return err
		}
	}
	return nil
}

func hasMemoryEffect(sig semantics.FuncSig) bool {
	for _, effect := range sig.Effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

type callABIExpectation struct {
	digest string
}

func validateInterfaceSymbolCallABIDigest(
	moduleName string,
	name string,
	want *callABIExpectation,
	sym tobj.Symbol,
	obj *tobj.Object,
	path string,
) error {
	if want == nil {
		if sym.HasCallABIDigest {
			return fmt.Errorf(
				("implementation object for interface module '%s' symbol '%s' has " +
					"unexpected call ABI digest (%s)"),
				moduleName,
				name,
				path,
			)
		}
		return nil
	}
	if obj != nil && obj.WireVersion() < tobj.CurrentObjectVersion() {
		return fmt.Errorf(
			("implementation object for interface module '%s' symbol '%s' has " +
				"owner-token ABI but previous-version object has no call ABI digest (%s)"),
			moduleName,
			name,
			path,
		)
	}
	if !sym.HasCallABIDigest {
		return fmt.Errorf(
			("implementation object for interface module '%s' symbol '%s' " +
				"missing call ABI digest (%s)"),
			moduleName,
			name,
			path,
		)
	}
	wantBytes, err := tobj.ParseContractDigest(want.digest)
	if err != nil {
		return fmt.Errorf("interface function '%s' call ABI digest invalid: %w", name, err)
	}
	if sym.CallABIDigest != wantBytes {
		return fmt.Errorf(
			("implementation object for interface module '%s' symbol '%s' call ABI " +
				"digest mismatch: object %s, interface %s (%s)"),
			moduleName,
			name,
			sym.CallABIDigestString(),
			want.digest,
			path,
		)
	}
	return nil
}

func validateInterfaceSymbolContractDigest(
	moduleName string,
	name string,
	want semantics.FuncSig,
	sym tobj.Symbol,
	obj *tobj.Object,
	path string,
) error {
	if !interfaceFuncSigHasNontrivialContract(want) {
		return nil
	}
	if obj != nil && obj.WireVersion() < tobj.CurrentObjectVersion() {
		return fmt.Errorf(
			("implementation object for interface module '%s' symbol '%s' has " +
				"nontrivial contract but previous-version object has no contract digest (%s)"),
			moduleName,
			name,
			path,
		)
	}
	if !sym.HasContractDigest {
		return fmt.Errorf(
			"implementation object for interface module '%s' symbol '%s' missing contract digest (%s)",
			moduleName,
			name,
			path,
		)
	}
	wantDigest, err := semantics.FunctionContractDigest(name, want)
	if err != nil {
		return fmt.Errorf(
			"interface function '%s' contract digest unavailable: %w",
			name,
			err,
		)
	}
	wantBytes, err := tobj.ParseContractDigest(wantDigest)
	if err != nil {
		return fmt.Errorf(
			"interface function '%s' contract digest invalid: %w",
			name,
			err,
		)
	}
	if sym.ContractDigest != wantBytes {
		return fmt.Errorf(
			("implementation object for interface module '%s' symbol '%s' " +
				"contract digest mismatch: object %s, interface %s (%s)"),
			moduleName,
			name,
			sym.ContractDigestString(),
			wantDigest,
			path,
		)
	}
	return nil
}

func interfaceFuncSigHasNontrivialContract(sig semantics.FuncSig) bool {
	if sig.Async || sig.ThrowsType != "" || len(sig.Effects) > 0 ||
		sig.TouchesMutableGlobals || sig.HasNoAlloc || sig.HasNoBlock ||
		sig.HasRealtime || sig.HasBudget {
		return true
	}
	if sig.ReturnOwnership != "" || sig.ReturnFunctionType ||
		sig.ReturnFunctionSymbol != "" || sig.ReturnFunctionParamName != "" ||
		len(sig.ReturnFunctionParams) > 0 ||
		len(sig.ReturnFunctionParamOwnership) > 0 ||
		sig.ReturnFunctionReturn != "" ||
		sig.ReturnFunctionReturnOwnership != "" ||
		sig.ReturnFunctionThrows != "" ||
		len(sig.ReturnFunctionEffects) > 0 ||
		len(sig.ReturnFunctionCaptures) > 0 ||
		sig.ReturnFunctionTouchesMutableGlobals ||
		sig.ReturnFunctionEscapeKind != "" ||
		sig.ReturnFunctionHandleValue ||
		len(sig.ReturnFunctionFields) > 0 ||
		len(sig.ReturnEnumPayloadFunctions) > 0 ||
		len(sig.ReturnEnumPayloadFields) > 0 {
		return true
	}
	if sig.ReturnRegionParam != semantics.SummaryParamNone ||
		len(sig.ReturnRegionSummary) > 0 ||
		sig.ReturnResourceParam != semantics.SummaryParamNone ||
		sig.ReturnResourcePath != "" ||
		len(sig.ReturnResourceSummary) > 0 ||
		len(sig.ReturnOwnerSummary) > 0 ||
		len(sig.ThrowResourceSummary) > 0 {
		return true
	}
	for _, ownership := range sig.ParamOwnership {
		if strings.TrimSpace(ownership) != "" {
			return true
		}
	}
	for _, hasFunctionType := range sig.ParamFunctionTypes {
		if hasFunctionType {
			return true
		}
	}
	if hasNestedCallableMetadata(sig.ParamFunctionParams) ||
		hasNestedCallableMetadata(sig.ParamFunctionOwnership) ||
		hasFlatCallableMetadata(sig.ParamFunctionReturns) ||
		hasFlatCallableMetadata(sig.ParamFunctionReturnOwnership) ||
		hasFlatCallableMetadata(sig.ParamFunctionThrows) ||
		hasNestedCallableMetadata(sig.ParamFunctionEffects) {
		return true
	}
	if !interfaceTrivialScalarType(sig.ReturnType) {
		return true
	}
	for _, typ := range sig.ParamTypes {
		if !interfaceTrivialScalarType(typ) {
			return true
		}
	}
	return false
}

func hasNestedCallableMetadata(values [][]string) bool {
	for _, row := range values {
		for _, value := range row {
			if strings.TrimSpace(value) != "" {
				return true
			}
		}
	}
	return false
}

func hasFlatCallableMetadata(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func interfaceTrivialScalarType(typeName string) bool {
	switch strings.TrimSpace(typeName) {
	case "", "i32", "u8", "bool":
		return true
	default:
		return false
	}
}

func UnsupportedInterfaceModuleGenericSymbols(world *module.World, moduleName string) []string {
	if world == nil || world.ByModule == nil {
		return nil
	}
	file := world.ByModule[moduleName]
	if file == nil {
		return nil
	}
	var symbols []string
	for _, fn := range file.Funcs {
		if fn == nil || fn.Synthetic || len(fn.TypeParams) == 0 {
			continue
		}
		name := fn.Name
		if fn.ExtensionOf == "" {
			name = QualifyObjectSymbol(moduleName, fn.Name)
		}
		symbols = append(symbols, name)
	}
	sort.Strings(symbols)
	return symbols
}

func ExpectedInterfaceModuleSymbols(world *module.World, moduleName string) []string {
	if world == nil || world.ByModule == nil {
		return nil
	}
	file := world.ByModule[moduleName]
	if file == nil {
		return nil
	}
	var symbols []string
	for _, fn := range file.Funcs {
		if fn == nil || fn.Synthetic || len(fn.TypeParams) > 0 {
			continue
		}
		name := fn.Name
		if fn.ExtensionOf == "" {
			name = QualifyObjectSymbol(moduleName, fn.Name)
		}
		symbols = append(symbols, name)
	}
	sort.Strings(symbols)
	return symbols
}

func QualifyObjectSymbol(moduleName, name string) string {
	if moduleName == "" || strings.HasPrefix(name, moduleName+".") {
		return name
	}
	return moduleName + "." + name
}

func SortedInterfaceModules(world *module.World) []string {
	if world == nil || len(world.InterfaceModules) == 0 {
		return nil
	}
	modules := make([]string, 0, len(world.InterfaceModules))
	for moduleName := range world.InterfaceModules {
		modules = append(modules, moduleName)
	}
	sort.Strings(modules)
	return modules
}
