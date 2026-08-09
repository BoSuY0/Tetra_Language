package runtimeobjecttrustvalidate

import (
	"bytes"
	"crypto/sha256"
	debugelf "debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"

	"tetra_language/compiler/internal/runtimeobjecttrust"
)

type elfFactsV1 struct {
	CapabilityUnion [32]byte
	SelectedEntries []selectedEntryFactV1
	InjectionSites  []injectionSiteFactV1
	Output          map[string]any
}

type lifecycleSymbolV1 struct {
	Name    string
	Section debugelf.SectionIndex
	Value   uint64
	Size    uint64
	Info    byte
	Other   byte
}

func validateELFV1(
	raw []byte,
	profileName string,
	bundle runtimeobjecttrust.EmbeddedBundleV1,
) (elfFactsV1, error) {
	var facts elfFactsV1
	if len(raw) == 0 || len(raw) > 256<<20 {
		return facts, fmt.Errorf("RTM2101 binary extent is invalid")
	}
	file, err := debugelf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return facts, fmt.Errorf("RTM2102 parse ELF: %w", err)
	}
	defer file.Close()
	if file.Class != debugelf.ELFCLASS64 || file.Data != debugelf.ELFDATA2LSB ||
		file.Machine != debugelf.EM_X86_64 || file.Type != debugelf.ET_EXEC {
		return facts, fmt.Errorf("RTM2103 binary is not canonical ELF64 little-endian x86-64 ET_EXEC")
	}
	if len(file.Progs) != 3 {
		return facts, fmt.Errorf("RTM2104 PT_LOAD cardinality %d, want 3", len(file.Progs))
	}
	wantProgramFlags := []debugelf.ProgFlag{
		debugelf.PF_R | debugelf.PF_X,
		debugelf.PF_R,
		debugelf.PF_R | debugelf.PF_W,
	}
	for index, program := range file.Progs {
		if program.Type != debugelf.PT_LOAD || program.Flags != wantProgramFlags[index] ||
			program.Align != 4096 || program.Vaddr != 0x400000+program.Off {
			return facts, fmt.Errorf("RTM2104 program header %d is not canonical", index)
		}
	}
	if file.Progs[0].Filesz != file.Progs[0].Memsz ||
		file.Progs[1].Filesz != file.Progs[1].Memsz ||
		file.Progs[2].Memsz < file.Progs[2].Filesz ||
		file.Progs[2].Memsz-file.Progs[2].Filesz != 536576 {
		return facts, fmt.Errorf("RTM2104 lifecycle PT_LOAD file/memory extent mismatch")
	}

	sections, err := lifecycleSectionsV1(file)
	if err != nil {
		return facts, err
	}
	symbols, err := lifecycleSymbolsV1(file)
	if err != nil {
		return facts, err
	}
	if err := validateLifecycleSectionAndSymbolLayoutV1(file, sections, symbols); err != nil {
		return facts, err
	}
	if err := rejectDynamicArtifactsV1(file); err != nil {
		return facts, err
	}

	profileID, err := profileIDV1(profileName)
	if err != nil {
		return facts, err
	}
	profileBytes, err := bytesForSymbolV1(file, sections, symbols["__tetra_memrt_lifecycle_profile_v1"])
	if err != nil {
		return facts, err
	}
	configurationBytes, err := bytesForSymbolV1(file, sections, symbols["__tetra_memrt_teardown_configuration_v3"])
	if err != nil {
		return facts, err
	}
	capabilityUnion, err := validateLifecycleRecordsV1(profileID, profileBytes, configurationBytes)
	if err != nil {
		return facts, err
	}
	facts.CapabilityUnion = capabilityUnion

	selected, sites, err := validateTrustedCodeV1(
		file,
		sections[".text"],
		symbols,
		profileID,
		bundle,
	)
	if err != nil {
		return facts, err
	}
	facts.SelectedEntries = selected
	facts.InjectionSites = sites

	sealCounts := map[uint32]int{}
	callCount := 0
	for _, site := range sites {
		if site.AccessClass == uint32(runtimeobjecttrust.AccessWholeVMAMprotectReadV1) {
			sealCounts[site.TargetKind]++
		}
		if site.AccessClass == uint32(runtimeobjecttrust.AccessFreezeTransactionCallV1) {
			callCount++
		}
	}
	if callCount != 1 || sealCounts[3] != 1 || sealCounts[5] != 1 || sealCounts[6] != 1 {
		return facts, fmt.Errorf("RTM2105 required lifecycle call/seal site cardinality mismatch")
	}
	binaryDigest := sha256.Sum256(raw)
	facts.Output = map[string]any{
		"binary_sha256":                           digestStringV1(binaryDigest),
		"code_permissions":                        "R-X",
		"configuration_alignment":                 64,
		"configuration_bytes":                     512,
		"configuration_permissions":               "R--",
		"control_initial_permissions":             "RW-",
		"control_logical_bytes":                   448,
		"control_page_extent_bytes":               4096,
		"control_tail_bytes":                      3648,
		"control_terminal_permissions":            "R--",
		"control_whole_vma_seal_site_count":       sealCounts[3],
		"data_permissions":                        "RW-",
		"evidence_initial_permissions":            "RW-",
		"evidence_logical_bytes":                  1344,
		"evidence_page_extent_bytes":              4096,
		"evidence_tail_bytes":                     2752,
		"evidence_terminal_permissions":           "R--",
		"evidence_whole_vma_seal_site_count":      sealCounts[5],
		"executable_lifecycle_alias_count":        0,
		"format":                                  "elf64-sysv",
		"freeze_helper_callsite_count":            callCount,
		"freeze_helper_ordinary_relocation_count": 0,
		"lifecycle_alias_count":                   0,
		"lifecycle_alignment":                     4096,
		"lifecycle_all_tails_zero":                true,
		"lifecycle_artifacts_present":             true,
		"lifecycle_copy_relocation_count":         0,
		"lifecycle_dynamic_relocation_count":      0,
		"lifecycle_dynamic_symbol_count":          0,
		"lifecycle_filesz_contribution":           0,
		"lifecycle_got_count":                     0,
		"lifecycle_hidden_symbol_count":           7,
		"lifecycle_memsz_contribution":            536576,
		"lifecycle_nobits_logical_bytes":          527168,
		"lifecycle_nobits_page_extent_bytes":      536576,
		"lifecycle_plt_count":                     0,
		"lifecycle_rdata_bytes":                   768,
		"lifecycle_section_type":                  "SHT_NOBITS",
		"lifecycle_symbol_count":                  7,
		"plan_initial_permissions":                "RW-",
		"plan_logical_bytes":                      525376,
		"plan_page_extent_bytes":                  528384,
		"plan_tail_bytes":                         3008,
		"plan_terminal_permissions":               "R--",
		"plan_whole_vma_seal_site_count":          sealCounts[6],
		"profile_alignment":                       64,
		"profile_bytes":                           256,
		"profile_permissions":                     "R--",
		"rdata_permissions":                       "R--",
		"verified_site_count":                     len(sites),
		"writable_profile_alias_count":            0,
	}
	return facts, nil
}

func lifecycleSectionsV1(file *debugelf.File) (map[string]*debugelf.Section, error) {
	want := map[string]struct {
		typeID debugelf.SectionType
		flags  debugelf.SectionFlag
		size   uint64
		align  uint64
	}{
		".text":                               {debugelf.SHT_PROGBITS, debugelf.SHF_ALLOC | debugelf.SHF_EXECINSTR, 0, 16},
		".rodata":                             {debugelf.SHT_PROGBITS, debugelf.SHF_ALLOC, 0, 64},
		".data":                               {debugelf.SHT_PROGBITS, debugelf.SHF_ALLOC | debugelf.SHF_WRITE, 0, 64},
		".bss.tetra.memrt.lifecycle.control":  {debugelf.SHT_NOBITS, debugelf.SHF_ALLOC | debugelf.SHF_WRITE, 448, 4096},
		".bss.tetra.memrt.lifecycle.evidence": {debugelf.SHT_NOBITS, debugelf.SHF_ALLOC | debugelf.SHF_WRITE, 1344, 4096},
		".bss.tetra.memrt.plan":               {debugelf.SHT_NOBITS, debugelf.SHF_ALLOC | debugelf.SHF_WRITE, 525376, 4096},
	}
	sections := make(map[string]*debugelf.Section, len(want))
	for name, expected := range want {
		section := file.Section(name)
		if section == nil || section.Type != expected.typeID || section.Flags != expected.flags ||
			section.Addralign != expected.align || (expected.size != 0 && section.Size != expected.size) {
			return nil, fmt.Errorf("RTM2106 lifecycle section %q mismatch", name)
		}
		sections[name] = section
	}
	if sections[".text"].Size == 0 || sections[".rodata"].Size < 768 {
		return nil, fmt.Errorf("RTM2106 lifecycle load sections have invalid extents")
	}
	return sections, nil
}

func lifecycleSymbolsV1(file *debugelf.File) (map[string]lifecycleSymbolV1, error) {
	want := map[string]uint64{
		"__tetra_memrt_lifecycle_profile_v1":      256,
		"__tetra_memrt_teardown_configuration_v3": 512,
		"__tetra_memrt_lifecycle_authority_v1":    256,
		"__tetra_memrt_lifecycle_mutable_v2":      192,
		"__tetra_memrt_lifecycle_evidence_v1":     1344,
		"__tetra_memrt_teardown_plan_v5":          525376,
		"__tetra_memrt_freeze_teardown_plan_v5":   0,
	}
	static, err := file.Symbols()
	if err != nil {
		return nil, fmt.Errorf("RTM2107 read static symbols: %w", err)
	}
	if len(static) != len(want) {
		return nil, fmt.Errorf("RTM2107 static symbol count %d, want %d", len(static), len(want))
	}
	output := make(map[string]lifecycleSymbolV1, len(want))
	for _, symbol := range static {
		size, exists := want[symbol.Name]
		if !exists || symbol.Size != size || debugelf.ST_BIND(symbol.Info) != debugelf.STB_LOCAL ||
			debugelf.ST_VISIBILITY(symbol.Other) != debugelf.STV_HIDDEN {
			return nil, fmt.Errorf("RTM2107 static lifecycle symbol %q mismatch", symbol.Name)
		}
		output[symbol.Name] = lifecycleSymbolV1{
			Name: symbol.Name, Section: symbol.Section, Value: symbol.Value,
			Size: symbol.Size, Info: symbol.Info, Other: symbol.Other,
		}
	}
	return output, nil
}

func validateLifecycleSectionAndSymbolLayoutV1(
	file *debugelf.File,
	sections map[string]*debugelf.Section,
	symbols map[string]lifecycleSymbolV1,
) error {
	indexOf := func(section *debugelf.Section) debugelf.SectionIndex {
		for index, candidate := range file.Sections {
			if candidate == section {
				return debugelf.SectionIndex(index)
			}
		}
		return debugelf.SHN_UNDEF
	}
	wantSection := map[string]*debugelf.Section{
		"__tetra_memrt_lifecycle_profile_v1":      sections[".rodata"],
		"__tetra_memrt_teardown_configuration_v3": sections[".rodata"],
		"__tetra_memrt_lifecycle_authority_v1":    sections[".bss.tetra.memrt.lifecycle.control"],
		"__tetra_memrt_lifecycle_mutable_v2":      sections[".bss.tetra.memrt.lifecycle.control"],
		"__tetra_memrt_lifecycle_evidence_v1":     sections[".bss.tetra.memrt.lifecycle.evidence"],
		"__tetra_memrt_teardown_plan_v5":          sections[".bss.tetra.memrt.plan"],
		"__tetra_memrt_freeze_teardown_plan_v5":   sections[".text"],
	}
	for name, section := range wantSection {
		symbol := symbols[name]
		if symbol.Section != indexOf(section) || symbol.Value < section.Addr ||
			symbol.Value+symbol.Size > section.Addr+section.Size {
			return fmt.Errorf("RTM2108 lifecycle symbol %q section/range mismatch", name)
		}
	}
	control := sections[".bss.tetra.memrt.lifecycle.control"]
	evidence := sections[".bss.tetra.memrt.lifecycle.evidence"]
	plan := sections[".bss.tetra.memrt.plan"]
	if control.Addr%4096 != 0 || evidence.Addr != control.Addr+4096 ||
		plan.Addr != evidence.Addr+4096 ||
		symbols["__tetra_memrt_lifecycle_authority_v1"].Value != control.Addr ||
		symbols["__tetra_memrt_lifecycle_mutable_v2"].Value != control.Addr+256 ||
		symbols["__tetra_memrt_lifecycle_evidence_v1"].Value != evidence.Addr ||
		symbols["__tetra_memrt_teardown_plan_v5"].Value != plan.Addr {
		return fmt.Errorf("RTM2108 lifecycle page layout mismatch")
	}
	for _, symbol := range symbols {
		contains := 0
		for _, program := range file.Progs {
			if symbol.Value >= program.Vaddr && symbol.Value+maxU64V1(symbol.Size, 1) <= program.Vaddr+program.Memsz {
				contains++
			}
		}
		if contains != 1 {
			return fmt.Errorf("RTM2108 lifecycle symbol %q has %d load aliases", symbol.Name, contains)
		}
	}
	return nil
}

func rejectDynamicArtifactsV1(file *debugelf.File) error {
	for _, section := range file.Sections {
		if section.Type == debugelf.SHT_DYNAMIC || section.Type == debugelf.SHT_REL ||
			section.Type == debugelf.SHT_RELA || section.Type == debugelf.SHT_DYNSYM ||
			section.Name == ".got" || section.Name == ".got.plt" || section.Name == ".plt" {
			return fmt.Errorf("RTM2109 dynamic or relocation artifact %q is forbidden", section.Name)
		}
	}
	if dynamic, err := file.DynamicSymbols(); err == nil && len(dynamic) != 0 {
		return fmt.Errorf("RTM2109 dynamic symbols are forbidden")
	} else if err != nil && !errors.Is(err, debugelf.ErrNoSymbols) {
		return fmt.Errorf("RTM2109 read dynamic symbols: %w", err)
	}
	return nil
}

func bytesForSymbolV1(
	file *debugelf.File,
	sections map[string]*debugelf.Section,
	symbol lifecycleSymbolV1,
) ([]byte, error) {
	if int(symbol.Section) >= len(file.Sections) {
		return nil, fmt.Errorf("RTM2110 symbol %q section index out of range", symbol.Name)
	}
	section := file.Sections[symbol.Section]
	if section.Type == debugelf.SHT_NOBITS {
		return nil, fmt.Errorf("RTM2110 symbol %q has no file bytes", symbol.Name)
	}
	raw, err := section.Data()
	if err != nil {
		return nil, err
	}
	offset := symbol.Value - section.Addr
	if offset > uint64(len(raw)) || symbol.Size > uint64(len(raw))-offset {
		return nil, fmt.Errorf("RTM2110 symbol %q file range out of bounds", symbol.Name)
	}
	_ = sections
	return append([]byte(nil), raw[offset:offset+symbol.Size]...), nil
}

func validateLifecycleRecordsV1(
	profileID runtimeobjecttrust.ProfileV1,
	profile []byte,
	configuration []byte,
) ([32]byte, error) {
	var union [32]byte
	if len(profile) != 256 || len(configuration) != 512 ||
		binary.LittleEndian.Uint32(profile[0:4]) != 1 ||
		binary.LittleEndian.Uint32(profile[4:8]) != 256 ||
		binary.LittleEndian.Uint32(profile[8:12]) != uint32(profileID) ||
		binary.LittleEndian.Uint32(profile[12:16]) != 0 ||
		binary.LittleEndian.Uint32(configuration[0:4]) != 3 ||
		binary.LittleEndian.Uint32(configuration[4:8]) != 512 ||
		binary.LittleEndian.Uint32(configuration[8:12]) != 1 ||
		binary.LittleEndian.Uint32(configuration[12:16]) != 4096 ||
		binary.LittleEndian.Uint32(configuration[432:436]) != uint32(profileID) ||
		binary.LittleEndian.Uint32(configuration[436:440]) != 8192 ||
		binary.LittleEndian.Uint32(configuration[440:444]) != 4096 ||
		binary.LittleEndian.Uint32(configuration[444:448]) != 4104 ||
		binary.LittleEndian.Uint32(configuration[448:452]) != 4104 ||
		binary.LittleEndian.Uint32(configuration[452:456]) != 5 ||
		binary.LittleEndian.Uint32(configuration[456:460]) != 16384 ||
		binary.LittleEndian.Uint32(configuration[460:464]) != 128 ||
		binary.LittleEndian.Uint64(configuration[464:472]) != 1<<32 ||
		binary.LittleEndian.Uint64(configuration[496:504]) != 525376 ||
		binary.LittleEndian.Uint64(configuration[504:512]) != 528384 ||
		binary.LittleEndian.Uint64(configuration[480:488]) != uint64(binary.LittleEndian.Uint32(profile[212:216])) ||
		binary.LittleEndian.Uint64(configuration[488:496]) != uint64(binary.LittleEndian.Uint32(profile[208:212])) ||
		!allZeroV1(profile[248:256]) {
		return union, fmt.Errorf("RTM2111 lifecycle profile/configuration scalar mismatch")
	}
	copy(union[:], profile[144:176])
	if union == ([32]byte{}) || !bytes.Equal(union[:], configuration[400:432]) ||
		!bytes.Equal(profile[16:48], configuration[16:48]) ||
		!bytes.Equal(profile[48:80], configuration[48:80]) ||
		!bytes.Equal(profile[176:208], configuration[368:400]) ||
		!bytes.Equal(profile[216:248], configuration[80:112]) {
		return [32]byte{}, fmt.Errorf("RTM2111 lifecycle profile/configuration digest mismatch")
	}
	switch profileID {
	case runtimeobjecttrust.ProfileStandalone:
		if !allZeroV1(profile[80:144]) || !allZeroV1(configuration[336:368]) {
			return [32]byte{}, fmt.Errorf("RTM2111 standalone record contains combined authority")
		}
	case runtimeobjecttrust.ProfileKernelCombined:
		if allZeroV1(profile[80:144]) || allZeroV1(configuration[336:368]) ||
			!bytes.Equal(profile[112:144], configuration[336:368]) {
			return [32]byte{}, fmt.Errorf("RTM2111 kernel-combined record omits combined authority")
		}
	default:
		return [32]byte{}, fmt.Errorf("RTM2111 unknown profile %d", profileID)
	}
	return union, nil
}

func validateTrustedCodeV1(
	file *debugelf.File,
	text *debugelf.Section,
	symbols map[string]lifecycleSymbolV1,
	profileID runtimeobjecttrust.ProfileV1,
	bundle runtimeobjecttrust.EmbeddedBundleV1,
) ([]selectedEntryFactV1, []injectionSiteFactV1, error) {
	textBytes, err := text.Data()
	if err != nil {
		return nil, nil, err
	}
	selectedIndexes := make([]int, 0, 2)
	for role := runtimeobjecttrust.RoleMemrtProvider; role <= runtimeobjecttrust.RoleLifecycleCoordinator; role++ {
		found := -1
		for index, entry := range bundle.Manifest.Entries {
			if entry.Role == role && entry.Profile == profileID {
				if found != -1 {
					return nil, nil, fmt.Errorf("RTM2112 duplicate selected manifest role %d", role)
				}
				found = index
			}
		}
		if found == -1 {
			return nil, nil, fmt.Errorf("RTM2112 missing selected manifest role %d", role)
		}
		selectedIndexes = append(selectedIndexes, found)
	}
	coordinatorEntry := bundle.Manifest.Entries[selectedIndexes[1]]
	coordinatorSites := entrySitesV1(bundle.Manifest, coordinatorEntry)
	freezeSiteCount := 0
	var helperOffset uint64
	for _, site := range coordinatorSites {
		if site.TargetKind == runtimeobjecttrust.TargetPrivateFreezeHelperCodeV1 &&
			site.AccessClass == runtimeobjecttrust.AccessFreezeTransactionCallV1 &&
			site.PatchKind == runtimeobjecttrust.PatchX64CallRel32V1 {
			freezeSiteCount++
			helperOffset = site.TargetOffset
		}
	}
	if freezeSiteCount != 1 {
		return nil, nil, fmt.Errorf("RTM2112 freeze helper call site count %d, want 1", freezeSiteCount)
	}
	freezeSymbol := symbols["__tetra_memrt_freeze_teardown_plan_v5"]
	if freezeSymbol.Value < helperOffset {
		return nil, nil, fmt.Errorf("RTM2112 freeze helper base underflow")
	}
	providerBase := freezeSymbol.Value - helperOffset
	providerEntry := bundle.Manifest.Entries[selectedIndexes[0]]
	if providerBase < text.Addr {
		return nil, nil, fmt.Errorf("RTM2112 provider base precedes .text")
	}
	coordinatorBase := text.Addr + alignUpU64V1(
		providerBase-text.Addr+uint64(providerEntry.CodeBytes),
		16,
	)
	bases := []uint64{providerBase, coordinatorBase}

	targetBases := map[runtimeobjecttrust.PrivilegedTargetKindV1]uint64{
		runtimeobjecttrust.TargetLifecycleProfileV1:        symbols["__tetra_memrt_lifecycle_profile_v1"].Value,
		runtimeobjecttrust.TargetTeardownConfigurationV1:   symbols["__tetra_memrt_teardown_configuration_v3"].Value,
		runtimeobjecttrust.TargetLifecycleAuthorityV1:      symbols["__tetra_memrt_lifecycle_authority_v1"].Value,
		runtimeobjecttrust.TargetLifecycleMutableV1:        symbols["__tetra_memrt_lifecycle_mutable_v2"].Value,
		runtimeobjecttrust.TargetLifecycleEvidenceV1:       symbols["__tetra_memrt_lifecycle_evidence_v1"].Value,
		runtimeobjecttrust.TargetTeardownPlanV1:            symbols["__tetra_memrt_teardown_plan_v5"].Value,
		runtimeobjecttrust.TargetPrivateFreezeHelperCodeV1: providerBase,
	}

	selected := make([]selectedEntryFactV1, 0, 2)
	siteFacts := make([]injectionSiteFactV1, 0, 32)
	for selectedOrdinal, entryIndex := range selectedIndexes {
		entry := bundle.Manifest.Entries[entryIndex]
		if entry.RDataBytes != 0 || entry.DataBytes != 0 || entry.AllowedTargetCount != 0 ||
			len(bundle.Declarations[entryIndex].ClosedTargets) != 0 {
			return nil, nil, fmt.Errorf("RTM2112 active v1 manifest selected entry %d has unexpected auxiliary sections", entryIndex)
		}
		base := bases[selectedOrdinal]
		if base < text.Addr || uint64(entry.CodeBytes) > text.Addr+text.Size-base {
			return nil, nil, fmt.Errorf("RTM2112 selected entry %d Code range is outside .text", entryIndex)
		}
		start := int(base - text.Addr)
		patched := append([]byte(nil), textBytes[start:start+int(entry.CodeBytes)]...)
		preimage := append([]byte(nil), patched...)
		entrySites := entrySitesV1(bundle.Manifest, entry)
		for _, site := range entrySites {
			fact, siteErr := validateInjectionSiteV1(preimage, patched, base, site, targetBases)
			if siteErr != nil {
				return nil, nil, fmt.Errorf("RTM2113 entry %d site %d: %w", entryIndex, site.SiteOrdinal, siteErr)
			}
			siteFacts = append(siteFacts, fact)
		}
		if sha256.Sum256(preimage) != entry.CodeDigest {
			return nil, nil, fmt.Errorf("RTM2113 selected entry %d unpatched Code digest mismatch", entryIndex)
		}
		selected = append(selected, selectedEntryFactV1{
			EntryIndex: entryIndex, Role: int(entry.Role), Profile: int(entry.Profile), Module: entry.Module,
			GeneratorVersion: entry.GeneratorVersion, TransformVersion: entry.TransformVersion,
			RequirementBits: fmt.Sprintf("0x%016x", entry.RequirementBits), WireBytes: entry.PreinjectionWireBytes,
			CodeBytes: entry.CodeBytes, RDataBytes: entry.RDataBytes, DataBytes: entry.DataBytes,
			ObjectTableImageBytes: entry.ObjectTableImageBytes, OrdinaryRelocCount: entry.OrdinaryRelocCount,
			OrdinaryRelocBytes: entry.CanonicalRelocBytes, AllowedTargetCount: entry.AllowedTargetCount,
			PrivilegedSiteCount: entry.PrivilegedSiteCount,
			CodeSHA256:          digestStringV1(entry.CodeDigest), RDataSHA256: digestStringV1(entry.RDataDigest),
			DataSHA256: digestStringV1(entry.DataDigest), ObjectTableImageSHA256: digestStringV1(entry.ObjectTableImageDigest),
			OrdinaryRelocSHA256: digestStringV1(entry.OrdinaryRelocDigest), PrivilegedSiteSHA256: digestStringV1(entry.PrivilegedSiteDigest),
			PreinjectionWireSHA256: digestStringV1(entry.PreinjectionWireDigest), AllowedTargetSetSHA256: digestStringV1(entry.AllowedTargetSetDigest),
			DeclarationSHA256: digestStringV1(entry.DeclarationDigest), PatchedCodeSHA256: digestStringV1(sha256.Sum256(patched)),
			Origin: "sealed-link-invocation-v1", PermitConsumed: true, PlacementConsumed: true,
			EvidenceStopSyscallOffset: entry.EvidenceStopSyscallOffset,
		})
	}
	sort.Slice(siteFacts, func(i, j int) bool {
		if siteFacts[i].EntryIndex != siteFacts[j].EntryIndex {
			return siteFacts[i].EntryIndex < siteFacts[j].EntryIndex
		}
		return siteFacts[i].SiteOrdinal < siteFacts[j].SiteOrdinal
	})
	return selected, siteFacts, nil
}

func validateInjectionSiteV1(
	preimage []byte,
	patched []byte,
	entryBase uint64,
	site runtimeobjecttrust.PrivilegedSiteV1,
	targetBases map[runtimeobjecttrust.PrivilegedTargetKindV1]uint64,
) (injectionSiteFactV1, error) {
	var fact injectionSiteFactV1
	if site.PatchWidth != 4 || site.Formula != runtimeobjecttrust.FormulaSPlusAMinusPNextV1 ||
		site.PatchOffset != site.InstructionOffset+uint64(site.DisplacementOffset) ||
		site.InstructionOffset > uint64(len(preimage)) ||
		uint64(site.InstructionBytes) > uint64(len(preimage))-site.InstructionOffset ||
		site.PatchOffset > uint64(len(preimage)) || 4 > uint64(len(preimage))-site.PatchOffset {
		return fact, fmt.Errorf("site geometry mismatch")
	}
	instruction := append([]byte(nil), patched[site.InstructionOffset:site.InstructionOffset+uint64(site.InstructionBytes)]...)
	patchInInstruction := int(site.PatchOffset - site.InstructionOffset)
	for index := 0; index < 4; index++ {
		instruction[patchInInstruction+index] = 0
		preimage[int(site.PatchOffset)+index] = 0
	}
	var wantTemplate []byte
	switch site.PatchKind {
	case runtimeobjecttrust.PatchX64LEAR11RIPRel32V1:
		wantTemplate = []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0}
	case runtimeobjecttrust.PatchX64CallRel32V1:
		wantTemplate = []byte{0xe8, 0, 0, 0, 0}
	default:
		return fact, fmt.Errorf("unknown patch kind %d", site.PatchKind)
	}
	if !bytes.Equal(instruction, wantTemplate) || sha256.Sum256(wantTemplate) != site.InstructionTemplate {
		return fact, fmt.Errorf("instruction decoder/template mismatch")
	}
	encoded := binary.LittleEndian.Uint32(patched[site.PatchOffset : site.PatchOffset+4])
	patchVA := entryBase + site.PatchOffset
	decoded := uint64(int64(patchVA+4) + int64(int32(encoded)))
	base, exists := targetBases[site.TargetKind]
	if !exists || base > ^uint64(0)-site.TargetOffset {
		return fact, fmt.Errorf("target base/offset is invalid")
	}
	target := base + site.TargetOffset
	if decoded != target {
		return fact, fmt.Errorf("decoded target %#x, want %#x", decoded, target)
	}
	return injectionSiteFactV1{
		EntryIndex: site.EntryIndex, SiteOrdinal: site.SiteOrdinal,
		SourceSection: uint32(site.SourceSection), PatchKind: uint32(site.PatchKind),
		InstructionOffset: site.InstructionOffset, PatchOffset: site.PatchOffset, PatchWidth: site.PatchWidth,
		TargetKind: uint32(site.TargetKind), TargetOffset: site.TargetOffset, Formula: uint32(site.Formula),
		InstructionBytes: site.InstructionBytes, DisplacementOffset: site.DisplacementOffset,
		AccessClass: uint32(site.AccessClass), AccessBytes: site.AccessBytes,
		InstructionTemplateSHA256: digestStringV1(site.InstructionTemplate), PlaceholderVerified: true,
		FinalPatchLinkVAddr: fmt.Sprintf("0x%016x", patchVA), FinalTargetLinkVAddr: fmt.Sprintf("0x%016x", target),
		EncodedI32: fmt.Sprintf("0x%08x", encoded), DecodedTargetLinkVAddr: fmt.Sprintf("0x%016x", decoded),
	}, nil
}

func entrySitesV1(
	manifest runtimeobjecttrust.ManifestV1,
	entry runtimeobjecttrust.ManifestEntryV1,
) []runtimeobjecttrust.PrivilegedSiteV1 {
	first := int(entry.PrivilegedSiteFirst)
	last := first + int(entry.PrivilegedSiteCount)
	if first < 0 || last < first || last > len(manifest.Sites) {
		return nil
	}
	return manifest.Sites[first:last]
}

func profileIDV1(name string) (runtimeobjecttrust.ProfileV1, error) {
	switch name {
	case "standalone":
		return runtimeobjecttrust.ProfileStandalone, nil
	case "kernel-combined":
		return runtimeobjecttrust.ProfileKernelCombined, nil
	default:
		return 0, fmt.Errorf("RTM2114 unknown profile %q", name)
	}
}

func allZeroV1(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func alignUpU64V1(value, alignment uint64) uint64 {
	return (value + alignment - 1) &^ (alignment - 1)
}

func maxU64V1(left, right uint64) uint64 {
	if left > right {
		return left
	}
	return right
}
