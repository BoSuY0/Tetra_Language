package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if kernelInstallChildRequested(os.Args[1:]) {
		os.Exit(runKernelInstallChild(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestTerminalControlSealFinalizeCLIRequiresEveryExplicitInput(t *testing.T) {
	arguments := []string{
		"--template", "template.json",
		"--callsite-manifest", "manifest.json",
		"--object-dir", "objects",
		"--candidate", "candidate.json",
		"--worker", "worker.json",
		"--controller", "controller.json",
		"--symbolic-receipt", "symbolic.json",
		"--oracle", "scripts/release/v1_0/verify-seccomp-program-v2.py",
		"--receipt", "production.json",
	}
	options, err := parseFinalizeOptions(arguments)
	if err != nil {
		t.Fatal(err)
	}
	if options.SymbolicReceipt == options.Receipt {
		t.Fatal("finalizer aliases symbolic and production receipts")
	}
	for index := 0; index < len(arguments); index += 2 {
		mutated := append([]string(nil), arguments...)
		mutated = append(mutated[:index], mutated[index+2:]...)
		if _, err := parseFinalizeOptions(mutated); err == nil {
			t.Fatalf("finalizer accepted missing option %s", arguments[index])
		}
	}
	aliased := append([]string(nil), arguments...)
	aliased[len(aliased)-1] = "symbolic.json"
	if _, err := parseFinalizeOptions(aliased); err == nil {
		t.Fatal("finalizer accepted an in-place symbolic receipt overwrite")
	}
}

func TestTerminalControlSealKernelInstallerUsesFreshFailClosedChildren(t *testing.T) {
	allow := testSockFilterBytes(0x06, 0x7fff0000)
	outcome, err := installOneKernelProgram(allow)
	if err != nil || outcome != "EXIT_0_AFTER_INSTALL" {
		t.Fatalf("ALLOW installation = %q, %v", outcome, err)
	}
	kill := testSockFilterBytes(0x06, 0x80000000)
	outcome, err = installOneKernelProgram(kill)
	if err != nil || outcome != "SIGSYS_AFTER_INSTALL" {
		t.Fatalf("KILL installation = %q, %v", outcome, err)
	}
	invalidOpcode := testSockFilterBytes(0xffff, 0)
	if err := rejectOneKernelProgram(invalidOpcode, 22); err != nil {
		t.Fatalf("invalid opcode was not rejected with EINVAL: %v", err)
	}
	outOfBoundsJump := append(
		testSockFilterBytes(0x05, 10),
		testSockFilterBytes(0x06, 0x7fff0000)...,
	)
	if err := rejectOneKernelProgram(outOfBoundsJump, 22); err != nil {
		t.Fatalf("out-of-bounds jump was not rejected with EINVAL: %v", err)
	}
	tooLong := make([]byte, 4097*8)
	for index := 0; index < 4097; index++ {
		binary.LittleEndian.PutUint16(tooLong[index*8:index*8+2], 0x06)
		binary.LittleEndian.PutUint32(tooLong[index*8+4:index*8+8], 0x7fff0000)
	}
	if err := rejectOneKernelProgram(tooLong, 22); err != nil {
		t.Fatalf("4097-instruction path was not rejected with EINVAL: %v", err)
	}
}

func testSockFilterBytes(code uint16, value uint32) []byte {
	raw := make([]byte, 8)
	binary.LittleEndian.PutUint16(raw[:2], code)
	binary.LittleEndian.PutUint32(raw[4:8], value)
	return raw
}

func TestParseVariantsRequiresExactClosedInventory(t *testing.T) {
	want := []uint8{0, 1, 2, 3, 4, 5, 6, 7}
	got, err := parseVariants("0,1,2,3,4,5,6,7")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("variants = %v, want %v", got, want)
	}
	for _, invalid := range []string{
		"", "0,1,2,3,4,5,6", "0,1,2,3,4,5,6,7,7", "0,1,2,3,4,5,7,6",
		"00,1,2,3,4,5,6,7", "0,1,2,3,4,5,6,8", "0,1,2,3,4,5,6,07",
	} {
		if _, err := parseVariants(invalid); err == nil {
			t.Fatalf("invalid variant inventory %q passed", invalid)
		}
	}
}

func TestReadRegularNoFollowRejectsSymlinkAndOverflow(t *testing.T) {
	directory := t.TempDir()
	regular := filepath.Join(directory, "regular")
	if err := os.WriteFile(regular, []byte("exact"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := readRegularNoFollow(regular, 5)
	if err != nil || string(raw) != "exact" {
		t.Fatalf("bounded regular read = %q, %v", raw, err)
	}
	if _, err := readRegularNoFollow(regular, 4); err == nil {
		t.Fatal("oversize regular file passed")
	}
	symlink := filepath.Join(directory, "link")
	if err := os.Symlink(regular, symlink); err != nil {
		t.Fatal(err)
	}
	if _, err := readRegularNoFollow(symlink, 5); err == nil {
		t.Fatal("symlink input passed")
	}
}

func TestSchemaDigestHasNoCompatibilityFallback(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(workingDirectory); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})
	if _, err := schemaDigest(); err == nil ||
		!strings.Contains(err.Error(), "exact policy-template schema") {
		t.Fatalf("missing exact schema did not fail closed: %v", err)
	}
}

func TestCommandSurfaceFailsClosed(t *testing.T) {
	for _, arguments := range [][]string{
		nil,
		{"unknown"},
		{"compile"},
		{"resolve"},
		{"verify"},
		{"finalize"},
	} {
		if err := run(arguments); err == nil {
			t.Fatalf("incomplete command %v passed", arguments)
		}
	}
}

func TestRenameNoReplaceNeverOverwritesRacedDestination(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "source")
	destination := filepath.Join(directory, "destination")
	if err := os.WriteFile(source, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("destination"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameNoReplace(source, destination); err == nil {
		t.Fatal("no-replace publication overwrote an existing destination")
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "destination" {
		t.Fatalf("destination changed after rejected publication: %q, %v", got, err)
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "source" {
		t.Fatalf("source disappeared after rejected publication: %q, %v", got, err)
	}

	newDestination := filepath.Join(directory, "new-destination")
	if err := renameNoReplace(source, newDestination); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(newDestination); err != nil || string(got) != "source" {
		t.Fatalf("successful publication mismatch: %q, %v", got, err)
	}
}

func TestRollbackRefusesReplacementIdentity(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "published")
	if err := os.WriteFile(path, []byte("owned"), 0o600); err != nil {
		t.Fatal(err)
	}
	identity, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeOwnedPublishedPath(path, identity, false); err == nil {
		t.Fatal("rollback removed or accepted a replacement identity")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "replacement" {
		t.Fatalf("replacement was changed by rollback: %q, %v", raw, err)
	}
}

func TestExactHiddenFunctionAndCallsiteELFClosure(t *testing.T) {
	raw := seccompELFFixture(t, []int{16}, nil, false)
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	symbol, function, err := exactHiddenFunction(file, "tetra_call", ".text")
	if err != nil {
		t.Fatal(err)
	}
	start, post, err := exactSyscallInFunction(symbol, function, 16)
	if err != nil {
		t.Fatal(err)
	}
	if start != 0x401010 || post != 0x401012 {
		t.Fatalf("callsite addresses = %#x/%#x", start, post)
	}
	if err := rejectELFRelocationOverlap(file, start, post); err != nil {
		t.Fatal(err)
	}
	if _, _, err := exactHiddenFunction(file, "tetra_call", ".wrong"); err == nil {
		t.Fatal("declared section substitution passed")
	}

	duplicateOpcode := seccompELFFixture(t, []int{8, 16}, nil, false)
	duplicateFile, err := elf.NewFile(bytes.NewReader(duplicateOpcode))
	if err != nil {
		t.Fatal(err)
	}
	defer duplicateFile.Close()
	duplicateSymbol, duplicateFunction, err := exactHiddenFunction(
		duplicateFile,
		"tetra_call",
		".text",
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := exactSyscallInFunction(duplicateSymbol, duplicateFunction, 16); err == nil {
		t.Fatal("function with a second syscall opcode passed")
	}

	duplicateSymbolRaw := seccompELFFixture(t, []int{16}, nil, true)
	duplicateSymbolFile, err := elf.NewFile(bytes.NewReader(duplicateSymbolRaw))
	if err != nil {
		t.Fatal(err)
	}
	defer duplicateSymbolFile.Close()
	if _, _, err := exactHiddenFunction(duplicateSymbolFile, "tetra_call", ".text"); err == nil {
		t.Fatal("duplicate exact hidden STT_FUNC passed")
	}
}

func TestCallsiteRejectsInstructionAndPostLabelRelocations(t *testing.T) {
	for _, relocation := range []uint64{0x40100f, 0x401010, 0x401012} {
		raw := seccompELFFixture(t, []int{16}, &relocation, false)
		file, err := elf.NewFile(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		err = rejectELFRelocationOverlap(file, 0x401010, 0x401012)
		file.Close()
		if err == nil {
			t.Fatalf("overlapping relocation at %#x passed", relocation)
		}
	}
	nonoverlap := uint64(0x401008)
	raw := seccompELFFixture(t, []int{16}, &nonoverlap, false)
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := rejectELFRelocationOverlap(file, 0x401010, 0x401012); err != nil {
		t.Fatalf("nonoverlapping relocation rejected: %v", err)
	}
}

func TestCheckedPostIPRejectsOverflow(t *testing.T) {
	if _, err := checkedAddU64(^uint64(0), 1); err == nil {
		t.Fatal("u64 address overflow passed")
	}
	symbol := elf.Symbol{Value: ^uint64(0) - 1}
	if _, _, err := exactSyscallInFunction(symbol, []byte{0x0f, 0x05}, 0); err == nil {
		t.Fatal("overflowing post label passed")
	}
}

func seccompELFFixture(
	t *testing.T,
	syscallOffsets []int,
	relocationOffset *uint64,
	duplicateSymbol bool,
) []byte {
	t.Helper()
	const textAddress = uint64(0x401000)
	text := bytes.Repeat([]byte{0x90}, 64)
	for _, offset := range syscallOffsets {
		if offset < 0 || offset+2 > 32 {
			t.Fatalf("invalid fixture syscall offset %d", offset)
		}
		text[offset], text[offset+1] = 0x0f, 0x05
	}
	stringTable := []byte("\x00tetra_call\x00")
	symbolCount := 2
	if duplicateSymbol {
		symbolCount++
	}
	symbolTable := make([]byte, symbolCount*24)
	writeSymbol := func(index int) {
		offset := index * 24
		binary.LittleEndian.PutUint32(symbolTable[offset:offset+4], 1)
		symbolTable[offset+4] = byte(elf.STT_FUNC)
		symbolTable[offset+5] = byte(elf.STV_HIDDEN)
		binary.LittleEndian.PutUint16(symbolTable[offset+6:offset+8], 1)
		binary.LittleEndian.PutUint64(symbolTable[offset+8:offset+16], textAddress)
		binary.LittleEndian.PutUint64(symbolTable[offset+16:offset+24], 32)
	}
	writeSymbol(1)
	if duplicateSymbol {
		writeSymbol(2)
	}
	relocations := []byte{}
	if relocationOffset != nil {
		relocations = make([]byte, 24)
		binary.LittleEndian.PutUint64(relocations[0:8], *relocationOffset)
		binary.LittleEndian.PutUint64(relocations[8:16], uint64(1)<<32|uint64(elf.R_X86_64_64))
	}
	sectionNames := []byte("\x00.text\x00.symtab\x00.strtab\x00.rela.text\x00.shstrtab\x00")

	raw := make([]byte, 0x100)
	copy(raw[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(raw[16:18], uint16(elf.ET_EXEC))
	binary.LittleEndian.PutUint16(raw[18:20], uint16(elf.EM_X86_64))
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint64(raw[24:32], textAddress)
	binary.LittleEndian.PutUint16(raw[52:54], 64)
	binary.LittleEndian.PutUint16(raw[54:56], 56)
	binary.LittleEndian.PutUint16(raw[58:60], 64)
	binary.LittleEndian.PutUint16(raw[60:62], 6)
	binary.LittleEndian.PutUint16(raw[62:64], 5)

	appendSection := func(data []byte, alignment int) uint64 {
		for len(raw)%alignment != 0 {
			raw = append(raw, 0)
		}
		offset := uint64(len(raw))
		raw = append(raw, data...)
		return offset
	}
	textOffset := appendSection(text, 16)
	stringOffset := appendSection(stringTable, 1)
	symbolOffset := appendSection(symbolTable, 8)
	relocationFileOffset := appendSection(relocations, 8)
	sectionNameOffset := appendSection(sectionNames, 1)
	for len(raw)%8 != 0 {
		raw = append(raw, 0)
	}
	sectionHeaderOffset := uint64(len(raw))
	raw = append(raw, make([]byte, 6*64)...)
	binary.LittleEndian.PutUint64(raw[40:48], sectionHeaderOffset)

	writeSection := func(index int, name uint32, sectionType elf.SectionType, flags elf.SectionFlag, address, offset, size uint64, link, info uint32, alignment, entrySize uint64) {
		base := int(sectionHeaderOffset) + index*64
		binary.LittleEndian.PutUint32(raw[base:base+4], name)
		binary.LittleEndian.PutUint32(raw[base+4:base+8], uint32(sectionType))
		binary.LittleEndian.PutUint64(raw[base+8:base+16], uint64(flags))
		binary.LittleEndian.PutUint64(raw[base+16:base+24], address)
		binary.LittleEndian.PutUint64(raw[base+24:base+32], offset)
		binary.LittleEndian.PutUint64(raw[base+32:base+40], size)
		binary.LittleEndian.PutUint32(raw[base+40:base+44], link)
		binary.LittleEndian.PutUint32(raw[base+44:base+48], info)
		binary.LittleEndian.PutUint64(raw[base+48:base+56], alignment)
		binary.LittleEndian.PutUint64(raw[base+56:base+64], entrySize)
	}
	writeSection(
		1,
		1,
		elf.SHT_PROGBITS,
		elf.SHF_ALLOC|elf.SHF_EXECINSTR,
		textAddress,
		textOffset,
		uint64(len(text)),
		0,
		0,
		16,
		0,
	)
	writeSection(
		2,
		7,
		elf.SHT_SYMTAB,
		0,
		0,
		symbolOffset,
		uint64(len(symbolTable)),
		3,
		uint32(symbolCount),
		8,
		24,
	)
	writeSection(3, 15, elf.SHT_STRTAB, 0, 0, stringOffset, uint64(len(stringTable)), 0, 0, 1, 0)
	writeSection(
		4,
		23,
		elf.SHT_RELA,
		0,
		0,
		relocationFileOffset,
		uint64(len(relocations)),
		2,
		1,
		8,
		24,
	)
	writeSection(
		5,
		34,
		elf.SHT_STRTAB,
		0,
		0,
		sectionNameOffset,
		uint64(len(sectionNames)),
		0,
		0,
		1,
		0,
	)
	return raw
}
