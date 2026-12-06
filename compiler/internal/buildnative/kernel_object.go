package buildnative

import (
	"bytes"
	"debug/elf"
	"fmt"

	"tetra_language/compiler/internal/buildapi"
)

func validateKernelObject(raw []byte, opt buildapi.BuildOptions) error {
	obj, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if obj.Type != elf.ET_REL || obj.Class != elf.ELFCLASS64 || obj.Machine != elf.EM_X86_64 ||
		obj.Data != elf.ELFDATA2LSB || obj.Entry != 0 || len(obj.Progs) != 0 {
		return fmt.Errorf("kernel object must be a little-endian x86-64 ELF relocatable")
	}
	opt.NoRedZone, opt.NoSSE = true, true
	for _, sec := range obj.Sections {
		if sec.Type == elf.SHT_DYNAMIC || sec.Name == ".interp" || sec.Flags&elf.SHF_TLS != 0 {
			return fmt.Errorf("kernel object contains a userland section %s", sec.Name)
		}
		if sec.Flags&elf.SHF_EXECINSTR != 0 {
			code, err := sec.Data()
			if err != nil {
				return err
			}
			if err := ValidateFreestandingCode(code, 64, opt); err != nil {
				return fmt.Errorf("kernel section %s: %w", sec.Name, err)
			}
		}
		if sec.Type == elf.SHT_REL {
			return fmt.Errorf("kernel object needs x86-64 RELA relocations")
		}
		if sec.Type == elf.SHT_RELA {
			if err := validateKernelRelocations(obj, sec); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateKernelRelocations(obj *elf.File, sec *elf.Section) error {
	const entry = 24
	if sec.Entsize != entry || sec.Info == 0 || int(sec.Info) >= len(obj.Sections) ||
		int(sec.Link) >= len(obj.Sections) || obj.Sections[sec.Link].Type != elf.SHT_SYMTAB {
		return fmt.Errorf("invalid kernel relocation section %s", sec.Name)
	}
	raw, err := sec.Data()
	if err != nil || len(raw)%entry != 0 {
		return fmt.Errorf("invalid kernel relocations in %s", sec.Name)
	}
	for off := 0; off < len(raw); off += entry {
		at := obj.ByteOrder.Uint64(raw[off:])
		typ := elf.R_X86_64(obj.ByteOrder.Uint32(raw[off+8:]))
		switch typ {
		case elf.R_X86_64_PC32, elf.R_X86_64_PLT32, elf.R_X86_64_32S:
		default:
			return fmt.Errorf("kernel section %s uses unsupported relocation %s", sec.Name, typ)
		}
		if size := obj.Sections[sec.Info].Size; size < 4 || at > size-4 {
			return fmt.Errorf("kernel section %s has an out-of-bounds relocation", sec.Name)
		}
	}
	return nil
}
