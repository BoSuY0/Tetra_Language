package tobj

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"tetra_language/compiler/internal/debuginfo"
	"tetra_language/compiler/internal/entryledger/capture"
)

const (
	objectMagic   = "TOBJ"
	objectVersion = 10

	ObjectFormatIdentityV8 = "TOBJ-v8"
	ObjectFormatIdentityV9 = "TOBJ-v9"

	ContractDigestPrefix = "sha256:"

	MemoryPlanSchemaV2     = "tetra.memory-plan.v2"
	MemoryLoweringSchemaV2 = "tetra.memory-lowering.v2"

	maxSignatureSlotValue = int64(^uint32(0))
)

type Object struct {
	Version              uint8
	Target               string
	Module               string
	CompilerVersion      string
	PublicAPIHash        string
	MemoryPlanSchema     string
	MemoryPlanDigest     string
	MemoryLoweringSchema string
	MemoryLoweringDigest string
	// CodegenCacheVariant binds the sealed target-feature selection used to
	// produce this object. EmittedISARequirement records the strongest typed
	// x64 instruction tier emitted into the object.
	CodegenCacheVariant   string
	EmittedISARequirement string
	// RequirementProfile is the validated typed-IR handoff serialized as the
	// closed TOBJ v9 object-contract table.
	RequirementProfile *ObjectRequirementProfileV1
	SrcHash            [32]byte
	WorldSigHash       [32]byte
	Code               []byte
	RData              []byte
	// RDataAlign is the required base alignment of RData: a power of two up to
	// SectionAlignmentMax, or zero for SectionAlignmentDefault.
	RDataAlign uint32
	Data       []byte
	// BSSBytes is the size of the zero-initialized NOBITS section. The linker
	// reserves it without storing any bytes in the artifact.
	BSSBytes uint32
	// BSSAlign is the required base alignment of the NOBITS section with the
	// same encoding as RDataAlign.
	BSSAlign uint32
	Symbols  []Symbol
	Relocs   []Reloc
	// DebugFunctions is an in-memory sidecar for the Linux executable linker.
	// It is never serialized into, or trusted as evidence by, the TOBJ format.
	DebugFunctions []debuginfo.Function
	// NativeLayout is used by the ELF writer before TOBJ serialization.
	NativeLayout []NativePlacement `json:"-"`
}

type NativePlacement struct {
	Name     string
	Section  string
	Align    uint32
	Size     uint32
	Weak     bool
	Retain   bool
	ReadOnly bool
}

// SectionAlignmentDefault applies when an object declares no alignment for
// its read-only data or NOBITS section. SectionAlignmentMax bounds any
// declared alignment.
const (
	SectionAlignmentDefault = 16
	SectionAlignmentMax     = 4096
)

// SectionAlignment resolves a declared section alignment to its effective
// byte alignment. Zero selects the default; any other value must be a power
// of two no greater than SectionAlignmentMax.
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

type SymbolSectionV1 uint8

const (
	SymbolSectionCodeV1  SymbolSectionV1 = 1
	SymbolSectionRDataV1 SymbolSectionV1 = 2
	SymbolSectionDataV1  SymbolSectionV1 = 3
)

type Symbol struct {
	Name              string
	Section           SymbolSectionV1
	NativeExport      bool `json:",omitempty"`
	Offset            uint32
	HasSignature      bool
	ParamSlots        int
	ReturnSlots       int
	HasContractDigest bool
	ContractDigest    [32]byte
	HasCallABIDigest  bool
	CallABIDigest     [32]byte
}

// Bit 7 of the wire section byte identifies a C entry adapter. The low bits
// continue to encode the section. Existing objects leave this bit clear.
const symbolNativeExport = 0x80

type RelocKind uint8

const (
	RelocCallRel32      RelocKind = 1
	RelocIATDisp32      RelocKind = 2
	RelocFuncAddrDisp32 RelocKind = 4
	RelocDataAbs32      RelocKind = 5
	RelocFuncAddrAbs32  RelocKind = 6
	RelocRDataDisp32    RelocKind = 7
	RelocDataDisp32     RelocKind = 8
	// RelocImportCallRel32 is a direct call to a versioned, trusted dynamic
	// import identity. It is emitted only by the trusted native loader; ordinary
	// Tetra code cannot author external imports.
	RelocImportCallRel32 RelocKind = 9
	// RelocDataFuncDisp32 patches a PC-relative function address stored in Data.
	RelocDataFuncDisp32 RelocKind = 10
	// RelocDataFuncAbs64 patches an absolute function address stored in Data.
	RelocDataFuncAbs64 RelocKind = 11
	// RelocDataDataAbs64 patches an absolute data address stored in Data.
	RelocDataDataAbs64 RelocKind = 12
	// RelocBSSDisp32 patches a PC-relative displacement in Code to the NOBITS
	// section of the same object. Its addend is the byte offset in that section.
	RelocBSSDisp32 RelocKind = 13
	// C relocations are unprivileged native linker references, without any
	// trusted runtime import identity or implicit authority.
	RelocCCallRel32 RelocKind = 14
	RelocCGOTDisp32 RelocKind = 15
	// These relocations are consumed by the system ELF object writer.
	RelocCAddrDisp32   RelocKind = 16
	RelocFuncAddrAbs64 RelocKind = 17
	RelocCAddrAbs64    RelocKind = 18
	RelocRDataAbs64    RelocKind = 19
	RelocDataAbs64     RelocKind = 20
	RelocCJumpRel32    RelocKind = 21
	// RelocDarwinGOTCallDisp32 names the libSystem slot at a RIP-relative call.
	RelocDarwinGOTCallDisp32 RelocKind = 22
)

type Reloc struct {
	Kind   RelocKind
	At     uint32
	Name   string
	Addend uint32
}

func WriteObject(path string, obj *Object) error {
	raw, err := MarshalObject(obj)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// MarshalObject returns the canonical TOBJ v9 wire image without introducing
// a filesystem boundary. Runtime trust authenticates this exact image.
func MarshalObject(obj *Object) ([]byte, error) {
	var image bytes.Buffer
	if err := writeObject(&image, obj); err != nil {
		return nil, err
	}
	return image.Bytes(), nil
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
	capture.Read(path, data, err)
	if err != nil {
		return nil, err
	}
	return ParseObject(data)
}

// ParseObject strictly parses one bounded TOBJ v9 wire image and rejects any
// trailing byte. Deserialization always returns an ordinary object.
func ParseObject(raw []byte) (*Object, error) {
	return readObject(bytes.NewReader(raw))
}

// writeObject validates obj and writes its wire image to out piece by piece, in
// the order of the format. After an error out holds an incomplete image.
func writeObject(out objectWireOutput, obj *Object) error {
	if obj == nil {
		return fmt.Errorf("missing object")
	}
	if obj.Version != 0 && obj.Version != objectVersion {
		return fmt.Errorf("%s: got version %d", StaleObjectRebuildRequiredDiagnosticV1, obj.Version)
	}
	if obj.RequirementProfile == nil {
		return fmt.Errorf("missing object contract table")
	}
	if err := validateObjectStrings(obj); err != nil {
		return err
	}
	if err := validateObjectReservedNames(obj); err != nil {
		return err
	}
	if err := ValidateCodegenCacheVariantAttestation(obj.CodegenCacheVariant); err != nil {
		return err
	}
	if err := ValidateEmittedISARequirementAttestation(obj.EmittedISARequirement); err != nil {
		return err
	}
	profile := CloneObjectRequirementProfileV1(*obj.RequirementProfile)
	if profile.Target != obj.Target {
		return fmt.Errorf(
			"object contract table target mismatch: profile %q object %q",
			profile.Target,
			obj.Target,
		)
	}
	if err := ValidateObjectRequirementProfileV1(profile); err != nil {
		return err
	}
	if len(profile.Rows) > 64 {
		return fmt.Errorf("object contract table row count %d exceeds 64", len(profile.Rows))
	}
	if err := validateSectionLayout(sectionLayout{
		rdataLen:   len(obj.RData),
		rdataAlign: obj.RDataAlign,
		bssLen:     int(obj.BSSBytes),
		bssAlign:   obj.BSSAlign,
	}); err != nil {
		return err
	}
	if err := validateSymbolTable(obj.Symbols, len(obj.Code), len(obj.RData), len(obj.Data)); err != nil {
		return err
	}
	if err := checkedSectionLengths(obj); err != nil {
		return err
	}

	if image, keeps := out.(objectWireImage); keeps {
		image.Grow(objectWireSize(obj, len(profile.Rows)))
	}
	if _, err := out.Write([]byte(objectMagic)); err != nil {
		return err
	}
	if err := writeU8(out, objectVersion); err != nil {
		return err
	}
	if err := writeString(out, obj.Target); err != nil {
		return err
	}
	if err := writeString(out, obj.Module); err != nil {
		return err
	}
	if _, err := out.Write(obj.SrcHash[:]); err != nil {
		return err
	}
	if _, err := out.Write(obj.WorldSigHash[:]); err != nil {
		return err
	}
	if err := writeString(out, obj.CompilerVersion); err != nil {
		return err
	}
	if err := writeString(out, obj.PublicAPIHash); err != nil {
		return err
	}
	if err := writeString(out, obj.MemoryPlanSchema); err != nil {
		return err
	}
	if err := writeString(out, obj.MemoryPlanDigest); err != nil {
		return err
	}
	if err := writeString(out, obj.MemoryLoweringSchema); err != nil {
		return err
	}
	if err := writeString(out, obj.MemoryLoweringDigest); err != nil {
		return err
	}
	if err := writeString(out, obj.CodegenCacheVariant); err != nil {
		return err
	}
	if err := writeString(out, obj.EmittedISARequirement); err != nil {
		return err
	}
	for out.Len()%8 != 0 {
		if err := writeU8(out, 0); err != nil {
			return err
		}
	}
	if err := writeU32(out, uint32(len(profile.Rows))); err != nil {
		return err
	}
	if err := writeU32(out, 0); err != nil {
		return err
	}
	if err := writeU64(out, uint64(profile.Requirements)); err != nil {
		return err
	}
	for _, row := range profile.Rows {
		if err := writeU32(out, uint32(row.Kind)); err != nil {
			return err
		}
		if err := writeU32(out, 0); err != nil {
			return err
		}
		if _, err := out.Write(row.Digest[:]); err != nil {
			return err
		}
	}
	if err := writeU32(out, uint32(len(obj.Code))); err != nil {
		return err
	}
	if _, err := out.Write(obj.Code); err != nil {
		return err
	}
	if err := writeU32(out, uint32(len(obj.RData))); err != nil {
		return err
	}
	if _, err := out.Write(obj.RData); err != nil {
		return err
	}
	if err := writeU32(out, uint32(len(obj.Data))); err != nil {
		return err
	}
	if _, err := out.Write(obj.Data); err != nil {
		return err
	}
	if err := writeU32(out, obj.RDataAlign); err != nil {
		return err
	}
	if err := writeU32(out, obj.BSSBytes); err != nil {
		return err
	}
	if err := writeU32(out, obj.BSSAlign); err != nil {
		return err
	}
	if err := writeU32(out, uint32(len(obj.Symbols))); err != nil {
		return err
	}
	for _, sym := range obj.Symbols {
		if err := writeString(out, sym.Name); err != nil {
			return err
		}
		section := uint8(sym.Section)
		if sym.NativeExport {
			section |= symbolNativeExport
		}
		if err := writeU8(out, section); err != nil {
			return err
		}
		if err := writeU32(out, sym.Offset); err != nil {
			return err
		}
		if err := writeBool(out, sym.HasSignature); err != nil {
			return err
		}
		if err := writeU32(out, uint32(sym.ParamSlots)); err != nil {
			return err
		}
		if err := writeU32(out, uint32(sym.ReturnSlots)); err != nil {
			return err
		}
		if err := writeBool(out, sym.HasContractDigest); err != nil {
			return err
		}
		if sym.HasContractDigest {
			if _, err := out.Write(sym.ContractDigest[:]); err != nil {
				return err
			}
		}
		if err := writeBool(out, sym.HasCallABIDigest); err != nil {
			return err
		}
		if sym.HasCallABIDigest {
			if _, err := out.Write(sym.CallABIDigest[:]); err != nil {
				return err
			}
		}
	}
	if err := writeU32(out, uint32(len(obj.Relocs))); err != nil {
		return err
	}
	for _, reloc := range obj.Relocs {
		err := validateRelocRecord(
			reloc, len(obj.Code), len(obj.RData), len(obj.Data), int(obj.BSSBytes),
		)
		if err != nil {
			return err
		}
		if err := writeU8(out, uint8(reloc.Kind)); err != nil {
			return err
		}
		if err := writeU32(out, reloc.At); err != nil {
			return err
		}
		if err := writeString(out, reloc.Name); err != nil {
			return err
		}
		if err := writeU32(out, reloc.Addend); err != nil {
			return err
		}
	}
	return nil
}

func readObject(r io.Reader) (*Object, error) {
	startRemaining, hasLength := objectRemainingBytes(r)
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
	if version != objectVersion {
		if version > objectVersion {
			return nil, fmt.Errorf(
				"unsupported future object version %d (max %d)",
				version,
				objectVersion,
			)
		}
		return nil, fmt.Errorf("%s: got version %d", StaleObjectRebuildRequiredDiagnosticV1, version)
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
	compilerVersion, err := readString(r)
	if err != nil {
		return nil, err
	}
	publicAPIHash, err := readString(r)
	if err != nil {
		return nil, err
	}
	memoryPlanSchema, err := readString(r)
	if err != nil {
		return nil, err
	}
	memoryPlanDigest, err := readString(r)
	if err != nil {
		return nil, err
	}
	memoryLoweringSchema, err := readString(r)
	if err != nil {
		return nil, err
	}
	memoryLoweringDigest, err := readString(r)
	if err != nil {
		return nil, err
	}
	codegenCacheVariant, err := readString(r)
	if err != nil {
		return nil, err
	}
	if err := ValidateCodegenCacheVariantAttestation(codegenCacheVariant); err != nil {
		return nil, err
	}
	emittedISARequirement, err := readString(r)
	if err != nil {
		return nil, err
	}
	if err := ValidateEmittedISARequirementAttestation(emittedISARequirement); err != nil {
		return nil, err
	}
	if !hasLength {
		return nil, fmt.Errorf("TOBJ v9 reader requires bounded input")
	}
	remaining, _ := objectRemainingBytes(r)
	consumed := startRemaining - remaining
	padding := (8 - consumed%8) % 8
	if padding != 0 {
		pad := make([]byte, padding)
		if _, err := io.ReadFull(r, pad); err != nil {
			return nil, fmt.Errorf("truncated object contract-table padding: %w", err)
		}
		if !bytes.Equal(pad, make([]byte, padding)) {
			return nil, fmt.Errorf("object contract-table padding must be zero")
		}
	}
	rowCount, err := readU32(r)
	if err != nil {
		return nil, fmt.Errorf("read object contract table row count: %w", err)
	}
	if rowCount > 64 {
		return nil, fmt.Errorf("object contract table row count %d exceeds 64", rowCount)
	}
	reserved, err := readU32(r)
	if err != nil {
		return nil, fmt.Errorf("read object contract table reserved: %w", err)
	}
	if reserved != 0 {
		return nil, fmt.Errorf("object contract table reserved field is nonzero")
	}
	requirementBits, err := readU64(r)
	if err != nil {
		return nil, fmt.Errorf("read object contract table requirements: %w", err)
	}
	if ObjectRequirementV1(requirementBits)&^objectRequirementKnownMaskV1 != 0 {
		return nil, fmt.Errorf("object contract table has unknown requirement bits")
	}
	if err := ensureObjectRecordTableAvailable(r, "contract table", rowCount, 40); err != nil {
		return nil, err
	}
	rows := make([]ObjectRequirementRowIdentityV1, 0, int(rowCount))
	var previous ObjectContractKindV1
	for i := uint32(0); i < rowCount; i++ {
		kindRaw, err := readU32(r)
		if err != nil {
			return nil, fmt.Errorf("read object contract row %d kind: %w", i, err)
		}
		kind := ObjectContractKindV1(kindRaw)
		if kind < ObjectContractScalarSourceV1 || kind > ObjectContractPrivacyCallABIV1 {
			return nil, fmt.Errorf("object contract table has unknown contract kind %d", kind)
		}
		if i != 0 && kind <= previous {
			return nil, fmt.Errorf("object contract table kinds are not strictly increasing")
		}
		flags, err := readU32(r)
		if err != nil {
			return nil, fmt.Errorf("read object contract row %d flags: %w", i, err)
		}
		if flags != 0 {
			return nil, fmt.Errorf("object contract row %d flags are nonzero", i)
		}
		var digest [32]byte
		if _, err := io.ReadFull(r, digest[:]); err != nil {
			return nil, fmt.Errorf("read object contract row %d digest: %w", i, err)
		}
		if digest == [32]byte{} {
			return nil, fmt.Errorf("object contract row %d has zero digest", i)
		}
		wantDigest, err := objectContractDigestV1(target, kind)
		if err != nil {
			return nil, err
		}
		if digest != wantDigest {
			return nil, fmt.Errorf("object contract row kind %d digest mismatch", kind)
		}
		rows = append(rows, ObjectRequirementRowIdentityV1{Kind: kind, Digest: digest})
		previous = kind
	}
	profile := ObjectRequirementProfileV1{
		Schema: ObjectRequirementProfileSchemaV1, Target: target,
		Requirements: ObjectRequirementV1(requirementBits), Rows: rows,
	}
	if err := ValidateObjectRequirementProfileV1(profile); err != nil {
		return nil, err
	}
	codeLen, err := readU32(r)
	if err != nil {
		return nil, err
	}
	code, err := readObjectBytes(r, "code section", codeLen)
	if err != nil {
		return nil, err
	}
	rdataLen, err := readU32(r)
	if err != nil {
		return nil, err
	}
	rdata, err := readObjectBytes(r, "rdata section", rdataLen)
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
	rdataAlign, err := readU32(r)
	if err != nil {
		return nil, err
	}
	bssBytes, err := readU32(r)
	if err != nil {
		return nil, err
	}
	bssAlign, err := readU32(r)
	if err != nil {
		return nil, err
	}
	if err := validateSectionLayout(sectionLayout{
		rdataLen:   len(rdata),
		rdataAlign: rdataAlign,
		bssLen:     int(bssBytes),
		bssAlign:   bssAlign,
	}); err != nil {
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
		sectionRaw, err := readU8(r)
		if err != nil {
			return nil, err
		}
		offset, err := readU32(r)
		if err != nil {
			return nil, err
		}
		sym := Symbol{
			Name: name, Section: SymbolSectionV1(sectionRaw &^ symbolNativeExport), Offset: offset,
			NativeExport: sectionRaw&symbolNativeExport != 0,
		}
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
		symbols = append(symbols, sym)
	}
	if err := validateSymbolTable(symbols, len(code), len(rdata), len(data)); err != nil {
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
		if err := validateRelocRecord(
			reloc, len(code), len(rdata), len(data), int(bssBytes),
		); err != nil {
			return nil, err
		}
		relocs = append(relocs, reloc)
	}
	if rem, ok := objectRemainingBytes(r); ok && rem != 0 {
		return nil, fmt.Errorf("trailing bytes after TOBJ v9 relocation table")
	}
	obj := &Object{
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
		RequirementProfile:    &profile,
		SrcHash:               srcHash,
		WorldSigHash:          worldSig,
		Code:                  code,
		RData:                 rdata,
		RDataAlign:            rdataAlign,
		Data:                  data,
		BSSBytes:              bssBytes,
		BSSAlign:              bssAlign,
		Symbols:               symbols,
		Relocs:                relocs,
	}
	if err := validateObjectStrings(obj); err != nil {
		return nil, err
	}
	if err := validateObjectReservedNames(obj); err != nil {
		return nil, err
	}
	return obj, nil
}

const (
	EmittedISARequirementPortable     = "portable"
	EmittedISARequirementIntelAVX2    = "intel_avx2"
	EmittedISARequirementIntelAVX512F = "intel_avx512f"
)

// ValidateEmittedISARequirementAttestation accepts only requirements emitted
// by typed x64 emitter methods. Empty denotes a legacy or opaque object.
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
// for a codegen variant. Empty denotes a legacy or opaque object.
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

func validateSymbolTable(symbols []Symbol, codeLen, rdataLen, dataLen int) error {
	seen := make(map[string]Symbol, len(symbols))
	for _, sym := range symbols {
		if err := validateSymbolRecord(sym, codeLen, rdataLen, dataLen); err != nil {
			return err
		}
		first, exists := seen[sym.Name]
		if !exists {
			seen[sym.Name] = sym
			continue
		}
		if first.HasContractDigest && sym.HasContractDigest &&
			first.ContractDigest != sym.ContractDigest {
			return fmt.Errorf("conflicting contract digest for symbol %q", sym.Name)
		}
		if first.HasCallABIDigest && sym.HasCallABIDigest &&
			first.CallABIDigest != sym.CallABIDigest {
			return fmt.Errorf("conflicting call ABI digest for symbol %q", sym.Name)
		}
		return fmt.Errorf("duplicate symbol %q", sym.Name)
	}
	return nil
}

func validateSymbolRecord(sym Symbol, codeLen, rdataLen, dataLen int) error {
	if sym.Name == "" {
		return fmt.Errorf("empty symbol name")
	}
	sectionLen := 0
	switch sym.Section {
	case SymbolSectionCodeV1:
		sectionLen = codeLen
	case SymbolSectionRDataV1:
		sectionLen = rdataLen
	case SymbolSectionDataV1:
		sectionLen = dataLen
	default:
		return fmt.Errorf("invalid symbol section %d for %q", sym.Section, sym.Name)
	}
	if uint64(sym.Offset) >= uint64(sectionLen) {
		return fmt.Errorf("symbol offset out of range for %q", sym.Name)
	}
	if sym.NativeExport && (sym.Section != SymbolSectionCodeV1 || !ValidCLinkName(sym.Name)) {
		return fmt.Errorf("invalid C export %q", sym.Name)
	}
	if sym.Section != SymbolSectionCodeV1 &&
		(sym.HasSignature || sym.ParamSlots != 0 || sym.ReturnSlots != 0) {
		return fmt.Errorf("non-Code symbol %q has call signature metadata", sym.Name)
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

func validateObjectStrings(obj *Object) error {
	if obj.Target == "" {
		return fmt.Errorf("empty object target")
	}
	fields := []struct {
		name  string
		value string
	}{
		{"target", obj.Target},
		{"module", obj.Module},
		{"compiler version", obj.CompilerVersion},
		{"public API hash", obj.PublicAPIHash},
		{"memory plan schema", obj.MemoryPlanSchema},
		{"memory plan digest", obj.MemoryPlanDigest},
		{"memory lowering schema", obj.MemoryLoweringSchema},
		{"memory lowering digest", obj.MemoryLoweringDigest},
		{"codegen cache variant", obj.CodegenCacheVariant},
		{"emitted ISA requirement", obj.EmittedISARequirement},
	}
	for _, field := range fields {
		if err := validateWireString(field.value); err != nil {
			return fmt.Errorf("invalid object %s: %w", field.name, err)
		}
	}
	for _, sym := range obj.Symbols {
		if err := validateWireString(sym.Name); err != nil {
			return fmt.Errorf("invalid object symbol name: %w", err)
		}
	}
	for _, reloc := range obj.Relocs {
		if err := validateWireString(reloc.Name); err != nil {
			return fmt.Errorf("invalid object relocation name: %w", err)
		}
	}
	return nil
}

func validateObjectReservedNames(obj *Object) error {
	fields := []string{
		obj.Target,
		obj.Module,
		obj.CompilerVersion,
		obj.PublicAPIHash,
		obj.MemoryPlanSchema,
		obj.MemoryPlanDigest,
		obj.MemoryLoweringSchema,
		obj.MemoryLoweringDigest,
		obj.CodegenCacheVariant,
		obj.EmittedISARequirement,
	}
	lifecycleProvider := MayDefineLifecycleSymbolsV1(obj.Module)
	for _, value := range fields {
		if IsLifecycleReservedSymbolV1(value) && !lifecycleProvider {
			return fmt.Errorf("ordinary TOBJ names reserved lifecycle symbol %q", value)
		}
	}
	for _, sym := range obj.Symbols {
		if IsLifecycleReservedSymbolV1(sym.Name) && !lifecycleProvider {
			return fmt.Errorf("ordinary TOBJ defines reserved lifecycle symbol %q", sym.Name)
		}
		if sym.Name == ObjectContractUnionSymbolV1 {
			return fmt.Errorf("ordinary TOBJ defines reserved object-contract union symbol")
		}
		if _, ok := ParseObjectContractKindSymbolV1(sym.Name); ok {
			return fmt.Errorf("ordinary TOBJ defines reserved object-contract kind symbol %q", sym.Name)
		}
	}
	for _, reloc := range obj.Relocs {
		if IsLifecycleReservedSymbolV1(reloc.Name) && !lifecycleProvider {
			return fmt.Errorf("ordinary TOBJ relocates reserved lifecycle symbol %q", reloc.Name)
		}
	}
	return nil
}

func checkedSectionLengths(obj *Object) error {
	const max = uint64(^uint32(0))
	for _, section := range []struct {
		name string
		size int
	}{
		{"Code", len(obj.Code)},
		{"RData", len(obj.RData)},
		{"Data", len(obj.Data)},
		{"symbols", len(obj.Symbols)},
		{"relocations", len(obj.Relocs)},
	} {
		if section.size < 0 || uint64(section.size) > max {
			return fmt.Errorf("object %s extent exceeds u32", section.name)
		}
	}
	return nil
}

type sectionLayout struct {
	rdataLen   int
	rdataAlign uint32
	bssLen     int
	bssAlign   uint32
}

// validateSectionLayout proves the declared section alignments are legal and
// that no alignment is declared for an absent section.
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

func validateRelocRecord(reloc Reloc, codeLen, rdataLen, dataLen, bssLen int) error {
	switch reloc.Kind {
	case RelocCallRel32, RelocImportCallRel32:
		if reloc.Name == "" {
			return fmt.Errorf("call relocation with empty symbol name")
		}
		if reloc.Addend != 0 {
			return fmt.Errorf("call relocation addend must be zero")
		}
	case RelocCCallRel32, RelocCGOTDisp32:
		if !ValidCLinkName(reloc.Name) || reloc.Addend != 0 {
			return fmt.Errorf("invalid C relocation symbol or addend")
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
	case RelocDarwinGOTCallDisp32:
		entry, ok := strings.CutPrefix(reloc.Name, "_")
		if !ok || !ValidCLinkName(entry) || reloc.Addend != 0 {
			return fmt.Errorf("invalid Darwin GOT call symbol or addend")
		}
	case RelocRDataDisp32:
		if reloc.Name == ObjectContractUnionSymbolV1 && reloc.Addend != 0 {
			return fmt.Errorf("fixed object-contract union row addend is forbidden")
		}
		if kind, ok := ParseObjectContractKindSymbolV1(reloc.Name); ok {
			if kind < ObjectContractScalarSourceV1 || kind > ObjectContractPrivacyCallABIV1 ||
				reloc.Addend > 31 {
				return fmt.Errorf("reserved object-contract kind relocation addend out of range")
			}
		}
	case RelocDataDisp32:
		// Empty names target the current object. Named targets are resolved only
		// against symbols in the mutable Data namespace by the linker.
	case RelocDataAbs32:
		if reloc.Name != "" {
			return fmt.Errorf("data relocation symbol name must be empty")
		}
	case RelocDataFuncDisp32, RelocDataFuncAbs64, RelocDataDataAbs64:
		if reloc.Name != "" {
			return fmt.Errorf("data-to-function relocation symbol name must be empty")
		}
	case RelocBSSDisp32:
		if reloc.Name != "" {
			return fmt.Errorf("NOBITS relocation symbol name must be empty")
		}
		if bssLen == 0 || uint64(reloc.Addend) >= uint64(bssLen) {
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
	if reloc.Kind == RelocRDataDisp32 && reloc.Name == "" {
		if rdataLen == 0 {
			return fmt.Errorf("rdata relocation in empty rdata section")
		}
		if uint64(reloc.Addend) >= uint64(rdataLen) {
			return fmt.Errorf("rdata relocation addend out of range")
		}
	}
	if (reloc.Kind == RelocDataDisp32 && reloc.Name == "") || reloc.Kind == RelocDataAbs32 {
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
	if version >= 8 {
		return 2 + 1 + 4 + 1 + 4 + 4 + 1 + 1
	}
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

func writeU64(w io.Writer, v uint64) error {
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

func readU64(r io.Reader) (uint64, error) {
	var v uint64
	if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
		return 0, err
	}
	return v, nil
}

func writeString(w io.Writer, s string) error {
	if err := validateWireString(s); err != nil {
		return err
	}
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
	s := string(buf)
	if err := validateWireString(s); err != nil {
		return "", err
	}
	return s, nil
}

func validateWireString(s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("wire string is not valid UTF-8")
	}
	if strings.IndexByte(s, 0) >= 0 {
		return fmt.Errorf("wire string contains NUL")
	}
	return nil
}
