package seccompc

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ResolveManifestRoleBytes independently resolves one callsite-manifest role
// against the exact supplied ELF bytes. It never opens ELFOwner.Path.
func ResolveManifestRoleBytes(
	template *Template,
	bundle *Bundle,
	role ManifestRole,
	elfRaw []byte,
) (*ResolvedPolicy, error) {
	if template == nil || bundle == nil || len(elfRaw) == 0 {
		return nil, errors.New("resolve manifest role inputs are absent")
	}
	elfSHA := sha256.Sum256(elfRaw)
	if hex.EncodeToString(elfSHA[:]) != role.ELFOwner.SHA256 {
		return nil, errors.New("final ELF digest mismatch")
	}
	loadBias, err := strconv.ParseUint(role.ELFOwner.LoadBias, 16, 64)
	if err != nil || fmt.Sprintf("%016x", loadBias) != role.ELFOwner.LoadBias {
		return nil, errors.New("ELF load bias is not canonical u64 hex")
	}
	elfFile, err := elf.NewFile(bytes.NewReader(elfRaw))
	if err != nil {
		return nil, err
	}
	defer elfFile.Close()
	if elfFile.Class != elf.ELFCLASS64 || elfFile.Data != elf.ELFDATA2LSB ||
		elfFile.Machine != elf.EM_X86_64 ||
		(elfFile.Type != elf.ET_EXEC && elfFile.Type != elf.ET_DYN) {
		return nil, errors.New("final ELF is not little-endian ELF64 x86-64 ET_EXEC/ET_DYN")
	}
	roleUpper := strings.ToUpper(role.Role)
	resolved := &ResolvedPolicy{
		Schema: ResolvedPolicySchema, ABI: 3, Target: Target,
		TemplateSHA256: hex.EncodeToString(bundle.TemplateSHA256[:]),
		Variant:        role.Variant,
		Role:           roleUpper,
		ELFSetSHA256:   role.ELFOwner.ELFSetSHA256,
		Sources:        cloneResolvedSourcesV3(role.Sources),
	}
	for _, callsite := range role.Callsites {
		definition := findTemplateCallsiteV3(template.Callsites, callsite.ID)
		if definition == nil || definition.Role != roleUpper ||
			definition.Symbol != callsite.Symbol ||
			definition.Section != callsite.Section ||
			definition.SyscallOffset != callsite.SyscallOffset {
			return nil, fmt.Errorf("manifest callsite %s does not match template", callsite.ID)
		}
		symbol, functionBytes, err := exactHiddenFunctionV3(
			elfFile,
			callsite.Symbol,
			callsite.Section,
		)
		if err != nil {
			return nil, err
		}
		offset, err := strconv.ParseUint(callsite.SyscallOffset, 16, 32)
		if err != nil {
			return nil, fmt.Errorf("callsite %s offset: %w", callsite.ID, err)
		}
		syscallAddress, postLabel, err := exactSyscallInFunctionV3(
			symbol,
			functionBytes,
			offset,
		)
		if err != nil {
			return nil, fmt.Errorf("callsite %s: %w", callsite.ID, err)
		}
		if err := rejectELFRelocationOverlapV3(elfFile, syscallAddress, postLabel); err != nil {
			return nil, fmt.Errorf("callsite %s: %w", callsite.ID, err)
		}
		postIP, err := checkedAddU64V3(loadBias, postLabel)
		if err != nil {
			return nil, fmt.Errorf("callsite %s post-IP: %w", callsite.ID, err)
		}
		resolved.Callsites = append(resolved.Callsites, ResolvedCallsite{
			ID:        callsite.ID,
			ELFSHA256: role.ELFOwner.SHA256,
			LoadBias:  role.ELFOwner.LoadBias,
			PostIP:    fmt.Sprintf("%016x", postIP),
			Opcode:    "0f05",
		})
	}
	sort.Slice(resolved.Callsites, func(left, right int) bool {
		return resolved.Callsites[left].ID < resolved.Callsites[right].ID
	})
	sort.Slice(resolved.Sources, func(left, right int) bool {
		return resolved.Sources[left].ID < resolved.Sources[right].ID
	})
	for _, artifact := range bundle.Programs {
		if artifact.Variant != role.Variant {
			continue
		}
		resolved.Programs = append(resolved.Programs, ResolvedProgram{
			Kind:             artifact.Kind,
			Profile:          artifact.Profile,
			SemanticIRSHA256: hex.EncodeToString(artifact.SemanticIRSHA256[:]),
			ObjectSHA256:     hex.EncodeToString(artifact.ObjectSHA256[:]),
		})
	}
	if err := ValidateResolvedPolicy(resolved, template, bundle); err != nil {
		return nil, err
	}
	return resolved, nil
}

func cloneResolvedSourcesV3(sources []ResolvedSource) []ResolvedSource {
	result := make([]ResolvedSource, len(sources))
	for index, source := range sources {
		result[index] = ResolvedSource{ID: source.ID, Rows: make([][]string, len(source.Rows))}
		for row := range source.Rows {
			result[index].Rows[row] = append([]string(nil), source.Rows[row]...)
		}
	}
	return result
}

func exactHiddenFunctionV3(file *elf.File, name, sectionName string) (elf.Symbol, []byte, error) {
	all := make([]elf.Symbol, 0)
	if symbols, err := file.Symbols(); err == nil {
		all = append(all, symbols...)
	} else if !errors.Is(err, elf.ErrNoSymbols) {
		return elf.Symbol{}, nil, fmt.Errorf("read static ELF symbols: %w", err)
	}
	if symbols, err := file.DynamicSymbols(); err == nil {
		all = append(all, symbols...)
	} else if !errors.Is(err, elf.ErrNoSymbols) {
		return elf.Symbol{}, nil, fmt.Errorf("read dynamic ELF symbols: %w", err)
	}
	var matches []elf.Symbol
	for _, symbol := range all {
		if symbol.Name == name && elf.ST_TYPE(symbol.Info) == elf.STT_FUNC &&
			elf.ST_VISIBILITY(symbol.Other) == elf.STV_HIDDEN {
			matches = append(matches, symbol)
		}
	}
	if len(matches) != 1 {
		return elf.Symbol{}, nil, fmt.Errorf(
			"ELF has %d exact hidden STT_FUNC symbols named %s",
			len(matches),
			name,
		)
	}
	symbol := matches[0]
	if symbol.Section == elf.SHN_UNDEF || int(symbol.Section) >= len(file.Sections) {
		return elf.Symbol{}, nil, fmt.Errorf("ELF function %s has an invalid section", name)
	}
	section := file.Sections[symbol.Section]
	sectionCount := 0
	for _, current := range file.Sections {
		if current.Name == sectionName {
			sectionCount++
		}
	}
	if sectionCount != 1 || section.Name != sectionName ||
		section.Type != elf.SHT_PROGBITS ||
		section.Flags&(elf.SHF_ALLOC|elf.SHF_EXECINSTR) != elf.SHF_ALLOC|elf.SHF_EXECINSTR {
		return elf.Symbol{}, nil, fmt.Errorf("ELF function %s section %s mismatch", name, sectionName)
	}
	sectionBytes, err := section.Data()
	if err != nil {
		return elf.Symbol{}, nil, fmt.Errorf("read ELF function %s section bytes: %w", name, err)
	}
	if symbol.Value < section.Addr {
		return elf.Symbol{}, nil, fmt.Errorf("ELF function %s begins before section", name)
	}
	offset := symbol.Value - section.Addr
	if symbol.Size < 2 || offset > uint64(len(sectionBytes)) ||
		symbol.Size > uint64(len(sectionBytes))-offset {
		return elf.Symbol{}, nil, fmt.Errorf("ELF function %s file range mismatch", name)
	}
	return symbol, append([]byte(nil), sectionBytes[offset:offset+symbol.Size]...), nil
}

func exactSyscallInFunctionV3(
	symbol elf.Symbol,
	functionBytes []byte,
	offset uint64,
) (uint64, uint64, error) {
	if offset > uint64(len(functionBytes)) || uint64(len(functionBytes))-offset < 2 ||
		!bytes.Equal(functionBytes[offset:offset+2], []byte{0x0f, 0x05}) {
		return 0, 0, errors.New("declared syscall offset is not exact 0f05")
	}
	opcodeCount := 0
	for index := 0; index+1 < len(functionBytes); index++ {
		if functionBytes[index] == 0x0f && functionBytes[index+1] == 0x05 {
			opcodeCount++
		}
	}
	if opcodeCount != 1 {
		return 0, 0, fmt.Errorf("function contains %d syscall opcodes, want one", opcodeCount)
	}
	syscallAddress, err := checkedAddU64V3(symbol.Value, offset)
	if err != nil {
		return 0, 0, fmt.Errorf("syscall address: %w", err)
	}
	postLabel, err := checkedAddU64V3(syscallAddress, 2)
	if err != nil {
		return 0, 0, fmt.Errorf("post label: %w", err)
	}
	return syscallAddress, postLabel, nil
}

func rejectELFRelocationOverlapV3(file *elf.File, syscallAddress, postLabel uint64) error {
	protectedEnd, err := checkedAddU64V3(postLabel, 1)
	if err != nil {
		return err
	}
	for _, section := range file.Sections {
		if section.Type != elf.SHT_REL && section.Type != elf.SHT_RELA {
			continue
		}
		raw, err := section.Data()
		if err != nil {
			return fmt.Errorf("read relocation section %s: %w", section.Name, err)
		}
		entryBytes := 16
		if section.Type == elf.SHT_RELA {
			entryBytes = 24
		}
		if len(raw)%entryBytes != 0 {
			return fmt.Errorf("relocation section %s has invalid extent", section.Name)
		}
		for offset := 0; offset < len(raw); offset += entryBytes {
			relocationOffset := binary.LittleEndian.Uint64(raw[offset : offset+8])
			relocationInfo := binary.LittleEndian.Uint64(raw[offset+8 : offset+16])
			typeID := elf.R_X86_64(elf.R_TYPE64(relocationInfo))
			if typeID == elf.R_X86_64_NONE {
				continue
			}
			width := x8664RelocationWidthV3(typeID)
			relocationEnd, err := checkedAddU64V3(relocationOffset, width)
			if err != nil {
				return fmt.Errorf("relocation section %s address overflow", section.Name)
			}
			if relocationOffset < protectedEnd && syscallAddress < relocationEnd {
				return fmt.Errorf("relocation %s overlaps syscall instruction or post label", typeID)
			}
		}
	}
	return nil
}

func x8664RelocationWidthV3(typeID elf.R_X86_64) uint64 {
	switch typeID {
	case elf.R_X86_64_8, elf.R_X86_64_PC8:
		return 1
	case elf.R_X86_64_16, elf.R_X86_64_PC16:
		return 2
	case elf.R_X86_64_PC32, elf.R_X86_64_GOT32, elf.R_X86_64_PLT32,
		elf.R_X86_64_GOTPCREL, elf.R_X86_64_32, elf.R_X86_64_32S,
		elf.R_X86_64_TLSGD, elf.R_X86_64_TLSLD, elf.R_X86_64_DTPOFF32,
		elf.R_X86_64_GOTTPOFF, elf.R_X86_64_TPOFF32, elf.R_X86_64_GOTPC32,
		elf.R_X86_64_SIZE32, elf.R_X86_64_GOTPC32_TLSDESC,
		elf.R_X86_64_PC32_BND, elf.R_X86_64_PLT32_BND,
		elf.R_X86_64_GOTPCRELX, elf.R_X86_64_REX_GOTPCRELX:
		return 4
	case elf.R_X86_64_TLSDESC:
		return 16
	default:
		return 8
	}
}

func checkedAddU64V3(values ...uint64) (uint64, error) {
	var total uint64
	for _, value := range values {
		if ^uint64(0)-total < value {
			return 0, errors.New("u64 addition overflow")
		}
		total += value
	}
	return total, nil
}

func findTemplateCallsiteV3(callsites []Callsite, id string) *Callsite {
	for index := range callsites {
		if callsites[index].ID == id {
			return &callsites[index]
		}
	}
	return nil
}
