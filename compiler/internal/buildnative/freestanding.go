package buildnative

import (
	"bytes"
	"debug/elf"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/arch/x86/x86asm"
	"tetra_language/compiler/internal/backend/x86assembly"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/nativeobj"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/target"
)

func WriteFreestanding(
	output string, tgt target.Target, opt buildapi.BuildOptions, objects []*tobj.Object,
	assembly []string,
) error {
	raw, err := nativeobj.MarshalUnits(tgt.Triple, objects)
	if err != nil {
		return err
	}
	if opt.Emit == buildapi.EmitNativeObject && len(assembly) == 0 {
		if opt.CodeModel == "kernel" {
			if err := validateKernelObject(raw, opt); err != nil {
				return err
			}
		}
		return withNativeOutput(output, func(_, out string) error {
			return os.WriteFile(out, raw, 0o644)
		})
	}
	inputs, err := readNativeLinkInputs(opt)
	if err != nil {
		return err
	}
	tool := opt.Linker
	switch tool {
	case "":
		tool = defaultFreestandingLinker()
	case "lld":
		tool = "ld.lld"
	case "ld":
	default:
		return fmt.Errorf("freestanding images require --linker=ld or --linker=lld")
	}
	emulation := "elf_x86_64"
	if tgt.Arch == target.ArchX86 {
		emulation = "elf_i386"
	}
	var assembled []byte
	if len(assembly) > 0 {
		assembled, err = x86assembly.Assemble(strings.Join(assembly, "\n"), tgt.RegisterWidthBits)
		if err != nil {
			return err
		}
		if opt.NoSSE {
			if err := validateFreestandingAssembly(assembled, tgt.RegisterWidthBits, opt); err != nil {
				return err
			}
		}
	}
	entry := "_start"
	var start, kernelMain bool
	for _, obj := range objects {
		for _, sym := range obj.Symbols {
			if sym.NativeExport {
				start = start || sym.Name == "_start"
				kernelMain = kernelMain || sym.Name == "kernel_main"
			}
		}
	}
	if !start && kernelMain && len(inputs.objects) == 0 && len(assembly) == 0 {
		entry = "kernel_main"
	}
	return withNativeOutput(output, func(dir, out string) error {
		member, err := writeNativeMember(dir, tgt.Triple, raw)
		if err != nil {
			return err
		}
		members := []string{member}
		if len(assembled) != 0 {
			path := filepath.Join(dir, "global-asm.o")
			if err := os.WriteFile(path, assembled, 0o644); err != nil {
				return err
			}
			members = append(members, path)
		}
		if opt.Emit == buildapi.EmitNativeObject {
			args := append([]string{"-m", emulation, "-r", "-o", out}, members...)
			if err := runNativeTool("", tool, args...); err != nil {
				return err
			}
			if opt.CodeModel == "kernel" {
				linked, err := os.ReadFile(out)
				if err != nil {
					return err
				}
				return validateKernelObject(linked, opt)
			}
			return nil
		}
		args := []string{"-m", emulation, "-static", "--no-dynamic-linker", "--build-id=none", "-o", out}
		if inputs.script == "" {
			args = append(args, "--fatal-warnings", "-e", entry)
			if opt.CodeModel == "kernel" {
				args = append(args, "-Ttext=0xffffffff80000000")
			}
		}
		if opt.Emit == buildapi.EmitBinary {
			args = append(args, "--oformat=binary")
		}
		args = append(args, members...)
		// Resolve includes in linker scripts relative to the build invocation.
		return runNativeTool("", tool, append(args, inputs.args(false, false)...)...)
	})
}

func validateFreestandingAssembly(raw []byte, bits int, opt buildapi.BuildOptions) error {
	obj, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	for _, sec := range obj.Sections {
		if sec.Flags&elf.SHF_EXECINSTR == 0 {
			continue
		}
		code, err := sec.Data()
		if err != nil {
			return err
		}
		if err := ValidateFreestandingCode(code, bits, opt); err != nil {
			return fmt.Errorf("global_asm section %s: %w", sec.Name, err)
		}
	}
	return nil
}

// The emitter uses explicit stack frames. Also check the instruction stream
// at the object boundary, independently of the IR and the selected backend.
func ValidateFreestandingCode(code []byte, bits int, opt buildapi.BuildOptions) error {
	for offset := 0; offset < len(code); {
		if bits == 64 && bytes.HasPrefix(code[offset:], []byte{0xf3, 0x0f, 0x1e, 0xfa}) {
			offset += 4 // ENDBR64
			continue
		}
		inst, err := x86asm.Decode(code[offset:], bits)
		if err != nil || inst.Op == 0 || inst.Len == 0 {
			return fmt.Errorf("cannot verify freestanding instruction at offset %#x", offset)
		}
		offset += inst.Len
		op := inst.Op.String()
		if opt.KernelReturnThunk && op == "RET" {
			return fmt.Errorf("kernel code contains a plain return in a return-thunk build")
		}
		int80 := inst.Op == x86asm.INT && inst.Args[0] == x86asm.Imm(0x80)
		if op == "SYSCALL" || op == "SYSENTER" || int80 {
			return fmt.Errorf("freestanding code cannot issue userland system calls (%s)", op)
		}
		if opt.NoSSE && (strings.HasPrefix(op, "F") || op == "EMMS" ||
			strings.HasPrefix(op, "VZERO") || strings.Contains(op, "MXCSR") ||
			strings.HasPrefix(op, "XSAVE") || strings.HasPrefix(op, "XRSTOR")) {
			return fmt.Errorf("--no-sse prohibits floating-point or SIMD instruction %s", op)
		}
		for _, arg := range inst.Args {
			switch a := arg.(type) {
			case x86asm.Reg:
				r := a.String()
				if opt.NoSSE && (strings.HasPrefix(r, "X") || strings.HasPrefix(r, "Y") ||
					strings.HasPrefix(r, "Z") || strings.HasPrefix(r, "MM")) {
					return fmt.Errorf("--no-sse prohibits register %s", r)
				}
			case x86asm.Mem:
				stackBase := a.Base == x86asm.RSP || a.Base == x86asm.ESP
				adjustSP := inst.Op == x86asm.LEA && inst.Args[0] == a.Base && a.Index == 0
				if opt.NoRedZone && stackBase && a.Disp < 0 && !adjustSP {
					return fmt.Errorf("--no-red-zone prohibits a negative stack displacement")
				}
			}
		}
	}
	return nil
}
