package runtimeobjecttrustvalidate

import (
	"bytes"
	"crypto/sha256"
	debugelf "debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

type elfFactsV1 struct {
	CapabilityUnion       [32]byte
	SelectedEntries       []selectedEntryFactV1
	ResolvedClosedTargets []resolvedClosedTargetFactV1
	InjectionSites        []injectionSiteFactV1
	Output                map[string]any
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
	preimages []*tobj.Object,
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
		return facts, fmt.Errorf(
			"RTM2103 binary is not canonical ELF64 little-endian x86-64 ET_EXEC",
		)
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
	profileBytes, err := bytesForSymbolV1(
		file,
		sections,
		symbols["__tetra_memrt_lifecycle_profile_v1"],
	)
	if err != nil {
		return facts, err
	}
	configurationBytes, err := bytesForSymbolV1(
		file,
		sections,
		symbols["__tetra_memrt_teardown_configuration_v3"],
	)
	if err != nil {
		return facts, err
	}
	capabilityUnion, err := validateLifecycleRecordsV1(profileID, profileBytes, configurationBytes)
	if err != nil {
		return facts, err
	}
	facts.CapabilityUnion = capabilityUnion

	selected, resolved, sites, err := validateTrustedCodeV1(
		sections[".text"],
		sections[".rodata"],
		sections[".data"],
		symbols,
		profileID,
		bundle,
		preimages,
	)
	if err != nil {
		return facts, err
	}
	facts.SelectedEntries = selected
	facts.ResolvedClosedTargets = resolved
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
		".text": {
			debugelf.SHT_PROGBITS,
			debugelf.SHF_ALLOC | debugelf.SHF_EXECINSTR,
			0,
			16,
		},
		".rodata": {debugelf.SHT_PROGBITS, debugelf.SHF_ALLOC, 0, 64},
		".data": {
			debugelf.SHT_PROGBITS,
			debugelf.SHF_ALLOC | debugelf.SHF_WRITE,
			0,
			64,
		},
		".bss.tetra.memrt.lifecycle.control": {
			debugelf.SHT_NOBITS,
			debugelf.SHF_ALLOC | debugelf.SHF_WRITE,
			448,
			4096,
		},
		".bss.tetra.memrt.lifecycle.evidence": {
			debugelf.SHT_NOBITS,
			debugelf.SHF_ALLOC | debugelf.SHF_WRITE,
			1344,
			4096,
		},
		".bss.tetra.memrt.plan": {
			debugelf.SHT_NOBITS,
			debugelf.SHF_ALLOC | debugelf.SHF_WRITE,
			525376,
			4096,
		},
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
			if symbol.Value >= program.Vaddr &&
				symbol.Value+maxU64V1(symbol.Size, 1) <= program.Vaddr+program.Memsz {
				contains++
			}
		}
		if contains != 1 {
			return fmt.Errorf(
				"RTM2108 lifecycle symbol %q has %d load aliases",
				symbol.Name,
				contains,
			)
		}
	}
	return nil
}

func rejectDynamicArtifactsV1(file *debugelf.File) error {
	for _, section := range file.Sections {
		if section.Type == debugelf.SHT_DYNAMIC || section.Type == debugelf.SHT_REL ||
			section.Type == debugelf.SHT_RELA || section.Type == debugelf.SHT_DYNSYM ||
			section.Name == ".got" || section.Name == ".got.plt" || section.Name == ".plt" {
			return fmt.Errorf(
				"RTM2109 dynamic or relocation artifact %q is forbidden",
				section.Name,
			)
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
		binary.LittleEndian.Uint64(
			configuration[480:488],
		) != uint64(
			binary.LittleEndian.Uint32(profile[212:216]),
		) ||
		binary.LittleEndian.Uint64(
			configuration[488:496],
		) != uint64(
			binary.LittleEndian.Uint32(profile[208:212]),
		) ||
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

type trustedUnitLayoutV1 struct {
	EntryIndex  int
	Entry       runtimeobjecttrust.ManifestEntryV1
	Declaration runtimeobjecttrust.RuntimeTrustDeclarationV1
	Object      *tobj.Object
	CodeBase    uint64
	RDataBase   uint64
	DataBase    uint64
}

type resolvedOrdinaryTargetV1 struct {
	Layout              trustedUnitLayoutV1
	Symbol              tobj.Symbol
	Section             tobj.SymbolSectionV1
	Provenance          string
	ResolvedEntryIndex  int
	PreLTORootPreserved bool
}

func validateTrustedCodeV1(
	text *debugelf.Section,
	rdata *debugelf.Section,
	data *debugelf.Section,
	symbols map[string]lifecycleSymbolV1,
	profileID runtimeobjecttrust.ProfileV1,
	bundle runtimeobjecttrust.EmbeddedBundleV1,
	preimages []*tobj.Object,
) ([]selectedEntryFactV1, []resolvedClosedTargetFactV1, []injectionSiteFactV1, error) {
	textBytes, err := text.Data()
	if err != nil {
		return nil, nil, nil, err
	}
	rdataBytes, err := rdata.Data()
	if err != nil {
		return nil, nil, nil, err
	}
	dataBytes, err := data.Data()
	if err != nil {
		return nil, nil, nil, err
	}
	if len(preimages) != len(bundle.Manifest.Entries) ||
		len(bundle.Declarations) != len(bundle.Manifest.Entries) {
		return nil, nil, nil, fmt.Errorf("RTM2112 regenerated preimage cardinality mismatch")
	}

	selectedIndexes := make([]int, 0, 2)
	for role := runtimeobjecttrust.RoleMemrtProvider; role <= runtimeobjecttrust.RoleLifecycleCoordinator; role++ {
		found := -1
		for index, entry := range bundle.Manifest.Entries {
			if entry.Role == role && entry.Profile == profileID {
				if found != -1 {
					return nil, nil, nil, fmt.Errorf(
						"RTM2112 duplicate selected manifest role %d",
						role,
					)
				}
				found = index
			}
		}
		if found == -1 {
			return nil, nil, nil, fmt.Errorf("RTM2112 missing selected manifest role %d", role)
		}
		selectedIndexes = append(selectedIndexes, found)
	}
	providerObject := preimages[selectedIndexes[0]]
	coordinatorObject := preimages[selectedIndexes[1]]
	if providerObject == nil || coordinatorObject == nil {
		return nil, nil, nil, fmt.Errorf("RTM2112 selected regenerated preimage is absent")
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
		return nil, nil, nil, fmt.Errorf(
			"RTM2112 freeze helper call site count %d, want 1",
			freezeSiteCount,
		)
	}
	// The declared call site targets the helper itself, so its TargetOffset is
	// the addend on top of the helper address and never the helper's place in
	// the provider. That place comes from the regenerated preimage, which is
	// the same object the linker laid out.
	if helperOffset != 0 {
		return nil, nil, nil, fmt.Errorf(
			"RTM2112 freeze helper call site offset %d, want 0",
			helperOffset,
		)
	}
	freezeSymbol := symbols[memrtFreezeHelperSymbolV1]
	freezeCodeOffset, freezeErr := codeSymbolOffsetV1(providerObject, memrtFreezeHelperSymbolV1)
	if freezeErr != nil {
		return nil, nil, nil, freezeErr
	}
	if freezeSymbol.Value < freezeCodeOffset {
		return nil, nil, nil, fmt.Errorf("RTM2112 freeze helper base underflow")
	}
	providerCodeBase := freezeSymbol.Value - freezeCodeOffset
	providerEntry := bundle.Manifest.Entries[selectedIndexes[0]]
	if providerCodeBase < text.Addr || providerCodeBase-text.Addr > text.Size {
		return nil, nil, nil, fmt.Errorf("RTM2112 provider base precedes or exceeds .text")
	}
	coordinatorCodeBase := text.Addr + alignUpU64V1(
		providerCodeBase-text.Addr+uint64(providerEntry.CodeBytes),
		16,
	)
	rdataBases, err := trustedRDataBasesV1(
		rdata,
		symbols["__tetra_memrt_lifecycle_profile_v1"].Value,
		len(providerObject.RData),
		len(coordinatorObject.RData),
	)
	if err != nil {
		return nil, nil, nil, err
	}
	dataBases, err := trustedDataBasesV1(
		data,
		len(providerObject.Data),
		len(coordinatorObject.Data),
	)
	if err != nil {
		return nil, nil, nil, err
	}
	layouts := []trustedUnitLayoutV1{
		{
			EntryIndex:  selectedIndexes[0],
			Entry:       providerEntry,
			Declaration: bundle.Declarations[selectedIndexes[0]],
			Object:      providerObject,
			CodeBase:    providerCodeBase,
			RDataBase:   rdataBases[0],
			DataBase:    dataBases[0],
		},
		{
			EntryIndex:  selectedIndexes[1],
			Entry:       coordinatorEntry,
			Declaration: bundle.Declarations[selectedIndexes[1]],
			Object:      coordinatorObject,
			CodeBase:    coordinatorCodeBase,
			RDataBase:   rdataBases[1],
			DataBase:    dataBases[1],
		},
	}

	targetBases := map[runtimeobjecttrust.PrivilegedTargetKindV1]uint64{
		runtimeobjecttrust.TargetLifecycleProfileV1:        symbols["__tetra_memrt_lifecycle_profile_v1"].Value,
		runtimeobjecttrust.TargetTeardownConfigurationV1:   symbols["__tetra_memrt_teardown_configuration_v3"].Value,
		runtimeobjecttrust.TargetLifecycleAuthorityV1:      symbols["__tetra_memrt_lifecycle_authority_v1"].Value,
		runtimeobjecttrust.TargetLifecycleMutableV1:        symbols["__tetra_memrt_lifecycle_mutable_v2"].Value,
		runtimeobjecttrust.TargetLifecycleEvidenceV1:       symbols["__tetra_memrt_lifecycle_evidence_v1"].Value,
		runtimeobjecttrust.TargetTeardownPlanV1:            symbols["__tetra_memrt_teardown_plan_v5"].Value,
		runtimeobjecttrust.TargetPrivateFreezeHelperCodeV1: freezeSymbol.Value,
	}

	selected := make([]selectedEntryFactV1, 0, 2)
	resolvedFacts := make([]resolvedClosedTargetFactV1, 0, 32)
	siteFacts := make([]injectionSiteFactV1, 0, 32)
	for _, layout := range layouts {
		entry := layout.Entry
		object := layout.Object
		if len(object.Code) != int(entry.CodeBytes) ||
			len(object.RData) != int(entry.RDataBytes) ||
			len(object.Data) != int(entry.DataBytes) ||
			len(object.Relocs) != int(entry.OrdinaryRelocCount) ||
			len(layout.Declaration.ClosedTargets) != int(entry.AllowedTargetCount) ||
			sha256.Sum256(object.Code) != entry.CodeDigest ||
			sha256.Sum256(object.RData) != entry.RDataDigest ||
			sha256.Sum256(object.Data) != entry.DataDigest {
			return nil, nil, nil, fmt.Errorf(
				"RTM2112 selected entry %d regenerated preimage mismatch",
				layout.EntryIndex,
			)
		}
		patchedRange, rangeErr := selectedSectionBytesV1(
			textBytes, text, layout.CodeBase, len(object.Code),
		)
		if rangeErr != nil {
			return nil, nil, nil, fmt.Errorf(
				"RTM2112 selected entry %d Code range: %w",
				layout.EntryIndex,
				rangeErr,
			)
		}
		patched := append([]byte(nil), patchedRange...)
		if sectionErr := validateSelectedSectionV1(
			"RData", rdataBytes, rdata, layout.RDataBase, object.RData,
			entry.RDataDigest, layout.EntryIndex,
		); sectionErr != nil {
			return nil, nil, nil, sectionErr
		}
		if sectionErr := validateSelectedSectionV1(
			"Data", dataBytes, data, layout.DataBase, object.Data,
			entry.DataDigest, layout.EntryIndex,
		); sectionErr != nil {
			return nil, nil, nil, sectionErr
		}

		preimage := append([]byte(nil), patched...)
		relocationCounts, relocationErr := validateOrdinaryRelocationsV1(
			preimage, patched, layout, layouts,
		)
		if relocationErr != nil {
			return nil, nil, nil, relocationErr
		}
		entrySites := entrySitesV1(bundle.Manifest, entry)
		for _, site := range entrySites {
			fact, siteErr := validateInjectionSiteV1(
				preimage, patched, layout.CodeBase, site, targetBases,
			)
			if siteErr != nil {
				return nil, nil, nil, fmt.Errorf(
					"RTM2113 entry %d site %d: %w",
					layout.EntryIndex,
					site.SiteOrdinal,
					siteErr,
				)
			}
			siteFacts = append(siteFacts, fact)
		}
		if !bytes.Equal(preimage, object.Code) || sha256.Sum256(preimage) != entry.CodeDigest {
			return nil, nil, nil, fmt.Errorf(
				"RTM2113 selected entry %d unpatched Code digest mismatch",
				layout.EntryIndex,
			)
		}
		entryResolved, resolveErr := resolvedTargetFactsV1(
			layout,
			layouts,
			relocationCounts,
		)
		if resolveErr != nil {
			return nil, nil, nil, resolveErr
		}
		resolvedFacts = append(resolvedFacts, entryResolved...)
		selected = append(selected, selectedEntryFactV1{
			EntryIndex:                layout.EntryIndex,
			Role:                      int(entry.Role),
			Profile:                   int(entry.Profile),
			Module:                    entry.Module,
			GeneratorVersion:          entry.GeneratorVersion,
			TransformVersion:          entry.TransformVersion,
			RequirementBits:           fmt.Sprintf("0x%016x", entry.RequirementBits),
			WireBytes:                 entry.PreinjectionWireBytes,
			CodeBytes:                 entry.CodeBytes,
			RDataBytes:                entry.RDataBytes,
			DataBytes:                 entry.DataBytes,
			ObjectTableImageBytes:     entry.ObjectTableImageBytes,
			OrdinaryRelocCount:        entry.OrdinaryRelocCount,
			OrdinaryRelocBytes:        entry.CanonicalRelocBytes,
			AllowedTargetCount:        entry.AllowedTargetCount,
			PrivilegedSiteCount:       entry.PrivilegedSiteCount,
			CodeSHA256:                digestStringV1(entry.CodeDigest),
			RDataSHA256:               digestStringV1(entry.RDataDigest),
			DataSHA256:                digestStringV1(entry.DataDigest),
			ObjectTableImageSHA256:    digestStringV1(entry.ObjectTableImageDigest),
			OrdinaryRelocSHA256:       digestStringV1(entry.OrdinaryRelocDigest),
			PrivilegedSiteSHA256:      digestStringV1(entry.PrivilegedSiteDigest),
			PreinjectionWireSHA256:    digestStringV1(entry.PreinjectionWireDigest),
			AllowedTargetSetSHA256:    digestStringV1(entry.AllowedTargetSetDigest),
			DeclarationSHA256:         digestStringV1(entry.DeclarationDigest),
			PatchedCodeSHA256:         digestStringV1(sha256.Sum256(patched)),
			Origin:                    "sealed-link-invocation-v1",
			PermitConsumed:            true,
			PlacementConsumed:         true,
			EvidenceStopSyscallOffset: entry.EvidenceStopSyscallOffset,
		})
	}
	sort.Slice(siteFacts, func(i, j int) bool {
		if siteFacts[i].EntryIndex != siteFacts[j].EntryIndex {
			return siteFacts[i].EntryIndex < siteFacts[j].EntryIndex
		}
		return siteFacts[i].SiteOrdinal < siteFacts[j].SiteOrdinal
	})
	return selected, resolvedFacts, siteFacts, nil
}

func trustedRDataBasesV1(
	section *debugelf.Section,
	profileBase uint64,
	providerBytes int,
	coordinatorBytes int,
) ([2]uint64, error) {
	bases := [2]uint64{profileBase, profileBase}
	if profileBase < section.Addr || profileBase-section.Addr > section.Size {
		return bases, fmt.Errorf("RTM2112 trusted RData boundary is outside .rodata")
	}
	cursor := profileBase
	for index, extent := range []int{coordinatorBytes, providerBytes} {
		if extent == 0 {
			continue
		}
		span := alignUpU64V1(uint64(extent), 64)
		if cursor < span {
			return bases, fmt.Errorf("RTM2112 trusted RData extent underflow")
		}
		base := cursor - span
		if base < section.Addr || base%64 != 0 {
			return bases, fmt.Errorf("RTM2112 trusted RData alignment mismatch")
		}
		bases[1-index] = base
		cursor = base
	}
	return bases, nil
}

func trustedDataBasesV1(
	section *debugelf.Section,
	providerBytes int,
	coordinatorBytes int,
) ([2]uint64, error) {
	if section.Addr > math.MaxUint64-section.Size {
		return [2]uint64{}, fmt.Errorf("RTM2112 trusted Data section overflow")
	}
	end := section.Addr + section.Size
	bases := [2]uint64{end, end}
	cursor := end
	if coordinatorBytes != 0 {
		if cursor < uint64(coordinatorBytes) {
			return bases, fmt.Errorf("RTM2112 trusted coordinator Data underflow")
		}
		bases[1] = cursor - uint64(coordinatorBytes)
		if bases[1] < section.Addr || bases[1]%64 != 0 {
			return bases, fmt.Errorf("RTM2112 trusted coordinator Data alignment mismatch")
		}
		cursor = bases[1]
	}
	if providerBytes != 0 {
		span := uint64(providerBytes)
		if coordinatorBytes != 0 {
			span = alignUpU64V1(span, 64)
		}
		if cursor < span {
			return bases, fmt.Errorf("RTM2112 trusted provider Data underflow")
		}
		bases[0] = cursor - span
		if bases[0] < section.Addr || bases[0]%64 != 0 {
			return bases, fmt.Errorf("RTM2112 trusted provider Data alignment mismatch")
		}
	}
	return bases, nil
}

func selectedSectionBytesV1(
	raw []byte,
	section *debugelf.Section,
	base uint64,
	extent int,
) ([]byte, error) {
	if extent < 0 || base < section.Addr || base-section.Addr > section.Size ||
		uint64(extent) > section.Size-(base-section.Addr) {
		return nil, fmt.Errorf("range is outside section")
	}
	offset := base - section.Addr
	if offset > uint64(len(raw)) || uint64(extent) > uint64(len(raw))-offset {
		return nil, fmt.Errorf("range has no file bytes")
	}
	return raw[int(offset) : int(offset)+extent], nil
}

func validateSelectedSectionV1(
	name string,
	raw []byte,
	section *debugelf.Section,
	base uint64,
	want []byte,
	wantDigest [32]byte,
	entryIndex int,
) error {
	if sha256.Sum256(want) != wantDigest {
		return fmt.Errorf(
			"RTM2112 selected entry %d regenerated %s digest mismatch",
			entryIndex,
			name,
		)
	}
	if len(want) == 0 {
		return nil
	}
	got, err := selectedSectionBytesV1(raw, section, base, len(want))
	if err != nil || !bytes.Equal(got, want) || sha256.Sum256(got) != wantDigest {
		return fmt.Errorf("RTM2112 selected entry %d %s digest mismatch", entryIndex, name)
	}
	return nil
}

// memrtFreezeHelperSymbolV1 is the linked address of the provider's private
// freeze helper. The linker exports it, so the provider's code base is that
// address less the helper's own place in the regenerated provider object.
const memrtFreezeHelperSymbolV1 = "__tetra_memrt_freeze_teardown_plan_v5"

func codeSymbolOffsetV1(object *tobj.Object, name string) (uint64, error) {
	for _, symbol := range object.Symbols {
		if symbol.Name == name && symbol.Section == tobj.SymbolSectionCodeV1 {
			return uint64(symbol.Offset), nil
		}
	}
	return 0, fmt.Errorf("RTM2112 regenerated provider omits Code symbol %q", name)
}

func validateOrdinaryRelocationsV1(
	preimage []byte,
	patched []byte,
	source trustedUnitLayoutV1,
	layouts []trustedUnitLayoutV1,
) ([]int, error) {
	counts := make([]int, len(source.Declaration.ClosedTargets))
	for relocationIndex, relocation := range source.Object.Relocs {
		kindMask, useMask, targetSection, err := ordinaryRelocationClassV1(relocation.Kind)
		if err != nil || relocation.Name == "" {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d ordinary relocation %d class mismatch",
				source.EntryIndex,
				relocationIndex,
			)
		}
		targetOrdinal := -1
		for index, target := range source.Declaration.ClosedTargets {
			if target.Name == relocation.Name && target.RelocKindMask == kindMask &&
				target.UseMask == useMask {
				if targetOrdinal != -1 {
					return nil, fmt.Errorf(
						"RTM2112 selected entry %d ordinary relocation %d target is ambiguous",
						source.EntryIndex,
						relocationIndex,
					)
				}
				targetOrdinal = index
			}
		}
		if targetOrdinal == -1 {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d ordinary relocation %d target is absent",
				source.EntryIndex,
				relocationIndex,
			)
		}
		at := uint64(relocation.At)
		if at > uint64(len(preimage)) || 4 > uint64(len(preimage))-at ||
			!allZeroV1(source.Object.Code[at:at+4]) {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d ordinary relocation %d placeholder mismatch",
				source.EntryIndex,
				relocationIndex,
			)
		}
		resolved, resolveErr := resolveOrdinaryTargetV1(
			source,
			layouts,
			source.Declaration.ClosedTargets[targetOrdinal],
			relocation.Kind,
			targetSection,
		)
		if resolveErr != nil {
			return nil, resolveErr
		}
		targetBase, targetExtent := trustedSectionLocationV1(resolved.Layout, targetSection)
		targetOffset := uint64(resolved.Symbol.Offset) + uint64(relocation.Addend)
		if targetOffset >= uint64(targetExtent) || targetBase > math.MaxUint64-targetOffset ||
			source.CodeBase > math.MaxUint64-at || source.CodeBase+at > math.MaxUint64-4 {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d ordinary relocation %d range overflow",
				source.EntryIndex,
				relocationIndex,
			)
		}
		targetAddress := targetBase + targetOffset
		patchNext := source.CodeBase + at + 4
		if targetAddress > math.MaxInt64 || patchNext > math.MaxInt64 {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d ordinary relocation %d address overflow",
				source.EntryIndex,
				relocationIndex,
			)
		}
		displacement := int64(targetAddress) - int64(patchNext)
		if displacement < math.MinInt32 || displacement > math.MaxInt32 {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d ordinary relocation %d displacement overflow",
				source.EntryIndex,
				relocationIndex,
			)
		}
		got := binary.LittleEndian.Uint32(patched[at : at+4])
		if got != uint32(int32(displacement)) {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d ordinary relocation %d displacement mismatch",
				source.EntryIndex,
				relocationIndex,
			)
		}
		for index := uint64(0); index < 4; index++ {
			preimage[at+index] = 0
		}
		counts[targetOrdinal]++
	}
	return counts, nil
}

func ordinaryRelocationClassV1(
	kind tobj.RelocKind,
) (uint32, uint32, tobj.SymbolSectionV1, error) {
	switch kind {
	case tobj.RelocCallRel32:
		return 1, runtimeobjecttrust.ClosedTargetUseCallV1, tobj.SymbolSectionCodeV1, nil
	case tobj.RelocRDataDisp32:
		return 1 << 6, runtimeobjecttrust.ClosedTargetUseDataV1, tobj.SymbolSectionRDataV1, nil
	case tobj.RelocDataDisp32:
		return 1 << 7, runtimeobjecttrust.ClosedTargetUseDataV1, tobj.SymbolSectionDataV1, nil
	default:
		return 0, 0, 0, fmt.Errorf("unsupported ordinary relocation kind %d", kind)
	}
}

func resolveOrdinaryTargetV1(
	source trustedUnitLayoutV1,
	layouts []trustedUnitLayoutV1,
	target runtimeobjecttrust.ClosedTargetV1,
	kind tobj.RelocKind,
	section tobj.SymbolSectionV1,
) (resolvedOrdinaryTargetV1, error) {
	resolved := resolvedOrdinaryTargetV1{
		Layout: source, Section: section, Provenance: "same-trusted-unit",
		ResolvedEntryIndex: source.EntryIndex,
	}
	switch target.Namespace {
	case runtimeobjecttrust.ClosedTargetNamespaceLocalV1:
	case runtimeobjecttrust.ClosedTargetNamespaceOtherRoleV1:
		if source.Entry.Role != runtimeobjecttrust.RoleLifecycleCoordinator ||
			kind != tobj.RelocCallRel32 || len(layouts) != 2 ||
			layouts[0].Entry.Role != runtimeobjecttrust.RoleMemrtProvider ||
			layouts[0].Entry.Profile != source.Entry.Profile {
			return resolved, fmt.Errorf(
				"RTM2112 selected entry %d closed target %q provenance mismatch",
				source.EntryIndex,
				target.Name,
			)
		}
		resolved.Layout = layouts[0]
		resolved.Provenance = "other-selected-trusted-role"
		resolved.ResolvedEntryIndex = layouts[0].EntryIndex
		resolved.PreLTORootPreserved = true
	case runtimeobjecttrust.ClosedTargetNamespaceSynthesizedV1:
		return resolved, fmt.Errorf(
			"RTM2112 selected entry %d synthesized closed target %q is absent",
			source.EntryIndex,
			target.Name,
		)
	default:
		return resolved, fmt.Errorf(
			"RTM2112 selected entry %d closed target %q namespace mismatch",
			source.EntryIndex,
			target.Name,
		)
	}
	var symbol *tobj.Symbol
	for index := range resolved.Layout.Object.Symbols {
		candidate := &resolved.Layout.Object.Symbols[index]
		if candidate.Name != target.Name {
			continue
		}
		if symbol != nil {
			return resolved, fmt.Errorf(
				"RTM2112 selected entry %d closed target %q is ambiguous",
				source.EntryIndex,
				target.Name,
			)
		}
		symbol = candidate
	}
	if symbol == nil || symbol.Section != section {
		return resolved, fmt.Errorf(
			"RTM2112 selected entry %d closed target %q section mismatch",
			source.EntryIndex,
			target.Name,
		)
	}
	zero := [32]byte{}
	if target.UseMask == runtimeobjecttrust.ClosedTargetUseCallV1 {
		if !symbol.HasSignature || !symbol.HasContractDigest ||
			symbol.ContractDigest != target.ContractDigest ||
			!symbol.HasCallABIDigest ||
			symbol.CallABIDigest != target.CallABIDigest {
			return resolved, fmt.Errorf(
				"RTM2112 selected entry %d call target %q identity mismatch",
				source.EntryIndex,
				target.Name,
			)
		}
	} else if symbol.HasCallABIDigest || symbol.CallABIDigest != zero {
		return resolved, fmt.Errorf(
			"RTM2112 selected entry %d data target %q carries call ABI",
			source.EntryIndex,
			target.Name,
		)
	} else if target.ContractDigest == zero {
		if symbol.HasContractDigest || symbol.ContractDigest != zero {
			return resolved, fmt.Errorf(
				"RTM2112 selected entry %d local data target %q contract mismatch",
				source.EntryIndex,
				target.Name,
			)
		}
	} else if !symbol.HasContractDigest || symbol.ContractDigest != target.ContractDigest {
		return resolved, fmt.Errorf(
			"RTM2112 selected entry %d data target %q identity mismatch",
			source.EntryIndex,
			target.Name,
		)
	}
	resolved.Symbol = *symbol
	return resolved, nil
}

func trustedSectionLocationV1(
	layout trustedUnitLayoutV1,
	section tobj.SymbolSectionV1,
) (uint64, int) {
	switch section {
	case tobj.SymbolSectionCodeV1:
		return layout.CodeBase, len(layout.Object.Code)
	case tobj.SymbolSectionRDataV1:
		return layout.RDataBase, len(layout.Object.RData)
	case tobj.SymbolSectionDataV1:
		return layout.DataBase, len(layout.Object.Data)
	default:
		return 0, 0
	}
}

func resolvedTargetFactsV1(
	source trustedUnitLayoutV1,
	layouts []trustedUnitLayoutV1,
	counts []int,
) ([]resolvedClosedTargetFactV1, error) {
	if len(counts) != len(source.Declaration.ClosedTargets) {
		return nil, fmt.Errorf(
			"RTM2112 selected entry %d closed-target count mismatch",
			source.EntryIndex,
		)
	}
	facts := make([]resolvedClosedTargetFactV1, 0, len(counts))
	for ordinal, target := range source.Declaration.ClosedTargets {
		kind, section, err := ordinaryKindForMaskV1(target.RelocKindMask)
		if err != nil || counts[ordinal] == 0 {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d closed target %d has no exact relocation",
				source.EntryIndex,
				ordinal,
			)
		}
		resolved, resolveErr := resolveOrdinaryTargetV1(source, layouts, target, kind, section)
		if resolveErr != nil {
			return nil, resolveErr
		}
		base, extent := trustedSectionLocationV1(resolved.Layout, section)
		if uint64(resolved.Symbol.Offset) >= uint64(extent) ||
			base > math.MaxUint64-uint64(resolved.Symbol.Offset) {
			return nil, fmt.Errorf(
				"RTM2112 selected entry %d closed target %d range mismatch",
				source.EntryIndex,
				ordinal,
			)
		}
		facts = append(facts, resolvedClosedTargetFactV1{
			EntryIndex:          source.EntryIndex,
			TargetOrdinal:       ordinal,
			Namespace:           uint32(target.Namespace),
			Name:                target.Name,
			RelocKindMask:       target.RelocKindMask,
			UseMask:             target.UseMask,
			ContractSHA256:      digestStringV1(target.ContractDigest),
			CallABISHA256:       digestStringV1(target.CallABIDigest),
			ResolvedProvenance:  resolved.Provenance,
			ResolvedEntryIndex:  resolved.ResolvedEntryIndex,
			ResolvedLinkVAddr:   fmt.Sprintf("0x%016x", base+uint64(resolved.Symbol.Offset)),
			RelocationCount:     counts[ordinal],
			PreLTORootPreserved: resolved.PreLTORootPreserved,
		})
	}
	return facts, nil
}

func ordinaryKindForMaskV1(mask uint32) (tobj.RelocKind, tobj.SymbolSectionV1, error) {
	switch mask {
	case 1:
		return tobj.RelocCallRel32, tobj.SymbolSectionCodeV1, nil
	case 1 << 6:
		return tobj.RelocRDataDisp32, tobj.SymbolSectionRDataV1, nil
	case 1 << 7:
		return tobj.RelocDataDisp32, tobj.SymbolSectionDataV1, nil
	default:
		return 0, 0, fmt.Errorf("invalid closed-target relocation mask %d", mask)
	}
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
	instruction := append(
		[]byte(nil),
		patched[site.InstructionOffset:site.InstructionOffset+uint64(site.InstructionBytes)]...)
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
	if !bytes.Equal(instruction, wantTemplate) ||
		sha256.Sum256(wantTemplate) != site.InstructionTemplate {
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
		EntryIndex:                site.EntryIndex,
		SiteOrdinal:               site.SiteOrdinal,
		SourceSection:             uint32(site.SourceSection),
		PatchKind:                 uint32(site.PatchKind),
		InstructionOffset:         site.InstructionOffset,
		PatchOffset:               site.PatchOffset,
		PatchWidth:                site.PatchWidth,
		TargetKind:                uint32(site.TargetKind),
		TargetOffset:              site.TargetOffset,
		Formula:                   uint32(site.Formula),
		InstructionBytes:          site.InstructionBytes,
		DisplacementOffset:        site.DisplacementOffset,
		AccessClass:               uint32(site.AccessClass),
		AccessBytes:               site.AccessBytes,
		InstructionTemplateSHA256: digestStringV1(site.InstructionTemplate),
		PlaceholderVerified:       true,
		FinalPatchLinkVAddr:       fmt.Sprintf("0x%016x", patchVA),
		FinalTargetLinkVAddr:      fmt.Sprintf("0x%016x", target),
		EncodedI32:                fmt.Sprintf("0x%08x", encoded),
		DecodedTargetLinkVAddr:    fmt.Sprintf("0x%016x", decoded),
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
