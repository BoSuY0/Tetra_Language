package buildnative

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/arch/x86/x86asm"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/nativeobj"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/target"
)

func WriteFreestanding(
	output string, tgt target.Target, opt buildapi.BuildOptions, objects []*tobj.Object,
) error {
	raw, err := nativeobj.MarshalUnits(tgt.Triple, objects)
	if err != nil {
		return err
	}
	if opt.Emit == buildapi.EmitNativeObject {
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
		tool = "ld"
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
	if !start && kernelMain && len(inputs.objects) == 0 {
		entry = "kernel_main"
	}
	return withNativeOutput(output, func(dir, out string) error {
		member, err := writeNativeMember(dir, tgt.Triple, raw)
		if err != nil {
			return err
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
		args = append(args, member)
		// Resolve includes in linker scripts relative to the build invocation.
		return runNativeTool("", tool, append(args, inputs.args(false, false)...)...)
	})
}

// The emitter uses explicit stack frames. Also check the instruction stream
// at the object boundary, independently of the IR and the selected backend.
func ValidateFreestandingCode(code []byte, bits int, opt buildapi.BuildOptions) error {
	for offset := 0; offset < len(code); {
		inst, err := x86asm.Decode(code[offset:], bits)
		if err != nil || inst.Op == 0 || inst.Len == 0 {
			return fmt.Errorf("cannot verify freestanding instruction at offset %#x", offset)
		}
		offset += inst.Len
		op := inst.Op.String()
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
				if opt.NoRedZone && (a.Base == x86asm.RSP || a.Base == x86asm.ESP) && a.Disp < 0 {
					return fmt.Errorf("--no-red-zone prohibits a negative stack displacement")
				}
			}
		}
	}
	return nil
}
