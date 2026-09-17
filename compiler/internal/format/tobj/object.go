package tobj

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	objectMagic   = "TOBJ"
	objectVersion = 10

	ContractDigestPrefix = "sha256:"

	MemoryPlanSchemaV2     = "tetra.memory-plan.v2"
	MemoryLoweringSchemaV2 = "tetra.memory-lowering.v2"

	maxSignatureSlotValue = int64(^uint32(0))

	// SectionAlignmentDefault applies when an object declares no alignment for
	// its read-only data or NOBITS section. SectionAlignmentMax bounds any
	// declared alignment to one page so linkers can place page-extent regions.
	SectionAlignmentDefault = 16
	SectionAlignmentMax     = 4096
)

type Object struct {
	Version               uint8
	Target                string
	Module                string
	CompilerVersion       string
	PublicAPIHash         string
	MemoryPlanSchema      string
	MemoryPlanDigest      string
	MemoryLoweringSchema  string
	MemoryLoweringDigest  string
	CodegenCacheVariant   string
	EmittedISARequirement string
	SrcHash               [32]byte
	WorldSigHash          [32]byte
	Code                  []byte
	Data                  []byte
	// RData holds read-only initialized bytes. The linker places it in a
	// read-only mapping and resolves RelocRDataDisp32 against it.
	RData []byte
	// RDataAlign is the required base alignment of RData: a power of two up to
	// SectionAlignmentMax, or zero for SectionAlignmentDefault.
	RDataAlign uint32
	// BSSBytes is the size of the zero-initialized NOBITS section. The linker
	// reserves it after the writable data without storing bytes in the image.
	BSSBytes uint32
	// BSSAlign is the required base alignment of the NOBITS section with the
	// same encoding as RDataAlign.
	BSSAlign uint32
	Symbols  []Symbol
	Relocs   []Reloc
}

type Symbol struct {
	Name              string
	Offset            uint32
	HasSignature      bool
	ParamSlots        int
	ReturnSlots       int
	HasContractDigest bool
	ContractDigest    [32]byte
	HasCallABIDigest  bool
	CallABIDigest     [32]byte
}

type RelocKind uint8

const (
	RelocCallRel32      RelocKind = 1
	RelocIATDisp32      RelocKind = 2
	RelocDataDisp32     RelocKind = 3
	RelocFuncAddrDisp32 RelocKind = 4
	RelocDataAbs32      RelocKind = 5
	RelocFuncAddrAbs32  RelocKind = 6
	// RelocImportCallRel32 is a direct call to a versioned, trusted dynamic
	// import identity. It is emitted only by the trusted native loader; ordinary
	// Tetra code cannot author external imports.
	RelocImportCallRel32 RelocKind = 7
	// RelocDataFuncDisp32 patches a PC-relative function address stored in Data.
	RelocDataFuncDisp32 RelocKind = 8
	// RelocDataFuncAbs64 patches an absolute function address stored in Data.
	RelocDataFuncAbs64 RelocKind = 9
	// RelocDataDataAbs64 patches an absolute data address stored in Data.
	RelocDataDataAbs64 RelocKind = 10
	// RelocRDataDisp32 patches a PC-relative displacement in Code to
	// RData[Addend].
	RelocRDataDisp32 RelocKind = 11
	// RelocBSSDisp32 patches a PC-relative displacement in Code to the NOBITS
	// section at Addend.
	RelocBSSDisp32 RelocKind = 12
)

type Reloc struct {
	Kind   RelocKind
	At     uint32
	Name   string
	Addend uint32
}

func WriteObject(path string, obj *Object) error {
	var buf bytes.Buffer
	if err := writeObject(&buf, obj); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func CurrentObjectVersion() uint8 {
	return objectVersion
}

func (obj *Object) WireVersion() uint8 {
	if obj == nil || obj.Version == 0 {
		return objectVersion
	}
	return obj.Version
}

func ParseContractDigest(digest string) ([32]byte, error) {
	var out [32]byte
	if !strings.HasPrefix(digest, ContractDigestPrefix) ||
		len(digest) != len(ContractDigestPrefix)+64 {
		return out, fmt.Errorf("invalid contract digest %q", digest)
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(digest, ContractDigestPrefix))
	if err != nil {
		return out, fmt.Errorf("invalid contract digest %q: %w", digest, err)
	}
	copy(out[:], raw)
	if zeroContractDigest(out) {
		return out, fmt.Errorf("zero contract digest")
	}
	return out, nil
}

func FormatContractDigest(digest [32]byte) string {
	return ContractDigestPrefix + hex.EncodeToString(digest[:])
}

func (sym Symbol) ContractDigestString() string {
	if !sym.HasContractDigest {
		return ""
	}
	return FormatContractDigest(sym.ContractDigest)
}

func (sym Symbol) CallABIDigestString() string {
	if !sym.HasCallABIDigest {
		return ""
	}
	return FormatContractDigest(sym.CallABIDigest)
}

func ReadObject(path string) (*Object, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return readObject(bytes.NewReader(data))
}

func writeObject(w io.Writer, obj *Object) error {
	if obj == nil {
		return fmt.Errorf("missing object")
	}
	if err := validateSymbolTable(obj.Symbols, len(obj.Code)); err != nil {
		return err
	}
	if err := validateSectionLayout(obj.sectionLayout()); err != nil {
		return err
	}
	if err := ValidateCodegenCacheVariantAttestation(obj.CodegenCacheVariant); err != nil {
		return err
	}
	if err := ValidateEmittedISARequirementAttestation(obj.EmittedISARequirement); err != nil {
		return err
	}
	if _, err := w.Write([]byte(objectMagic)); err != nil {
		return err
	}
	if err := writeU8(w, objectVersion); err != nil {
		return err
	}
	if err := writeString(w, obj.Target); err != nil {
		return err
	}
	if err := writeString(w, obj.Module); err != nil {
		return err
	}
	if _, err := w.Write(obj.SrcHash[:]); err != nil {
		return err
	}
	if _, err := w.Write(obj.WorldSigHash[:]); err != nil {
		return err
	}
	if err := writeString(w, obj.CompilerVersion); err != nil {
		return err
	}
	if err := writeString(w, obj.PublicAPIHash); err != nil {
		return err
	}
	if err := writeString(w, obj.MemoryPlanSchema); err != nil {
		return err
	}
	if err := writeString(w, obj.MemoryPlanDigest); err != nil {
		return err
	}
	if err := writeString(w, obj.MemoryLoweringSchema); err != nil {
		return err
	}
	if err := writeString(w, obj.MemoryLoweringDigest); err != nil {
		return err
	}
	if err := writeString(w, obj.CodegenCacheVariant); err != nil {
		return err
	}
	if err := writeString(w, obj.EmittedISARequirement); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(obj.Code))); err != nil {
		return err
	}
	if _, err := w.Write(obj.Code); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(obj.Data))); err != nil {
		return err
	}
	if _, err := w.Write(obj.Data); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(obj.RData))); err != nil {
		return err
	}
	if _, err := w.Write(obj.RData); err != nil {
		return err
	}
	if err := writeU32(w, obj.RDataAlign); err != nil {
		return err
	}
	if err := writeU32(w, obj.BSSBytes); err != nil {
		return err
	}
	if err := writeU32(w, obj.BSSAlign); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(obj.Symbols))); err != nil {
		return err
	}
	for _, sym := range obj.Symbols {
		if err := writeString(w, sym.Name); err != nil {
			return err
		}
		if err := writeU32(w, sym.Offset); err != nil {
			return err
		}
		if err := writeBool(w, sym.HasSignature); err != nil {
			return err
		}
		if err := writeU32(w, uint32(sym.ParamSlots)); err != nil {
			return err
		}
		if err := writeU32(w, uint32(sym.ReturnSlots)); err != nil {
			return err
		}
		if err := writeBool(w, sym.HasContractDigest); err != nil {
			return err
		}
		if sym.HasContractDigest {
			if _, err := w.Write(sym.ContractDigest[:]); err != nil {
				return err
			}
		}
		if err := writeBool(w, sym.HasCallABIDigest); err != nil {
			return err
		}
		if sym.HasCallABIDigest {
			if _, err := w.Write(sym.CallABIDigest[:]); err != nil {
				return err
			}
		}
	}
	if err := writeU32(w, uint32(len(obj.Relocs))); err != nil {
		return err
	}
	for _, reloc := range obj.Relocs {
		if err := validateRelocRecord(reloc, obj.sectionLayout()); err != nil {
			return err
		}
		if err := writeU8(w, uint8(reloc.Kind)); err != nil {
			return err
		}
		if err := writeU32(w, reloc.At); err != nil {
			return err
		}
		if err := writeString(w, reloc.Name); err != nil {
			return err
		}
		if err := writeU32(w, reloc.Addend); err != nil {
			return err
		}
	}
	return nil
}

func readObject(r io.Reader) (*Object, error) {
	var magic [4]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil {
		return nil, err
	}
	if string(magic[:]) != objectMagic {
		return nil, fmt.Errorf("invalid object magic")
	}
	version, err := readU8(r)
	if err != nil {
		return nil, err
	}
	if version < 2 || version > objectVersion {
		if version > objectVersion {
			return nil, fmt.Errorf(
				"unsupported future object version %d (max %d)",
				version,
				objectVersion,
			)
		}
		return nil, fmt.Errorf("unsupported object version %d", version)
	}
	target, err := readString(r)
	if err != nil {
		return nil, err
	}
	module, err := readString(r)
	if err != nil {
		return nil, err
	}
	var srcHash [32]byte
	if _, err := io.ReadFull(r, srcHash[:]); err != nil {
		return nil, err
	}
	var worldSig [32]byte
	if _, err := io.ReadFull(r, worldSig[:]); err != nil {
		return nil, err
	}
	compilerVersion := ""
	publicAPIHash := ""
	if version >= 3 {
		compilerVersion, err = readString(r)
		if err != nil {
			return nil, err
		}
		publicAPIHash, err = readString(r)
		if err != nil {
			return nil, err
		}
	}
	memoryPlanSchema := ""
	memoryPlanDigest := ""
	memoryLoweringSchema := ""
	memoryLoweringDigest := ""
	codegenCacheVariant := ""
	emittedISARequirement := ""
	if version >= 5 {
		memoryPlanSchema, err = readString(r)
		if err != nil {
			return nil, err
		}
		memoryPlanDigest, err = readString(r)
		if err != nil {
			return nil, err
		}
		memoryLoweringSchema, err = readString(r)
		if err != nil {
			return nil, err
		}
		memoryLoweringDigest, err = readString(r)
		if err != nil {
			return nil, err
		}
	}
	if version >= 8 {
		codegenCacheVariant, err = readString(r)
		if err != nil {
			return nil, err
		}
		if err := ValidateCodegenCacheVariantAttestation(codegenCacheVariant); err != nil {
			return nil, err
		}
	}
	if version >= 9 {
		emittedISARequirement, err = readString(r)
		if err != nil {
			return nil, err
		}
		if err := ValidateEmittedISARequirementAttestation(emittedISARequirement); err != nil {
			return nil, err
		}
	}
	codeLen, err := readU32(r)
	if err != nil {
		return nil, err
	}
	code, err := readObjectBytes(r, "code section", codeLen)
	if err != nil {
		return nil, err
	}
	dataLen, err := readU32(r)
	if err != nil {
		return nil, err
	}
	data, err := readObjectBytes(r, "data section", dataLen)
	if err != nil {
		return nil, err
	}
	var rdata []byte
	var rdataAlign, bssBytes, bssAlign uint32
	if version >= 10 {
		rdataLen, err := readU32(r)
		if err != nil {
			return nil, err
		}
		rdata, err = readObjectBytes(r, "read-only data section", rdataLen)
		if err != nil {
			return nil, err
		}
		if rdataAlign, err = readU32(r); err != nil {
			return nil, err
		}
		if bssBytes, err = readU32(r); err != nil {
			return nil, err
		}
		if bssAlign, err = readU32(r); err != nil {
			return nil, err
		}
	}
	layout := sectionLayout{
		codeLen: len(code), dataLen: len(data), rdataLen: len(rdata),
		rdataAlign: rdataAlign, bssLen: int(bssBytes), bssAlign: bssAlign,
	}
	if err := validateSectionLayout(layout); err != nil {
		return nil, err
	}
	symCount, err := readU32(r)
	if err != nil {
		return nil, err
	}
	if err := ensureObjectRecordTableAvailable(
		r,
		"symbol table",
		symCount,
		minSymbolRecordBytes(version),
	); err != nil {
		return nil, err
	}
	symCap, err := checkedObjectCountCapacity("symbol table", symCount)
	if err != nil {
		return nil, err
	}
	symbols := make([]Symbol, 0, symCap)
	for i := uint32(0); i < symCount; i++ {
		name, err := readString(r)
		if err != nil {
			return nil, err
		}
		offset, err := readU32(r)
		if err != nil {
			return nil, err
		}
		sym := Symbol{Name: name, Offset: offset}
		if version >= 4 {
			hasSignature, err := readBool(r)
			if err != nil {
				return nil, err
			}
			paramSlots, err := readU32(r)
			if err != nil {
				return nil, err
			}
			returnSlots, err := readU32(r)
			if err != nil {
				return nil, err
			}
			sym.HasSignature = hasSignature
			sym.ParamSlots = int(paramSlots)
			sym.ReturnSlots = int(returnSlots)
		}
		if version >= 6 {
			hasContractDigest, err := readBool(r)
			if err != nil {
				return nil, err
			}
			sym.HasContractDigest = hasContractDigest
			if hasContractDigest {
				if _, err := io.ReadFull(r, sym.ContractDigest[:]); err != nil {
					return nil, fmt.Errorf(
						"truncated object symbol contract digest for %q: %w",
						sym.Name,
						err,
					)
				}
			}
		}
		if version >= 7 {
			hasCallABIDigest, err := readBool(r)
			if err != nil {
				return nil, err
			}
			sym.HasCallABIDigest = hasCallABIDigest
			if hasCallABIDigest {
				if _, err := io.ReadFull(r, sym.CallABIDigest[:]); err != nil {
					return nil, fmt.Errorf(
						"truncated object symbol call ABI digest for %q: %w",
						sym.Name,
						err,
					)
				}
			}
		}
		symbols = append(symbols, sym)
	}
	if err := validateSymbolTable(symbols, len(code)); err != nil {
		return nil, err
	}
	relocCount, err := readU32(r)
	if err != nil {
		return nil, err
	}
	if err := ensureObjectRecordTableAvailable(
		r,
		"relocation table",
		relocCount,
		minRelocRecordBytes,
	); err != nil {
		return nil, err
	}
	relocCap, err := checkedObjectCountCapacity("relocation table", relocCount)
	if err != nil {
		return nil, err
	}
	relocs := make([]Reloc, 0, relocCap)
	for i := uint32(0); i < relocCount; i++ {
		kind, err := readU8(r)
		if err != nil {
			return nil, err
		}
		at, err := readU32(r)
		if err != nil {
			return nil, err
		}
		name, err := readString(r)
		if err != nil {
			return nil, err
		}
		addend, err := readU32(r)
		if err != nil {
			return nil, err
		}
		reloc := Reloc{Kind: RelocKind(kind), At: at, Name: name, Addend: addend}
		if err := validateRelocRecord(reloc, layout); err != nil {
			return nil, err
		}
		relocs = append(relocs, reloc)
	}
	if err := validateObjectEOF(r); err != nil {
		return nil, err
	}
	return &Object{
		Version:               version,
		Target:                target,
		Module:                module,
		CompilerVersion:       compilerVersion,
		PublicAPIHash:         publicAPIHash,
		MemoryPlanSchema:      memoryPlanSchema,
		MemoryPlanDigest:      memoryPlanDigest,
		MemoryLoweringSchema:  memoryLoweringSchema,
		MemoryLoweringDigest:  memoryLoweringDigest,
		CodegenCacheVariant:   codegenCacheVariant,
		EmittedISARequirement: emittedISARequirement,
		SrcHash:               srcHash,
		WorldSigHash:          worldSig,
		Code:                  code,
		Data:                  data,
		RData:                 rdata,
		RDataAlign:            rdataAlign,
		BSSBytes:              bssBytes,
		BSSAlign:              bssAlign,
		Symbols:               symbols,
		Relocs:                relocs,
	}, nil
}

// sectionLayout is the section extent set a relocation may address.
type sectionLayout struct {
	codeLen    int
	dataLen    int
	rdataLen   int
	rdataAlign uint32
	bssLen     int
	bssAlign   uint32
}

func (obj *Object) sectionLayout() sectionLayout {
	return sectionLayout{
		codeLen:    len(obj.Code),
		dataLen:    len(obj.Data),
		rdataLen:   len(obj.RData),
		rdataAlign: obj.RDataAlign,
		bssLen:     int(obj.BSSBytes),
		bssAlign:   obj.BSSAlign,
	}
}

// SectionAlignment resolves a declared section alignment to its effective
// power-of-two value.
func SectionAlignment(declared uint32) (int, error) {
	if declared == 0 {
		return SectionAlignmentDefault, nil
	}
	if declared&(declared-1) != 0 || declared > SectionAlignmentMax {
		return 0, fmt.Errorf(
			"section alignment %d is not a power of two up to %d",
			declared,
			SectionAlignmentMax,
		)
	}
	return int(declared), nil
}

func validateSectionLayout(layout sectionLayout) error {
	if _, err := SectionAlignment(layout.rdataAlign); err != nil {
		return fmt.Errorf("read-only data %w", err)
	}
	if _, err := SectionAlignment(layout.bssAlign); err != nil {
		return fmt.Errorf("NOBITS %w", err)
	}
	if layout.rdataLen == 0 && layout.rdataAlign != 0 {
		return fmt.Errorf("read-only data alignment declared for an empty section")
	}
	if layout.bssLen == 0 && layout.bssAlign != 0 {
		return fmt.Errorf("NOBITS alignment declared for an empty section")
	}
	return nil
}

func validateObjectEOF(r io.Reader) error {
	var trailing [1]byte
	n, err := r.Read(trailing[:])
	if n != 0 {
		return fmt.Errorf("trailing object data after relocation table")
	}
	if err == io.EOF {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read object trailer: %w", err)
	}
	return fmt.Errorf("read object trailer made no progress")
}

const (
	EmittedISARequirementPortable     = "portable"
	EmittedISARequirementIntelAVX2    = "intel_avx2"
	EmittedISARequirementIntelAVX512F = "intel_avx512f"
)

// ValidateEmittedISARequirementAttestation accepts only canonical requirements
// recorded by typed x64 emitter methods. Empty denotes a legacy or opaque
// object whose emitted ISA requirement is unknown.
func ValidateEmittedISARequirementAttestation(value string) error {
	switch value {
	case "",
		EmittedISARequirementPortable,
		EmittedISARequirementIntelAVX2,
		EmittedISARequirementIntelAVX512F:
		return nil
	default:
		return fmt.Errorf("invalid emitted ISA requirement attestation %q", value)
	}
}

// ValidateCodegenCacheVariantAttestation validates the generic TOBJ envelope
// for a codegen variant. The empty value denotes a legacy or opaque object.
func ValidateCodegenCacheVariantAttestation(value string) error {
	if value == "" {
		return nil
	}
	if strings.TrimSpace(value) != value {
		return fmt.Errorf("non-canonical codegen cache variant attestation")
	}
	if strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("codegen cache variant attestation contains NUL")
	}
	if len(value) > 1024 {
		return fmt.Errorf("codegen cache variant attestation exceeds 1024 bytes")
	}
	return nil
}

func validateSymbolTable(symbols []Symbol, codeLen int) error {
	seen := make(map[string]Symbol, len(symbols))
	for _, sym := range symbols {
		if err := validateSymbolRecord(sym, codeLen); err != nil {
			return err
		}
		first, exists := seen[sym.Name]
		if !exists {
			seen[sym.Name] = sym
			continue
		}
		if first.HasContractDigest != sym.HasContractDigest ||
			(first.HasContractDigest && first.ContractDigest != sym.ContractDigest) {
			return fmt.Errorf(
				"duplicate symbol %q has conflicting contract digest metadata",
				sym.Name,
			)
		}
		if first.HasCallABIDigest != sym.HasCallABIDigest ||
			(first.HasCallABIDigest && first.CallABIDigest != sym.CallABIDigest) {
			return fmt.Errorf(
				"duplicate symbol %q has conflicting call ABI digest metadata",
				sym.Name,
			)
		}
	}
	return nil
}

func validateSymbolRecord(sym Symbol, codeLen int) error {
	if sym.Name == "" {
		return fmt.Errorf("empty symbol name")
	}
	if uint64(sym.Offset) >= uint64(codeLen) {
		return fmt.Errorf("symbol offset out of range for %q", sym.Name)
	}
	if sym.HasSignature && (sym.ParamSlots < 0 || sym.ReturnSlots < 0) {
		return fmt.Errorf("negative symbol signature slots for %q", sym.Name)
	}
	if sym.HasSignature &&
		(int64(
			sym.ParamSlots,
		) > maxSignatureSlotValue || int64(
			sym.ReturnSlots,
		) > maxSignatureSlotValue) {
		return fmt.Errorf("symbol signature slots out of range for %q", sym.Name)
	}
	if sym.HasContractDigest && zeroContractDigest(sym.ContractDigest) {
		return fmt.Errorf("zero contract digest for %q", sym.Name)
	}
	if sym.HasCallABIDigest && zeroContractDigest(sym.CallABIDigest) {
		return fmt.Errorf("zero call ABI digest for %q", sym.Name)
	}
	return nil
}

func zeroContractDigest(digest [32]byte) bool {
	return digest == [32]byte{}
}

func validateRelocRecord(reloc Reloc, layout sectionLayout) error {
	codeLen, dataLen := layout.codeLen, layout.dataLen
	switch reloc.Kind {
	case RelocCallRel32, RelocImportCallRel32:
		if reloc.Name == "" {
			return fmt.Errorf("call relocation with empty symbol name")
		}
		if reloc.Addend != 0 {
			return fmt.Errorf("call relocation addend must be zero")
		}
	case RelocFuncAddrDisp32, RelocFuncAddrAbs32:
		if reloc.Name == "" {
			return fmt.Errorf("function address relocation with empty symbol name")
		}
		if reloc.Addend != 0 {
			return fmt.Errorf("function address relocation addend must be zero")
		}
	case RelocIATDisp32:
		if reloc.Name == "" {
			return fmt.Errorf("IAT relocation with empty symbol name")
		}
		if reloc.Addend != 0 {
			return fmt.Errorf("IAT relocation addend must be zero")
		}
	case RelocDataDisp32, RelocDataAbs32:
		if reloc.Name != "" {
			return fmt.Errorf("data relocation symbol name must be empty")
		}
	case RelocDataFuncDisp32, RelocDataFuncAbs64, RelocDataDataAbs64:
		if reloc.Name != "" {
			return fmt.Errorf("data-to-function relocation symbol name must be empty")
		}
	case RelocRDataDisp32:
		if reloc.Name != "" {
			return fmt.Errorf("read-only data relocation symbol name must be empty")
		}
		if uint64(reloc.Addend) >= uint64(layout.rdataLen) {
			return fmt.Errorf("read-only data relocation addend out of range")
		}
	case RelocBSSDisp32:
		if reloc.Name != "" {
			return fmt.Errorf("NOBITS relocation symbol name must be empty")
		}
		if uint64(reloc.Addend) >= uint64(layout.bssLen) {
			return fmt.Errorf("NOBITS relocation addend out of range")
		}
	default:
		return fmt.Errorf("unsupported relocation kind %d", reloc.Kind)
	}
	width := uint64(4)
	if reloc.Kind == RelocDataFuncAbs64 || reloc.Kind == RelocDataDataAbs64 {
		width = 8
	}
	locationSize := codeLen
	if reloc.Kind == RelocDataFuncDisp32 || reloc.Kind == RelocDataFuncAbs64 ||
		reloc.Kind == RelocDataDataAbs64 {
		locationSize = dataLen
	}
	if uint64(reloc.At)+width > uint64(locationSize) {
		return fmt.Errorf("relocation offset out of range for kind %d", reloc.Kind)
	}
	if reloc.Kind == RelocDataDisp32 || reloc.Kind == RelocDataAbs32 {
		if dataLen == 0 {
			return fmt.Errorf("data relocation in empty data section")
		}
		if uint64(reloc.Addend) >= uint64(dataLen) {
			return fmt.Errorf("data relocation addend out of range")
		}
	}
	if reloc.Kind == RelocDataFuncDisp32 || reloc.Kind == RelocDataFuncAbs64 {
		if codeLen == 0 || uint64(reloc.Addend) >= uint64(codeLen) {
			return fmt.Errorf("data-to-function relocation addend out of range")
		}
	}
	if reloc.Kind == RelocDataDataAbs64 {
		if dataLen == 0 || uint64(reloc.Addend) >= uint64(dataLen) {
			return fmt.Errorf("data-to-data relocation addend out of range")
		}
	}
	return nil
}

func readObjectBytes(r io.Reader, section string, n uint32) ([]byte, error) {
	if err := ensureObjectBytesAvailable(r, section, n); err != nil {
		return nil, err
	}
	buf := make([]byte, int(n))
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, fmt.Errorf("truncated object %s: %w", section, err)
	}
	return buf, nil
}

func ensureObjectBytesAvailable(r io.Reader, section string, n uint32) error {
	if uint64(n) > uint64(maxObjectInt()) {
		return fmt.Errorf("object %s too large: %d bytes", section, n)
	}
	if rem, ok := objectRemainingBytes(r); ok && uint64(n) > uint64(rem) {
		return fmt.Errorf(
			"truncated object %s: declared %d bytes, remaining %d",
			section,
			n,
			rem,
		)
	}
	return nil
}

func ensureObjectRecordTableAvailable(
	r io.Reader,
	table string,
	count uint32,
	minRecordBytes int,
) error {
	if count == 0 {
		return nil
	}
	if rem, ok := objectRemainingBytes(r); ok {
		minBytes := uint64(count) * uint64(minRecordBytes)
		if minBytes > uint64(rem) {
			return fmt.Errorf(
				"truncated object %s: declared %d records, remaining %d bytes",
				table,
				count,
				rem,
			)
		}
	}
	return nil
}

func checkedObjectCountCapacity(table string, count uint32) (int, error) {
	if uint64(count) > uint64(maxObjectInt()) {
		return 0, fmt.Errorf("object %s count too large: %d", table, count)
	}
	return int(count), nil
}

func objectRemainingBytes(r io.Reader) (int, bool) {
	lr, ok := r.(interface{ Len() int })
	if !ok {
		return 0, false
	}
	return lr.Len(), true
}

func minSymbolRecordBytes(version uint8) int {
	if version >= 7 {
		return 2 + 4 + 1 + 4 + 4 + 1 + 1
	}
	if version >= 6 {
		return 2 + 4 + 1 + 4 + 4 + 1
	}
	if version >= 4 {
		return 2 + 4 + 1 + 4 + 4
	}
	return 2 + 4
}

const minRelocRecordBytes = 1 + 4 + 2 + 4

func maxObjectInt() int {
	return int(^uint(0) >> 1)
}

func writeU8(w io.Writer, v uint8) error {
	return binary.Write(w, binary.LittleEndian, v)
}

func writeBool(w io.Writer, v bool) error {
	if v {
		return writeU8(w, 1)
	}
	return writeU8(w, 0)
}

func writeU32(w io.Writer, v uint32) error {
	return binary.Write(w, binary.LittleEndian, v)
}

func readU8(r io.Reader) (uint8, error) {
	var v uint8
	if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
		return 0, err
	}
	return v, nil
}

func readBool(r io.Reader) (bool, error) {
	v, err := readU8(r)
	if err != nil {
		return false, err
	}
	switch v {
	case 0:
		return false, nil
	case 1:
		return true, nil
	default:
		return false, fmt.Errorf("invalid bool value %d", v)
	}
}

func readU32(r io.Reader) (uint32, error) {
	var v uint32
	if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
		return 0, err
	}
	return v, nil
}

func writeString(w io.Writer, s string) error {
	if len(s) > 0xFFFF {
		return fmt.Errorf("string too long")
	}
	if err := binary.Write(w, binary.LittleEndian, uint16(len(s))); err != nil {
		return err
	}
	_, err := w.Write([]byte(s))
	return err
}

func readString(r io.Reader) (string, error) {
	var n uint16
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return "", err
	}
	if n == 0 {
		return "", nil
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}
