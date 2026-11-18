package buildnative

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/entryledger/capture"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/internal/strictjson"
)

const TrustedNativeRuntimeSchema = "tetra.trusted-native-runtime.v1"

const (
	maxTrustedManifestBytes      int64 = 1 << 20
	maxTrustedArtifactBytes      int64 = 256 << 20
	maxTrustedInputBytes         int64 = 16 << 20
	maxTrustedELFTextBytes             = 64 << 20
	maxTrustedELFDataBytes             = 64 << 20
	maxTrustedArchiveMemberBytes       = 64 << 20
	maxTrustedArchiveMembers           = 4096
)

type TrustedNativeBundle struct {
	Manifest TrustedNativeManifest
	Objects  []*tobj.Object
}

type TrustedNativeManifest struct {
	Schema          string                    `json:"schema"`
	ID              string                    `json:"id"`
	Target          string                    `json:"target"`
	ABI             string                    `json:"abi"`
	Artifact        TrustedNativeArtifact     `json:"artifact"`
	Boundary        TrustedNativeBoundary     `json:"boundary"`
	Symbols         []TrustedNativeSymbol     `json:"symbols"`
	InternalSymbols []string                  `json:"internal_symbols,omitempty"`
	Dependencies    []TrustedNativeDependency `json:"dependencies"`
	SBOM            TrustedNativeSBOM         `json:"sbom"`
}

type TrustedNativeArtifact struct {
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type TrustedNativeBoundary struct {
	PointerOwnership string `json:"pointer_ownership"`
	BorrowDuration   string `json:"borrow_duration"`
	Callbacks        string `json:"callbacks"`
	Thread           string `json:"thread"`
}

type TrustedNativeSymbol struct {
	Name        string `json:"name"`
	ParamSlots  int    `json:"param_slots"`
	ReturnSlots int    `json:"return_slots"`
}

type TrustedNativeDependency struct {
	Name          string                 `json:"name"`
	Version       string                 `json:"version"`
	SourcePath    string                 `json:"source_path"`
	SourceSHA256  string                 `json:"source_sha256"`
	License       string                 `json:"license"`
	LicensePath   string                 `json:"license_path"`
	LicenseSHA256 string                 `json:"license_sha256"`
	Build         TrustedNativeBuildSpec `json:"build"`
}

type TrustedNativeBuildSpec struct {
	Toolchain string   `json:"toolchain"`
	Flags     []string `json:"flags"`
}

type TrustedNativeSBOM struct {
	Format     string                       `json:"format"`
	Namespace  string                       `json:"namespace"`
	Components []TrustedNativeSBOMComponent `json:"components"`
}

type TrustedNativeSBOMComponent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	License string `json:"license"`
}

func LoadTrustedNativeBundle(manifestPath string, expectedTarget string) (*TrustedNativeBundle, error) {
	manifest, base, err := readTrustedNativeManifest(manifestPath)
	if err != nil {
		return nil, err
	}
	if err := validateTrustedNativeManifest(manifest, base, expectedTarget); err != nil {
		return nil, err
	}
	artifactPath, err := trustedManifestRelativePath(base, manifest.Artifact.Path)
	if err != nil {
		return nil, fmt.Errorf("trusted native artifact: %w", err)
	}
	raw, err := readTrustedRegularFile(artifactPath, maxTrustedArtifactBytes)
	if err != nil {
		return nil, fmt.Errorf("read trusted native artifact: %w", err)
	}
	if err := verifyTrustedSHA256("artifact", raw, manifest.Artifact.SHA256); err != nil {
		return nil, err
	}

	signatures := make(map[string]TrustedNativeSymbol, len(manifest.Symbols))
	for _, symbol := range manifest.Symbols {
		signatures[symbol.Name] = symbol
	}
	allowedGlobals := make(map[string]struct{}, len(manifest.Symbols)+len(manifest.InternalSymbols))
	for name := range signatures {
		allowedGlobals[name] = struct{}{}
	}
	for _, name := range manifest.InternalSymbols {
		allowedGlobals[name] = struct{}{}
	}
	var objects []*tobj.Object
	switch manifest.Artifact.Kind {
	case "elf-object":
		object, err := readTrustedELFObject(raw, manifest.ID, "object", signatures, allowedGlobals, nil)
		if err != nil {
			return nil, err
		}
		objects = []*tobj.Object{object}
	case "ar-archive":
		members, err := readTrustedARArchive(raw)
		if err != nil {
			return nil, err
		}
		objects = make([]*tobj.Object, 0, len(members))
		for i, member := range members {
			object, err := readTrustedELFObject(
				member.Data,
				manifest.ID,
				fmt.Sprintf("%03d-%s", i, member.Name),
				signatures,
				allowedGlobals,
				nil,
			)
			if err != nil {
				return nil, fmt.Errorf("trusted native archive member %s: %w", member.Name, err)
			}
			objects = append(objects, object)
		}
	default:
		return nil, fmt.Errorf("unsupported trusted native artifact kind %q", manifest.Artifact.Kind)
	}
	if len(objects) == 0 {
		return nil, fmt.Errorf("trusted native bundle contains no ELF objects")
	}

	found := make(map[string]int, len(signatures))
	for _, object := range objects {
		object.Target = expectedTarget
		for _, symbol := range object.Symbols {
			if signature, ok := signatures[symbol.Name]; ok {
				if !symbol.HasSignature || symbol.ParamSlots != signature.ParamSlots ||
					symbol.ReturnSlots != signature.ReturnSlots {
					return nil, fmt.Errorf("trusted native symbol %q object signature mismatch", symbol.Name)
				}
				found[symbol.Name]++
			}
		}
	}
	for _, required := range manifest.Symbols {
		switch found[required.Name] {
		case 1:
			// Exactly one provider is required.
		case 0:
			return nil, fmt.Errorf("trusted native bundle missing required symbol %q", required.Name)
		default:
			return nil, fmt.Errorf("trusted native bundle has duplicate symbol %q", required.Name)
		}
	}
	return &TrustedNativeBundle{Manifest: manifest, Objects: objects}, nil
}

func readTrustedNativeManifest(path string) (TrustedNativeManifest, string, error) {
	if strings.TrimSpace(path) == "" {
		return TrustedNativeManifest{}, "", fmt.Errorf("trusted native manifest path is empty")
	}
	raw, err := readTrustedRegularFile(path, maxTrustedManifestBytes)
	if err != nil {
		return TrustedNativeManifest{}, "", fmt.Errorf("read trusted native manifest: %w", err)
	}
	var manifest TrustedNativeManifest
	if err := strictjson.Decode(raw, &manifest, strictjson.DefaultLimits()); err != nil {
		return TrustedNativeManifest{}, "", fmt.Errorf("decode trusted native manifest: %w", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return TrustedNativeManifest{}, "", fmt.Errorf("resolve trusted native manifest: %w", err)
	}
	return manifest, filepath.Dir(abs), nil
}

func validateTrustedNativeManifest(
	manifest TrustedNativeManifest,
	base string,
	expectedTarget string,
) error {
	if manifest.Schema != TrustedNativeRuntimeSchema {
		return fmt.Errorf("trusted native manifest schema is %q, want %q", manifest.Schema, TrustedNativeRuntimeSchema)
	}
	if strings.TrimSpace(manifest.ID) == "" {
		return fmt.Errorf("trusted native manifest id is empty")
	}
	if manifest.Target != expectedTarget {
		return fmt.Errorf("trusted native manifest target mismatch: got=%s want=%s", manifest.Target, expectedTarget)
	}
	if expectedTarget != "linux-x64" {
		return fmt.Errorf("trusted native runtime is only supported for linux-x64, got %s", expectedTarget)
	}
	if manifest.ABI != "tetra.surface.runtime.v2" {
		return fmt.Errorf("trusted native manifest ABI is %q", manifest.ABI)
	}
	switch manifest.Artifact.Kind {
	case "elf-object", "ar-archive":
	default:
		return fmt.Errorf("unsupported trusted native artifact kind %q", manifest.Artifact.Kind)
	}
	if err := validateTrustedDigest("artifact", manifest.Artifact.SHA256); err != nil {
		return err
	}
	if manifest.Boundary.PointerOwnership != "caller-owned" {
		return fmt.Errorf("trusted native boundary pointer_ownership must be caller-owned")
	}
	if manifest.Boundary.BorrowDuration != "until-return" {
		return fmt.Errorf("trusted native boundary borrow_duration must be until-return")
	}
	if manifest.Boundary.Callbacks != "forbidden" {
		return fmt.Errorf("trusted native boundary callbacks must be forbidden")
	}
	if manifest.Boundary.Thread != "ui-thread-only" {
		return fmt.Errorf("trusted native boundary thread must be ui-thread-only")
	}
	if len(manifest.Symbols) == 0 {
		return fmt.Errorf("trusted native manifest has no symbols")
	}
	seenSymbols := make(map[string]struct{}, len(manifest.Symbols))
	for _, symbol := range manifest.Symbols {
		if !strings.HasPrefix(symbol.Name, "__tetra_surface_v2_") {
			return fmt.Errorf("trusted native symbol %q is outside Surface v2 namespace", symbol.Name)
		}
		if symbol.ParamSlots < 0 || symbol.ReturnSlots < 0 {
			return fmt.Errorf("trusted native symbol %q has negative ABI slots", symbol.Name)
		}
		if _, exists := seenSymbols[symbol.Name]; exists {
			return fmt.Errorf("trusted native manifest has duplicate symbol %q", symbol.Name)
		}
		seenSymbols[symbol.Name] = struct{}{}
	}
	seenInternalSymbols := make(map[string]struct{}, len(manifest.InternalSymbols))
	for _, name := range manifest.InternalSymbols {
		if !strings.HasPrefix(name, "__tetra_surface_v2_internal_") {
			return fmt.Errorf("trusted native internal symbol %q is outside internal namespace", name)
		}
		if _, required := seenSymbols[name]; required {
			return fmt.Errorf("trusted native internal symbol %q duplicates required symbol", name)
		}
		if _, exists := seenInternalSymbols[name]; exists {
			return fmt.Errorf("trusted native manifest has duplicate internal symbol %q", name)
		}
		seenInternalSymbols[name] = struct{}{}
	}
	requiredSymbols := runtimeabi.RequiredSurfaceV2Symbols()
	if len(seenSymbols) != len(requiredSymbols) {
		return fmt.Errorf("trusted native manifest Surface v2 symbol set is incomplete")
	}
	for _, name := range requiredSymbols {
		if _, ok := seenSymbols[name]; !ok {
			return fmt.Errorf("trusted native manifest missing Surface v2 symbol %q", name)
		}
		expected, ok := runtimeabi.SignatureForSymbol(name)
		if !ok {
			return fmt.Errorf("trusted native Surface v2 ABI registry missing %q", name)
		}
		var actual TrustedNativeSymbol
		for _, symbol := range manifest.Symbols {
			if symbol.Name == name {
				actual = symbol
				break
			}
		}
		if actual.ParamSlots != expected.ParamSlots || actual.ReturnSlots != expected.ReturnSlots {
			return fmt.Errorf("trusted native symbol %q signature mismatch", name)
		}
	}
	if len(manifest.Dependencies) == 0 {
		return fmt.Errorf("trusted native manifest has no pinned dependencies")
	}
	components := make(map[string]TrustedNativeSBOMComponent, len(manifest.SBOM.Components))
	if manifest.SBOM.Format != "spdx-2.3-json-input" || strings.TrimSpace(manifest.SBOM.Namespace) == "" {
		return fmt.Errorf("trusted native SBOM input is incomplete")
	}
	for _, component := range manifest.SBOM.Components {
		key := component.Name + "\x00" + component.Version
		if _, exists := components[key]; exists {
			return fmt.Errorf("trusted native SBOM has duplicate component %s@%s", component.Name, component.Version)
		}
		components[key] = component
	}
	if len(manifest.Dependencies) != len(manifest.SBOM.Components) {
		return fmt.Errorf("trusted native dependencies and SBOM components must exactly match")
	}
	seenDependencies := make(map[string]struct{}, len(manifest.Dependencies))
	for _, dependency := range manifest.Dependencies {
		if strings.TrimSpace(dependency.Name) == "" || strings.TrimSpace(dependency.Version) == "" {
			return fmt.Errorf("trusted native dependency name/version is empty")
		}
		dependencyKey := dependency.Name + "\x00" + dependency.Version
		if _, exists := seenDependencies[dependencyKey]; exists {
			return fmt.Errorf("trusted native manifest has duplicate dependency %s@%s", dependency.Name, dependency.Version)
		}
		seenDependencies[dependencyKey] = struct{}{}
		if strings.TrimSpace(dependency.License) == "" || strings.TrimSpace(dependency.Build.Toolchain) == "" ||
			len(dependency.Build.Flags) == 0 {
			return fmt.Errorf("trusted native dependency %s build/license pin is incomplete", dependency.Name)
		}
		sourceRaw, err := readTrustedRelativeFile(base, dependency.SourcePath)
		if err != nil {
			return fmt.Errorf("trusted native dependency %s source: %w", dependency.Name, err)
		}
		if err := verifyTrustedSHA256("dependency source", sourceRaw, dependency.SourceSHA256); err != nil {
			return err
		}
		licenseRaw, err := readTrustedRelativeFile(base, dependency.LicensePath)
		if err != nil {
			return fmt.Errorf("trusted native dependency %s license: %w", dependency.Name, err)
		}
		if err := verifyTrustedSHA256("dependency license", licenseRaw, dependency.LicenseSHA256); err != nil {
			return err
		}
		component, ok := components[dependencyKey]
		if !ok || component.SHA256 != dependency.SourceSHA256 || component.License != dependency.License {
			return fmt.Errorf("trusted native dependency %s is not pinned identically in SBOM input", dependency.Name)
		}
	}
	return nil
}

func readTrustedRelativeFile(base string, relative string) ([]byte, error) {
	path, err := trustedManifestRelativePath(base, relative)
	if err != nil {
		return nil, err
	}
	return readTrustedRegularFile(path, maxTrustedInputBytes)
}

func readTrustedRegularFile(path string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("trusted native read limit is invalid")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve trusted native path: %w", err)
	}
	evaluated, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve trusted native path links: %w", err)
	}
	if filepath.Clean(evaluated) != filepath.Clean(abs) {
		return nil, fmt.Errorf("trusted native path must not contain a symbolic link")
	}
	before, err := os.Lstat(abs)
	if err != nil {
		return nil, fmt.Errorf("inspect trusted native file: %w", err)
	}
	if before.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("trusted native file must not be a symbolic link")
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("trusted native path is not a regular file")
	}
	if before.Size() > maxBytes {
		return nil, fmt.Errorf("trusted native file exceeds %d-byte limit", maxBytes)
	}
	file, err := os.Open(abs)
	if err != nil {
		return nil, fmt.Errorf("open trusted native file: %w", err)
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect open trusted native file: %w", err)
	}
	if !os.SameFile(before, after) || !after.Mode().IsRegular() {
		return nil, fmt.Errorf("trusted native file changed during open")
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	capture.Read(abs, raw, err)
	if err != nil {
		return nil, fmt.Errorf("read trusted native file: %w", err)
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("trusted native file exceeds %d-byte limit", maxBytes)
	}
	return raw, nil
}

func trustedManifestRelativePath(base string, relative string) (string, error) {
	if strings.TrimSpace(relative) == "" || filepath.IsAbs(relative) {
		return "", fmt.Errorf("path must be relative")
	}
	clean := filepath.Clean(filepath.FromSlash(relative))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes manifest directory")
	}
	return filepath.Join(base, clean), nil
}

func verifyTrustedSHA256(label string, raw []byte, want string) error {
	if err := validateTrustedDigest(label, want); err != nil {
		return err
	}
	got := sha256.Sum256(raw)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("trusted native %s sha256 mismatch", label)
	}
	return nil
}

func validateTrustedDigest(label string, value string) error {
	if len(value) != 64 || strings.ToLower(value) != value {
		return fmt.Errorf("trusted native %s sha256 is not canonical", label)
	}
	if _, err := hex.DecodeString(value); err != nil {
		return fmt.Errorf("trusted native %s sha256 is invalid", label)
	}
	return nil
}

func readTrustedELFObject(
	raw []byte,
	bundleID string,
	memberName string,
	signatures map[string]TrustedNativeSymbol,
	allowedGlobals map[string]struct{},
	allowedExternalLibraries map[string]string,
) (*tobj.Object, error) {
	return readTrustedELFObjectWithInternalLinks(
		raw,
		bundleID,
		memberName,
		signatures,
		allowedGlobals,
		allowedExternalLibraries,
		nil,
	)
}

// ReadCompilerOwnedELFObjectWithInternalLinksV1 converts one compiler-owned
// freestanding ELF object into canonical TOBJ form. Undefined PLT32 targets
// must be in allowedInternalSymbols. They become ordinary static call
// relocations and never become dynamic imports.
func ReadCompilerOwnedELFObjectWithInternalLinksV1(
	raw []byte,
	bundleID string,
	memberName string,
	signatures map[string]TrustedNativeSymbol,
	allowedGlobals map[string]struct{},
	allowedInternalSymbols map[string]struct{},
) (*tobj.Object, error) {
	return readTrustedELFObjectWithInternalLinks(
		raw,
		bundleID,
		memberName,
		signatures,
		allowedGlobals,
		nil,
		allowedInternalSymbols,
	)
}

func readTrustedELFObjectWithInternalLinks(
	raw []byte,
	bundleID string,
	memberName string,
	signatures map[string]TrustedNativeSymbol,
	allowedGlobals map[string]struct{},
	allowedExternalLibraries map[string]string,
	allowedInternalSymbols map[string]struct{},
) (*tobj.Object, error) {
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("read trusted ELF object: %w", err)
	}
	defer file.Close()
	if file.Type != elf.ET_REL || file.Class != elf.ELFCLASS64 || file.Data != elf.ELFDATA2LSB ||
		file.Machine != elf.EM_X86_64 {
		return nil, fmt.Errorf("trusted ELF object must be little-endian ELF64 x86-64 ET_REL")
	}
	textIndex := -1
	var text *elf.Section
	dataSectionBases := map[int]int{}
	var data []byte
	for i, section := range file.Sections {
		if section.Flags&elf.SHF_EXECINSTR != 0 && section.Name != ".text" {
			return nil, fmt.Errorf("trusted ELF object has unsupported executable section %q", section.Name)
		}
		if section.Name == ".text" {
			if text != nil {
				return nil, fmt.Errorf("trusted ELF object has duplicate .text sections")
			}
			textIndex = i
			text = section
		}
		if section.Flags&elf.SHF_ALLOC == 0 || section.Flags&elf.SHF_EXECINSTR != 0 ||
			(section.Type != elf.SHT_PROGBITS && section.Type != elf.SHT_NOBITS) {
			continue
		}
		if section.Name != ".data" && section.Name != ".bss" && section.Name != ".rodata" {
			continue
		}
		alignment := int(section.Addralign)
		if alignment <= 0 {
			alignment = 1
		}
		if alignment&(alignment-1) != 0 || alignment > 4096 {
			return nil, fmt.Errorf("trusted ELF data section %q has invalid alignment %d", section.Name, alignment)
		}
		padding := (-len(data)) & (alignment - 1)
		if uint64(len(data)+padding)+section.Size > uint64(maxTrustedELFDataBytes) {
			return nil, fmt.Errorf("trusted ELF data exceeds %d-byte limit", maxTrustedELFDataBytes)
		}
		data = append(data, make([]byte, padding)...)
		dataSectionBases[i] = len(data)
		if section.Type == elf.SHT_NOBITS {
			data = append(data, make([]byte, int(section.Size))...)
			continue
		}
		sectionData, err := section.Data()
		if err != nil {
			return nil, fmt.Errorf("read trusted ELF data section %q: %w", section.Name, err)
		}
		data = append(data, sectionData...)
	}
	if text == nil || text.Type != elf.SHT_PROGBITS || text.Flags&elf.SHF_EXECINSTR == 0 {
		return nil, fmt.Errorf("trusted ELF object has no executable .text section")
	}
	code, err := text.Data()
	if err != nil {
		return nil, fmt.Errorf("read trusted ELF .text: %w", err)
	}
	if len(code) == 0 {
		return nil, fmt.Errorf("trusted ELF .text is empty")
	}
	if len(code) > maxTrustedELFTextBytes {
		return nil, fmt.Errorf("trusted ELF .text exceeds %d-byte limit", maxTrustedELFTextBytes)
	}
	elfSymbols, err := file.Symbols()
	if err != nil {
		return nil, fmt.Errorf("read trusted ELF symbols: %w", err)
	}
	module := "__trusted_native." + sanitizeTrustedName(bundleID) + "." + sanitizeTrustedName(memberName)
	object := &tobj.Object{
		Target: "linux-x64",
		Module: module,
		Code:   append([]byte(nil), code...),
		Data:   data,
	}
	elfNames := make(map[uint32]string, len(elfSymbols))
	localTextOffsets := make(map[uint32]string)
	for i, symbol := range elfSymbols {
		elfIndex := uint32(i + 1)
		binding := elf.ST_BIND(symbol.Info)
		if symbol.Name != "" && symbol.Section != elf.SHN_UNDEF &&
			(binding == elf.STB_GLOBAL || binding == elf.STB_WEAK) {
			if _, allowed := allowedGlobals[symbol.Name]; !allowed {
				return nil, fmt.Errorf("trusted ELF unallowlisted global function or symbol %q", symbol.Name)
			}
			if binding != elf.STB_GLOBAL || elf.ST_TYPE(symbol.Info) != elf.STT_FUNC ||
				int(symbol.Section) != textIndex {
				return nil, fmt.Errorf("trusted ELF allowlisted global %q must be a strong .text function", symbol.Name)
			}
		}
		if elf.ST_TYPE(symbol.Info) != elf.STT_FUNC || int(symbol.Section) != textIndex || symbol.Name == "" {
			continue
		}
		if symbol.Value >= uint64(len(code)) {
			return nil, fmt.Errorf("trusted ELF symbol %q is outside .text", symbol.Name)
		}
		name := symbol.Name
		if elf.ST_BIND(symbol.Info) == elf.STB_LOCAL {
			name = module + ".local." + name
		}
		elfNames[elfIndex] = name
		out := tobj.Symbol{
			Name: name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(symbol.Value),
		}
		if signature, ok := signatures[symbol.Name]; ok {
			if elf.ST_BIND(symbol.Info) == elf.STB_LOCAL {
				return nil, fmt.Errorf("trusted ELF required symbol %q is local", symbol.Name)
			}
			out.HasSignature = true
			out.ParamSlots = signature.ParamSlots
			out.ReturnSlots = signature.ReturnSlots
		}
		object.Symbols = append(object.Symbols, out)
		localTextOffsets[out.Offset] = name
	}
	if len(object.Symbols) == 0 {
		return nil, fmt.Errorf("trusted ELF object exports no functions")
	}
	for _, section := range file.Sections {
		sourceDataBase, sourceIsData := dataSectionBases[int(section.Info)]
		if int(section.Info) != textIndex && !sourceIsData {
			continue
		}
		if section.Type == elf.SHT_REL {
			return nil, fmt.Errorf("trusted ELF REL relocation sections are unsupported")
		}
		if section.Type != elf.SHT_RELA {
			continue
		}
		relocRaw, err := section.Data()
		if err != nil {
			return nil, fmt.Errorf("read trusted ELF relocations: %w", err)
		}
		const rela64Size = 24
		if len(relocRaw)%rela64Size != 0 {
			return nil, fmt.Errorf("trusted ELF relocation section has invalid size")
		}
		reader := bytes.NewReader(relocRaw)
		for reader.Len() > 0 {
			var relocation elf.Rela64
			if err := binary.Read(reader, binary.LittleEndian, &relocation); err != nil {
				return nil, fmt.Errorf("decode trusted ELF relocation: %w", err)
			}
			typeID := elf.R_X86_64(elf.R_TYPE64(relocation.Info))
			if typeID == elf.R_X86_64_NONE {
				continue
			}
			symbolIndex := elf.R_SYM64(relocation.Info)
			if symbolIndex == 0 || int(symbolIndex) > len(elfSymbols) {
				return nil, fmt.Errorf("trusted ELF relocation symbol index is invalid")
			}
			targetSymbol := elfSymbols[symbolIndex-1]
			if sourceIsData {
				if targetDataBase, targetIsData := dataSectionBases[int(targetSymbol.Section)]; targetIsData {
					if typeID != elf.R_X86_64_64 {
						return nil, fmt.Errorf("trusted ELF data-to-data relocation %s is unsupported", typeID)
					}
					target := int64(targetDataBase) + int64(targetSymbol.Value) + relocation.Addend
					if target < 0 || target >= int64(len(data)) ||
						relocation.Off+8 > file.Sections[int(section.Info)].Size ||
						uint64(sourceDataBase)+relocation.Off+8 > uint64(len(data)) {
						return nil, fmt.Errorf("trusted ELF data-to-data relocation is outside alloc data")
					}
					object.Relocs = append(object.Relocs, tobj.Reloc{
						Kind: tobj.RelocDataDataAbs64,
						At:   uint32(uint64(sourceDataBase) + relocation.Off), Addend: uint32(target),
					})
					continue
				}
				if int(targetSymbol.Section) != textIndex {
					return nil, fmt.Errorf(
						"trusted ELF data-section relocation %s must target .text, got %q section %d",
						typeID, targetSymbol.Name, targetSymbol.Section,
					)
				}
				target := int64(targetSymbol.Value) + relocation.Addend
				width := uint64(4)
				kind := tobj.RelocDataFuncDisp32
				switch typeID {
				case elf.R_X86_64_PC32:
					// ELF PC32 uses S + A - P while the internal relocation
					// patches target - (P + 4), so retain S + A + 4.
					target += 4
				case elf.R_X86_64_64:
					width = 8
					kind = tobj.RelocDataFuncAbs64
				default:
					return nil, fmt.Errorf("trusted ELF data-section relocation %s is unsupported", typeID)
				}
				if target < 0 || target >= int64(len(code)) {
					return nil, fmt.Errorf("trusted ELF data-section relocation target is outside .text")
				}
				sourceSection := file.Sections[int(section.Info)]
				if relocation.Off+width > sourceSection.Size ||
					uint64(sourceDataBase)+relocation.Off+width > uint64(len(data)) {
					return nil, fmt.Errorf("trusted ELF data-section relocation is outside alloc data")
				}
				object.Relocs = append(object.Relocs, tobj.Reloc{
					Kind: kind, At: uint32(uint64(sourceDataBase) + relocation.Off), Addend: uint32(target),
				})
				continue
			}
			if (typeID == elf.R_X86_64_32 || typeID == elf.R_X86_64_32S) &&
				int(targetSymbol.Section) == textIndex {
				target := int64(targetSymbol.Value) + relocation.Addend
				if target < 0 || target >= int64(len(code)) || relocation.Off+4 > uint64(len(code)) {
					return nil, fmt.Errorf("trusted ELF absolute function relocation is outside .text")
				}
				offset := uint32(target)
				name := localTextOffsets[offset]
				if name == "" {
					name = fmt.Sprintf("%s.local.__text_%08x", module, offset)
					localTextOffsets[offset] = name
					object.Symbols = append(object.Symbols, tobj.Symbol{
						Name: name, Section: tobj.SymbolSectionCodeV1, Offset: offset,
					})
				}
				object.Relocs = append(object.Relocs, tobj.Reloc{
					Kind: tobj.RelocFuncAddrAbs32, At: uint32(relocation.Off), Name: name,
				})
				continue
			}
			if (typeID == elf.R_X86_64_PC32 || typeID == elf.R_X86_64_PLT32) &&
				int(targetSymbol.Section) == textIndex {
				target := int64(targetSymbol.Value) + relocation.Addend + 4
				if target < 0 || target >= int64(len(code)) || relocation.Off+4 > uint64(len(code)) {
					return nil, fmt.Errorf("trusted ELF relative function relocation is outside .text")
				}
				offset := uint32(target)
				name := localTextOffsets[offset]
				if name == "" {
					name = fmt.Sprintf("%s.local.__text_%08x", module, offset)
					localTextOffsets[offset] = name
					object.Symbols = append(object.Symbols, tobj.Symbol{
						Name: name, Section: tobj.SymbolSectionCodeV1, Offset: offset,
					})
				}
				kind := tobj.RelocFuncAddrDisp32
				if typeID == elf.R_X86_64_PLT32 {
					kind = tobj.RelocCallRel32
				}
				object.Relocs = append(object.Relocs, tobj.Reloc{
					Kind: kind, At: uint32(relocation.Off), Name: name,
				})
				continue
			}
			if dataBase, ok := dataSectionBases[int(targetSymbol.Section)]; ok {
				var target int64
				var kind tobj.RelocKind
				switch typeID {
				case elf.R_X86_64_PC32:
					kind = tobj.RelocDataDisp32
					target = int64(dataBase) + int64(targetSymbol.Value) + relocation.Addend + 4
				case elf.R_X86_64_32, elf.R_X86_64_32S:
					kind = tobj.RelocDataAbs32
					target = int64(dataBase) + int64(targetSymbol.Value) + relocation.Addend
				default:
					return nil, fmt.Errorf(
						"trusted ELF data relocation %s addend %d is unsupported",
						typeID, relocation.Addend,
					)
				}
				if target < 0 || target >= int64(len(data)) {
					return nil, fmt.Errorf("trusted ELF data relocation target is outside alloc data")
				}
				if relocation.Off+4 > uint64(len(code)) {
					return nil, fmt.Errorf("trusted ELF data relocation is outside .text")
				}
				object.Relocs = append(object.Relocs, tobj.Reloc{
					Kind: kind, At: uint32(relocation.Off), Addend: uint32(target),
				})
				continue
			}
			if typeID != elf.R_X86_64_PLT32 {
				return nil, fmt.Errorf(
					"trusted ELF relocation %s addend %d to %q section %d is unsupported",
					typeID,
					relocation.Addend,
					targetSymbol.Name,
					targetSymbol.Section,
				)
			}
			if relocation.Off+4 > uint64(len(code)) {
				return nil, fmt.Errorf("trusted ELF call relocation is outside .text")
			}
			name := elfNames[symbolIndex]
			if name == "" && int(targetSymbol.Section) == textIndex {
				target := int64(targetSymbol.Value) + relocation.Addend + 4
				if target < 0 || target >= int64(len(code)) {
					return nil, fmt.Errorf("trusted ELF internal call target is outside .text")
				}
				offset := uint32(target)
				name = localTextOffsets[offset]
				if name == "" {
					name = fmt.Sprintf("%s.local.__text_%08x", module, offset)
					localTextOffsets[offset] = name
					object.Symbols = append(object.Symbols, tobj.Symbol{Name: name, Offset: offset})
				}
			}
			if name == "" {
				if relocation.Addend != -4 {
					return nil, fmt.Errorf(
						"trusted ELF external call relocation addend %d is unsupported",
						relocation.Addend,
					)
				}
				target := targetSymbol.Name
				if target == "" {
					return nil, fmt.Errorf("trusted ELF relocation target is unnamed")
				}
				if _, allowed := allowedInternalSymbols[target]; allowed {
					object.Relocs = append(object.Relocs, tobj.Reloc{
						Kind: tobj.RelocCallRel32,
						At:   uint32(relocation.Off),
						Name: target,
					})
					continue
				}
				library, allowed := allowedExternalLibraries[target]
				if !allowed || strings.TrimSpace(library) == "" {
					return nil, fmt.Errorf("trusted ELF unresolved external relocation to %q", target)
				}
				object.Relocs = append(object.Relocs, tobj.Reloc{
					Kind: tobj.RelocImportCallRel32,
					At:   uint32(relocation.Off),
					Name: library + ":" + target,
				})
				continue
			}
			object.Relocs = append(object.Relocs, tobj.Reloc{
				Kind: tobj.RelocCallRel32,
				At:   uint32(relocation.Off),
				Name: name,
			})
		}
	}
	sort.Slice(object.Symbols, func(i, j int) bool { return object.Symbols[i].Name < object.Symbols[j].Name })
	profile, err := tobj.NewObjectRequirementProfileV1(object.Target, 0)
	if err != nil {
		return nil, fmt.Errorf("trusted ELF object contract: %w", err)
	}
	object.RequirementProfile = &profile
	return object, nil
}

type trustedARMember struct {
	Name string
	Data []byte
}

func readTrustedARArchive(raw []byte) ([]trustedARMember, error) {
	const magic = "!<arch>\n"
	if !bytes.HasPrefix(raw, []byte(magic)) {
		return nil, fmt.Errorf("trusted native archive has invalid ar magic")
	}
	offset := len(magic)
	var members []trustedARMember
	var longNames []byte
	memberCount := 0
	for offset < len(raw) {
		memberCount++
		if memberCount > maxTrustedArchiveMembers {
			return nil, fmt.Errorf("trusted native archive exceeds %d-member limit", maxTrustedArchiveMembers)
		}
		if offset+60 > len(raw) {
			return nil, fmt.Errorf("trusted native archive has truncated member header")
		}
		header := raw[offset : offset+60]
		offset += 60
		if string(header[58:60]) != "`\n" {
			return nil, fmt.Errorf("trusted native archive member header is invalid")
		}
		size, err := strconv.ParseInt(strings.TrimSpace(string(header[48:58])), 10, 64)
		if err != nil || size < 0 || size > int64(len(raw)-offset) ||
			size > maxTrustedArchiveMemberBytes {
			return nil, fmt.Errorf("trusted native archive member size is invalid")
		}
		name := strings.TrimSpace(string(header[:16]))
		data := raw[offset : offset+int(size)]
		offset += int(size)
		if offset%2 != 0 {
			if offset >= len(raw) || raw[offset] != '\n' {
				return nil, fmt.Errorf("trusted native archive odd member padding is invalid")
			}
			offset++
		}
		switch {
		case name == "/":
			continue
		case name == "//":
			longNames = append([]byte(nil), data...)
			continue
		case strings.HasPrefix(name, "/") && len(name) > 1:
			longOffset, err := strconv.Atoi(strings.TrimSuffix(name[1:], "/"))
			if err != nil || longOffset < 0 || longOffset >= len(longNames) {
				return nil, fmt.Errorf("trusted native archive long name offset is invalid")
			}
			end := bytes.IndexByte(longNames[longOffset:], '\n')
			if end < 0 {
				return nil, fmt.Errorf("trusted native archive long name is unterminated")
			}
			name = strings.TrimSuffix(string(longNames[longOffset:longOffset+end]), "/")
		case strings.HasPrefix(name, "#1/"):
			nameSize, err := strconv.Atoi(strings.TrimPrefix(name, "#1/"))
			if err != nil || nameSize < 0 || nameSize > len(data) {
				return nil, fmt.Errorf("trusted native archive BSD name size is invalid")
			}
			name = string(data[:nameSize])
			data = data[nameSize:]
		default:
			name = strings.TrimSuffix(name, "/")
		}
		if name == "" {
			return nil, fmt.Errorf("trusted native archive member name is empty")
		}
		members = append(members, trustedARMember{Name: name, Data: append([]byte(nil), data...)})
	}
	return members, nil
}

func sanitizeTrustedName(value string) string {
	var builder strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
			builder.WriteRune(char)
		default:
			builder.WriteByte('_')
		}
	}
	if builder.Len() == 0 {
		return "bundle"
	}
	return builder.String()
}
