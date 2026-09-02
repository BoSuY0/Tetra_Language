package main

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"tetra_language/tools/internal/controlseal"
	"tetra_language/tools/internal/seccompc"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

type projectCLIOptions struct {
	mode       string
	inputFD    int
	outputFD   int
	inputSize  int64
	templateFD int
	schemaFD   int
	elfFD      int
}

const controlSealCallsiteELFLocator = "tools/scriptstest/release_v10/testdata/" +
	"control_seal_v3_runtime/control-seal-callsites.elf"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func parseProjectCLI(arguments []string) (projectCLIOptions, error) {
	if equalArguments(arguments, []string{"policy-template", "--output-fd", "3"}) {
		return projectCLIOptions{mode: "policy-template", outputFD: 3}, nil
	}
	if equalArguments(arguments, []string{"callsite-assembly", "--output-fd", "3"}) {
		return projectCLIOptions{mode: "callsite-assembly", outputFD: 3}, nil
	}
	if equalArguments(arguments, []string{
		"callsite-manifest",
		"--template-fd", "3",
		"--schema-fd", "4",
		"--elf-fd", "5",
		"--output-fd", "6",
	}) {
		return projectCLIOptions{
			mode: "callsite-manifest", templateFD: 3, schemaFD: 4,
			elfFD: 5, outputFD: 6,
		}, nil
	}
	if equalArguments(arguments, []string{
		"raw-bundle", "--raw-evidence-fd", "3", "--output-fd", "4",
	}) {
		return projectCLIOptions{
			mode: "raw-bundle", inputFD: 3, outputFD: 4,
			inputSize: controlseal.RawBundleBytesV2,
		}, nil
	}
	return projectCLIOptions{}, errors.New("CSE3007: exact descriptor-only argv is required")
}

func equalArguments(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	for index := range expected {
		if actual[index] != expected[index] {
			return false
		}
	}
	return true
}

func run(arguments []string, stdout, stderr io.Writer) int {
	options, err := parseProjectCLI(arguments)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var projected []byte
	switch options.mode {
	case "policy-template":
		var buffer byteWriter
		if err := projectPolicyTemplate(&buffer); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		projected = buffer.bytes
	case "callsite-assembly":
		var buffer byteWriter
		if err := projectCallsiteAssembly(&buffer); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		projected = buffer.bytes
	case "callsite-manifest":
		templateRaw, err := readBoundedRegularFD(options.templateFD, 2<<20)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		schemaRaw, err := readBoundedRegularFD(options.schemaFD, 2<<20)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		elfRaw, err := readBoundedRegularFD(options.elfFD, 1<<30)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		projected, err = projectCallsiteManifest(
			templateRaw, schemaRaw, elfRaw, controlSealCallsiteELFLocator,
		)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "raw-bundle":
		raw, err := readExactRegularFD(options.inputFD, options.inputSize)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		projected, err = projectRawBundle(raw)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	default:
		fmt.Fprintln(stderr, "CSE3007: unsupported projection")
		return 1
	}
	if err := writeEmptyRegularFD(options.outputFD, projected); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

type byteWriter struct {
	bytes []byte
}

func (writer *byteWriter) Write(raw []byte) (int, error) {
	writer.bytes = append(writer.bytes, raw...)
	return len(raw), nil
}

func projectPolicyTemplate(output io.Writer) error {
	_, raw, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		return fmt.Errorf("CSE3007: build policy template: %w", err)
	}
	if _, err := output.Write(raw); err != nil {
		return fmt.Errorf("CSE3007: write policy template: %w", err)
	}
	return nil
}

func projectCallsiteAssembly(output io.Writer) error {
	template, _, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		return fmt.Errorf("CSE3007: build callsite template: %w", err)
	}
	var assembly strings.Builder
	assembly.WriteString(
		".text\n" +
			".p2align 5\n" +
			".globl _start\n" +
			".hidden _start\n" +
			".type _start, @function\n" +
			"_start:\n" +
			"\txorl %edi, %edi\n" +
			"\tmovl $60, %eax\n" +
			"\tsyscall\n" +
			"\tud2\n" +
			".size _start, .-_start\n",
	)
	for _, callsite := range template.Callsites {
		fmt.Fprintf(
			&assembly,
			".p2align 5\n.globl %s\n.hidden %s\n.type %s, @function\n%s:\n"+
				"\t.rept 16\n\tnop\n\t.endr\n\tsyscall\n\tret\n.size %s, .-%s\n",
			callsite.Symbol, callsite.Symbol, callsite.Symbol, callsite.Symbol,
			callsite.Symbol, callsite.Symbol,
		)
	}
	assembly.WriteString(".section .note.GNU-stack,\"\",@progbits\n")
	if _, err := io.WriteString(output, assembly.String()); err != nil {
		return fmt.Errorf("CSE3007: write callsite assembly: %w", err)
	}
	return nil
}

func projectCallsiteManifest(
	templateRaw []byte,
	schemaRaw []byte,
	elfRaw []byte,
	elfLocator string,
) ([]byte, error) {
	template, _, err := seccompc.ParseTemplate(templateRaw)
	if err != nil {
		return nil, fmt.Errorf("CSE3007: parse policy template: %w", err)
	}
	schemaSHA := sha256.Sum256(schemaRaw)
	bundle, err := seccompc.Compile(
		templateRaw,
		seccompc.CompileOptions{SchemaSHA256: schemaSHA},
	)
	if err != nil {
		return nil, fmt.Errorf("CSE3007: compile policy template: %w", err)
	}
	if err := validateCallsiteELF(template, elfRaw); err != nil {
		return nil, err
	}
	if elfLocator != controlSealCallsiteELFLocator {
		return nil, errors.New("CSE3007: callsite ELF locator drifted")
	}
	elfSHA := sha256.Sum256(elfRaw)
	elfSetHasher := sha256.New()
	_, _ = elfSetHasher.Write([]byte("tetra.control-seal.final-elf-set.v2\x00"))
	var role [4]byte
	binary.LittleEndian.PutUint32(role[:], 3)
	_, _ = elfSetHasher.Write(role[:])
	for _, imageRole := range []uint32{5, 6, 7} {
		binary.LittleEndian.PutUint32(role[:], imageRole)
		_, _ = elfSetHasher.Write(role[:])
		_, _ = elfSetHasher.Write(elfSHA[:])
	}
	elfSetSHA := elfSetHasher.Sum(nil)
	manifest := &seccompc.CallsiteManifest{
		Schema: "tetra.control-seal.seccomp-callsite-manifest.v1",
		ABI:    1, Target: seccompc.Target,
		CompilerProjectionSHA256: hex.EncodeToString(bundle.ProjectionSHA256[:]),
	}
	specs := []struct {
		role            string
		roleUpper       string
		variant         uint8
		selectedProgram string
		messageCount    uint16
		nonMessagePlan  []string
	}{
		{
			role: "candidate", roleUpper: "CANDIDATE", variant: 5,
			selectedProgram: "C5_R2", messageCount: 10,
			nonMessagePlan: []string{
				"C5_ADOPTION_TUPLES", "C5_RECEIPT_TUPLES",
				"C5_PROC_OPEN_TUPLES", "C5_CLOSE_PROOF_TUPLES",
				"C5_SELF_STOP_TUPLES", "C5_POST_CONT_TUPLES",
			},
		},
		{
			role: "worker", roleUpper: "WORKER", variant: 6,
			selectedProgram: "C6_W2", messageCount: 9,
			nonMessagePlan: []string{
				"C6_BOOTSTRAP_FD_AUDIT_TUPLES", "C6_PROC_ADOPTION_AUDIT_TUPLES",
				"C6_RECEIPT_READ_TUPLES", "C6_PROC_METADATA_READ_TUPLES",
				"C6_PROC_MEM_PREAD_TUPLES", "C6_RESULT_WRITE_SEAL_TUPLES",
				"C6_CLOSE_EXIT_TUPLES",
			},
		},
		{
			role: "controller", roleUpper: "CONTROLLER", variant: 7,
			selectedProgram: "C7_R2", messageCount: 12,
			nonMessagePlan: []string{
				"C7_CHILD_LAUNCH_TUPLES", "C7_TRACE_DEADLINE_TUPLES",
				"C7_POST_READY_OBJECT_TUPLES",
				"C7_RECEIPT_READBACK_FSTAT_TUPLES",
				"C7_RECEIPT_READBACK_PREAD64_TUPLES",
				"C7_RECEIPT_READBACK_FCNTL_TUPLES",
				"C7_STOP_CONT_REAP_TUPLES",
				"C7_RESULT_VERIFY_CLOSE_TUPLES",
			},
		},
	}
	for _, spec := range specs {
		role := seccompc.ManifestRole{
			Role: spec.role, Variant: spec.variant,
			SelectedProgram: spec.selectedProgram,
			ELFOwner: seccompc.ManifestELFOwner{
				Path: elfLocator, SHA256: hex.EncodeToString(elfSHA[:]),
				LoadBias:     "0000000000000000",
				ELFSetSHA256: hex.EncodeToString(elfSetSHA),
			},
			MessageTupleCount: spec.messageCount,
			NonMessagePlan:    append([]string(nil), spec.nonMessagePlan...),
			ForbiddenAliasOperations: []string{
				"COPY_FILE_RANGE", "DUP", "F_DUPFD", "F_DUPFD_CLOEXEC",
				"IO_URING_REGISTER", "MMAP", "PATH_REOPEN", "PIDFD_GETFD",
				"PROCESS_VM_READV", "PROCESS_VM_WRITEV", "PTRACE",
				"SECOND_SCM_RIGHTS",
			},
		}
		for _, callsite := range template.Callsites {
			if callsite.Role != spec.roleUpper {
				continue
			}
			role.Callsites = append(role.Callsites, seccompc.ManifestCallsite{
				ID: callsite.ID, Symbol: callsite.Symbol,
				Section: callsite.Section, SyscallOffset: callsite.SyscallOffset,
			})
		}
		role.Sources, err = controlSealManifestSources(template, spec.variant)
		if err != nil {
			return nil, err
		}
		manifest.Roles = append(manifest.Roles, role)
	}
	if err := seccompc.ValidateCallsiteManifest(manifest); err != nil {
		return nil, fmt.Errorf("CSE3007: validate callsite manifest: %w", err)
	}
	raw, err := seccompc.MarshalCanonical(manifest)
	if err != nil {
		return nil, fmt.Errorf("CSE3007: encode callsite manifest: %w", err)
	}
	return raw, nil
}

func controlSealManifestSources(
	template *seccompc.Template,
	variant uint8,
) ([]seccompc.ResolvedSource, error) {
	sources := make([]seccompc.ResolvedSource, 0)
	for sourceIndex, source := range template.Sources {
		count := source.CardinalityByVariant[variant]
		if count == 0 {
			continue
		}
		resolved := seccompc.ResolvedSource{
			ID: source.ID, Rows: make([][]string, count),
		}
		for row := range resolved.Rows {
			resolved.Rows[row] = make([]string, len(source.Fields))
			for field, definition := range source.Fields {
				value := uint64(0x1000+sourceIndex*0x100) +
					uint64(row*len(source.Fields)+field)
				if definition.Width == 32 {
					value &= 0xffff_ffff
				}
				resolved.Rows[row][field] = fmt.Sprintf("%016x", value)
			}
		}
		sources = append(sources, resolved)
	}
	byID := make(map[string]*seccompc.ResolvedSource, len(sources))
	for index := range sources {
		byID[sources[index].ID] = &sources[index]
	}
	messageID := fmt.Sprintf("C%d_TERMINAL_MSG_TUPLES", variant)
	message := byID[messageID]
	if message == nil {
		return nil, errors.New("CSE3007: terminal message source is absent")
	}
	fds := map[uint8][]uint64{
		5: {3, 3, 3, 3, 3, 3, 3, 196, 196, 196},
		6: {3, 3, 3, 199, 199, 199, 199, 3, 3},
		7: {301, 301, 301, 301, 302, 302, 302, 301, 301, 301, 302, 302},
	}[variant]
	flags := map[uint8][]uint64{
		5: {0, 0, 0x40000000, 0, 0, 0, 0, 0, 0, 0},
		6: {0x40000000, 0, 0, 0x40000000, 0, 0, 0, 0, 0},
		7: {0x40000000, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	}[variant]
	messageBase := map[uint8]uint64{5: 0x0060_0000, 6: 0x0060_1000, 7: 0x0060_2000}[variant]
	for row := range message.Rows {
		message.Rows[row] = []string{
			fmt.Sprintf("%016x", fds[row]),
			fmt.Sprintf("%016x", messageBase+2320),
			fmt.Sprintf("%016x", flags[row]),
		}
	}
	if variant == 6 {
		preads := byID["C6_PROC_MEM_PREAD_TUPLES"]
		if preads == nil || len(preads.Rows) != 22 {
			return nil, errors.New("CSE3007: worker pread source is absent")
		}
		lengths := []uint64{
			4096, 4096, 65536, 65536, 65536, 65536,
			65536, 65536, 65536, 65536, 4096,
		}
		offsets := []uint64{
			0x1000_0000, 0x1000_2000,
			0x2000_0000, 0x2001_0000, 0x2002_0000, 0x2003_0000,
			0x2004_0000, 0x2005_0000, 0x2006_0000, 0x2007_0000,
			0x2008_0000,
		}
		buffer := uint64(0x0070_0000)
		for row := range preads.Rows {
			length := lengths[row%11]
			preads.Rows[row] = []string{
				"00000000000000c9",
				fmt.Sprintf("%016x", buffer),
				fmt.Sprintf("%016x", length),
				fmt.Sprintf("%016x", offsets[row%11]),
			}
			buffer += length + 4096
		}
	}
	if variant == 7 {
		const monitorFD = uint64(0x1e00)
		fstat := byID["C7_RECEIPT_READBACK_FSTAT_TUPLES"]
		pread := byID["C7_RECEIPT_READBACK_PREAD64_TUPLES"]
		fcntl := byID["C7_RECEIPT_READBACK_FCNTL_TUPLES"]
		if fstat == nil || len(fstat.Rows) != 2 ||
			pread == nil || len(pread.Rows) != 1 ||
			fcntl == nil || len(fcntl.Rows) != 3 {
			return nil, errors.New("CSE3007: controller receipt-readback sources are absent")
		}
		fstat.Rows[0] = []string{
			fmt.Sprintf("%016x", monitorFD),
			"0000000000602118",
		}
		fstat.Rows[1] = []string{
			fmt.Sprintf("%016x", monitorFD),
			"0000000000602218",
		}
		pread.Rows[0] = []string{
			fmt.Sprintf("%016x", monitorFD),
			"0000000000602158",
			"00000000000000a0",
			"0000000000000000",
		}
		for index, command := range []uint64{3, 1, 1034} {
			fcntl.Rows[index] = []string{
				fmt.Sprintf("%016x", monitorFD),
				fmt.Sprintf("%016x", command),
				"0000000000000000",
			}
		}
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].ID < sources[j].ID })
	return sources, nil
}

func validateCallsiteELF(template *seccompc.Template, raw []byte) error {
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("CSE3007: parse callsite ELF: %w", err)
	}
	defer file.Close()
	if file.Class != elf.ELFCLASS64 || file.Data != elf.ELFDATA2LSB ||
		file.Machine != elf.EM_X86_64 || file.Type != elf.ET_EXEC {
		return errors.New("CSE3007: callsite ELF identity mismatch")
	}
	symbols, err := file.Symbols()
	if err != nil {
		return fmt.Errorf("CSE3007: read callsite ELF symbols: %w", err)
	}
	for _, callsite := range template.Callsites {
		var matches []elf.Symbol
		for _, symbol := range symbols {
			if symbol.Name == callsite.Symbol &&
				elf.ST_TYPE(symbol.Info) == elf.STT_FUNC &&
				elf.ST_VISIBILITY(symbol.Other) == elf.STV_HIDDEN {
				matches = append(matches, symbol)
			}
		}
		if len(matches) != 1 {
			return fmt.Errorf(
				"CSE3007: callsite ELF has %d hidden functions named %s",
				len(matches), callsite.Symbol,
			)
		}
		symbol := matches[0]
		if symbol.Section == elf.SHN_UNDEF ||
			int(symbol.Section) >= len(file.Sections) {
			return fmt.Errorf("CSE3007: callsite %s section is invalid", callsite.ID)
		}
		section := file.Sections[symbol.Section]
		sectionRaw, err := section.Data()
		if err != nil || section.Name != callsite.Section ||
			symbol.Value < section.Addr {
			return fmt.Errorf("CSE3007: callsite %s section mismatch", callsite.ID)
		}
		start := symbol.Value - section.Addr
		if start > uint64(len(sectionRaw)) ||
			symbol.Size > uint64(len(sectionRaw))-start {
			return fmt.Errorf("CSE3007: callsite %s byte range mismatch", callsite.ID)
		}
		functionRaw := sectionRaw[start : start+symbol.Size]
		offset, err := strconv.ParseUint(callsite.SyscallOffset, 16, 32)
		if err != nil || offset+2 > uint64(len(functionRaw)) ||
			!bytes.Equal(functionRaw[offset:offset+2], []byte{0x0f, 0x05}) ||
			bytes.Count(functionRaw, []byte{0x0f, 0x05}) != 1 {
			return fmt.Errorf("CSE3007: callsite %s syscall opcode mismatch", callsite.ID)
		}
	}
	return nil
}

func projectRawBundle(raw []byte) ([]byte, error) {
	root, err := controlseal.ValidateRawBundleV2(raw)
	if err != nil {
		return nil, err
	}
	bundleSHA := sha256.Sum256(raw)
	value := map[string]any{
		"schema":                   "tetra.control-seal.raw-archive-index.v1",
		"raw_bundle_sha256":        hex.EncodeToString(bundleSHA[:]),
		"raw_bundle_bytes_u64":     "3510272",
		"raw_evidence_root_sha256": hex.EncodeToString(root[:]),
		"raw_object_count":         14,
		"promotion_eligible":       false,
	}
	encoded, err := seccompc.MarshalCanonical(value)
	if err != nil {
		return nil, fmt.Errorf("CSE3007: encode archive index: %w", err)
	}
	if _, err := canonical.CanonicalizeBounded(encoded, 4096); err != nil {
		return nil, fmt.Errorf("CSE3007: replay archive index: %w", err)
	}
	return encoded, nil
}

func readExactRegularFD(fd int, size int64) ([]byte, error) {
	raw, err := readBoundedRegularFD(fd, size)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != size {
		return nil, errors.New("CSE3007: input descriptor has the wrong size")
	}
	return raw, nil
}

func readBoundedRegularFD(fd int, maximum int64) ([]byte, error) {
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if file == nil {
		return nil, errors.New("CSE3007: input descriptor is unavailable")
	}
	before, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() ||
		before.Size() < 1 || before.Size() > maximum {
		return nil, errors.New("CSE3007: input descriptor is not the exact regular object")
	}
	raw := make([]byte, before.Size())
	if _, err := file.ReadAt(raw, 0); err != nil {
		return nil, fmt.Errorf("CSE3007: read input descriptor: %w", err)
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) || after.Size() != before.Size() {
		return nil, errors.New("CSE3007: input descriptor changed during read")
	}
	return raw, nil
}

func writeEmptyRegularFD(fd int, raw []byte) error {
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if file == nil {
		return errors.New("CSE3007: output descriptor is unavailable")
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		return errors.New("CSE3007: output descriptor is not a new empty regular object")
	}
	if written, err := file.WriteAt(raw, 0); err != nil || written != len(raw) {
		if err == nil {
			err = io.ErrShortWrite
		}
		return fmt.Errorf("CSE3007: write output descriptor: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("CSE3007: sync output descriptor: %w", err)
	}
	return nil
}
