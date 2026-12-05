// Package x86assembly checks assembly operands and invokes the x86 assembler.
package x86assembly

import (
	"bytes"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/arch/x86/x86asm"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/machine"
)

var fileDirective = regexp.MustCompile(`(?i)\.(incbin|include)\b`)

func Assemble(source string, bits int) ([]byte, error) {
	if len(source) > 1<<20 || fileDirective.MatchString(source) {
		return nil, fmt.Errorf("assembly must fit in 1 MiB and cannot include files")
	}
	dir, err := os.MkdirTemp("", "tetra-as-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "assembly.o")
	cmd := exec.Command("as", "--"+strconv.Itoa(bits), "-o", path, "-")
	cmd.Stdin = strings.NewReader(source + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("x86 assembler: %w: %s", err, out)
	}
	return os.ReadFile(path)
}

type register struct {
	b, w, d, q string
}

var registers = []register{
	{"al", "ax", "eax", "rax"}, {"cl", "cx", "ecx", "rcx"},
	{"dl", "dx", "edx", "rdx"}, {"bl", "bx", "ebx", "rbx"},
	{"sil", "si", "esi", "rsi"}, {"dil", "di", "edi", "rdi"},
	{"r8b", "r8w", "r8d", "r8"}, {"r9b", "r9w", "r9d", "r9"},
	{"r10b", "r10w", "r10d", "r10"}, {"r11b", "r11w", "r11d", "r11"},
	{"r12b", "r12w", "r12d", "r12"}, {"r13b", "r13w", "r13d", "r13"},
	{"r14b", "r14w", "r14d", "r14"}, {"r15b", "r15w", "r15d", "r15"},
}

func (r register) alias(width int) string {
	switch width {
	case 8:
		return r.b
	case 16:
		return r.w
	case 32:
		return r.d
	default:
		return r.q
	}
}

func physical(name string, bits int) (register, bool) {
	for i, r := range registers {
		if bits == 32 && i > 5 {
			break
		}
		if name == r.d || name == r.w ||
			name == r.q && bits == 64 || name == r.b && (bits == 64 || i < 4) {
			return r, true
		}
	}
	return register{}, false
}

type binding struct {
	reg register
	ref string
}

func allocate(ops []ir.AssemblyOperand, bits int) ([]binding, error) {
	out := make([]binding, len(ops))
	var intervals []machine.Interval
	fixed := make(map[string][]machine.Interval)
	var needsByte bool
	for i, op := range ops {
		if op.Kind.Bits() > bits {
			return nil, fmt.Errorf("asm operand %d is wider than a %d-bit register", i, bits)
		}
		interval := machine.Interval{Reg: machine.VReg(strconv.Itoa(i)), Start: 0, End: 2}
		switch op.Mode {
		case "in":
			interval.End = 1
		case "lateout":
			interval.Start = 2
		case "out":
		default:
			return nil, fmt.Errorf("invalid assembly operand mode %s", op.Mode)
		}
		if op.Register == "reg" {
			needsByte = needsByte || op.Kind.Bits() == 8
			intervals = append(intervals, interval)
			continue
		}
		r, ok := physical(op.Register, bits)
		if !ok || bits == 32 && op.Kind.Bits() == 8 && (r.d == "esi" || r.d == "edi") {
			return nil, fmt.Errorf("invalid asm register %q for operand %d", op.Register, i)
		}
		for _, prior := range fixed[r.d] {
			if prior.Start <= interval.End && interval.Start <= prior.End {
				return nil, fmt.Errorf("overlapping asm operands use register %q", op.Register)
			}
		}
		fixed[r.d] = append(fixed[r.d], interval)
		out[i] = binding{r, op.Register}
	}
	if len(intervals) != 0 {
		var regs []machine.PhysReg
		for i, r := range registers {
			if bits == 32 && (i > 5 || needsByte && i > 3) {
				break
			}
			if len(fixed[r.d]) == 0 {
				regs = append(regs, machine.PhysReg(r.d))
			}
		}
		allocation, err := machine.LinearScan(intervals, regs)
		if err != nil || len(allocation.Spills) != 0 {
			return nil, fmt.Errorf("asm operands do not fit in the available registers")
		}
		for _, interval := range intervals {
			i, _ := strconv.Atoi(string(interval.Reg))
			r, ok := physical(string(allocation.Assignments[interval.Reg]), bits)
			if !ok {
				return nil, fmt.Errorf("asm register allocation omitted operand %d", i)
			}
			out[i] = binding{r, r.alias(ops[i].Kind.Bits())}
		}
	}
	return out, nil
}

var placeholder = regexp.MustCompile(`\{([0-9]+)(?::([bwerq]))?\}`)
var inlineDirective = regexp.MustCompile(`(?m)(^|[;:\n])\s*\.[A-Za-z][A-Za-z_0-9]*\s+`)

func render(template string, bindings []binding, bits int) (string, error) {
	if inlineDirective.MatchString(template) {
		return "", fmt.Errorf("inline asm cannot contain assembler directives")
	}
	var err error
	body := placeholder.ReplaceAllStringFunc(template, func(match string) string {
		parts := placeholder.FindStringSubmatch(match)
		i, numberError := strconv.Atoi(parts[1])
		if numberError != nil || i >= len(bindings) {
			err = fmt.Errorf("unknown asm operand %s", match)
			return match
		}
		width := map[string]int{"b": 8, "w": 16, "e": 32, "r": bits, "q": 64}[parts[2]]
		if width == 0 {
			return bindings[i].ref
		}
		name := bindings[i].reg.alias(width)
		if _, ok := physical(name, bits); !ok {
			err = fmt.Errorf("register width is unavailable for asm operand %s", match)
		}
		return name
	})
	return body, err
}

func Inline(asm *ir.InlineAssembly, bits int) ([]byte, error) {
	return InlineForTarget(asm, bits, false)
}

func InlineForTarget(asm *ir.InlineAssembly, bits int, kernel bool) ([]byte, error) {
	if asm == nil {
		return nil, fmt.Errorf("missing inline assembly")
	}
	bindings, err := allocate(asm.Operands, bits)
	if err != nil {
		return nil, err
	}
	body, err := render(asm.Template, bindings, bits)
	if err != nil {
		return nil, err
	}
	source := wrap(asm.Operands, bindings, body, bits)
	raw, err := Assemble(source, bits)
	if err != nil {
		return nil, err
	}
	obj, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	for _, sec := range obj.Sections {
		if sec.Type == elf.SHT_REL || sec.Type == elf.SHT_RELA {
			return nil, fmt.Errorf("inline asm cannot reference external symbols; use global_asm")
		}
	}
	text := obj.Section(".text")
	if text == nil {
		return nil, fmt.Errorf("missing inline assembly text")
	}
	code, err := text.Data()
	if err != nil {
		return nil, err
	}
	syms, err := obj.Symbols()
	if err != nil {
		return nil, err
	}
	var begin, end *elf.Symbol
	for i := range syms {
		switch syms[i].Name {
		case "__tetra_inline_begin":
			begin = &syms[i]
		case "__tetra_inline_end":
			end = &syms[i]
		}
	}
	if begin == nil || end == nil || begin.Section != end.Section ||
		end.Value < begin.Value || end.Value > uint64(len(code)) {
		return nil, fmt.Errorf("invalid inline assembly boundaries")
	}
	bodyCode := code[begin.Value:end.Value]
	if kernel {
		if err := rejectKernelStackAliases(bodyCode, bits); err != nil {
			return nil, err
		}
	}
	if err := validate(bodyCode, asm, bindings, bits); err != nil {
		return nil, err
	}
	return code, nil
}

func rejectKernelStackAliases(code []byte, bits int) error {
	stack := func(r x86asm.Reg) bool {
		switch r.String() {
		case "SP", "ESP", "RSP", "SPB", "SPL", "BP", "EBP", "RBP", "BPB", "BPL":
			return true
		}
		return false
	}
	for len(code) != 0 {
		inst, err := x86asm.Decode(code, bits)
		if err != nil || inst.Op == 0 || inst.Len == 0 {
			return fmt.Errorf("cannot verify kernel inline asm")
		}
		for _, arg := range inst.Args {
			switch a := arg.(type) {
			case x86asm.Reg:
				if stack(a) {
					return fmt.Errorf("kernel asm cannot alias the stack or frame register")
				}
			case x86asm.Mem:
				if stack(a.Base) || stack(a.Index) {
					return fmt.Errorf("kernel asm operands cannot address the stack directly")
				}
			}
		}
		code = code[inst.Len:]
	}
	return nil
}

func wrap(ops []ir.AssemblyOperand, bindings []binding, body string, bits int) string {
	var src strings.Builder
	src.WriteString(".intel_syntax noprefix\n.text\n")
	sp, scratch, word := "rsp", "rax", bits/8
	saved := []string{"rbx", "rsi", "rdi", "r12", "r13", "r14", "r15"}
	if bits == 32 {
		sp, scratch = "esp", "eax"
		saved = []string{"ebx", "esi", "edi"}
	}
	inputs, outputs := 0, 0
	for _, op := range ops {
		switch {
		case op.Mode == "in":
			inputs++
		case !op.Discard:
			outputs++
		}
	}
	if outputs > 0 {
		fmt.Fprintf(&src, "lea %[1]s, [%[1]s - %d]\n", sp, outputs*word)
	}
	for _, r := range saved {
		fmt.Fprintf(&src, "push %s\n", r)
	}
	i := inputs - 1
	for n, op := range ops {
		if op.Mode == "in" {
			fmt.Fprintf(&src, "mov %s, [%s + %d]\n",
				bindings[n].reg.alias(bits), sp, (len(saved)+outputs+i)*word)
			i--
		}
	}
	fmt.Fprintf(&src, "__tetra_inline_begin:\n%s\n__tetra_inline_end:\n", body)
	i = outputs - 1
	for n, op := range ops {
		if op.Mode == "in" || op.Discard {
			continue
		}
		r, width := bindings[n].reg, op.Kind.Bits()
		if width < 32 {
			ext := "movzx"
			if op.Kind.Signed() {
				ext = "movsx"
			}
			fmt.Fprintf(&src, "%s %s, %s\n", ext, r.d, r.alias(width))
		} else if bits == 64 && width == 32 {
			fmt.Fprintf(&src, "mov %[1]s, %[1]s\n", r.d)
		}
		fmt.Fprintf(&src, "mov [%s + %d], %s\n", sp, (len(saved)+i)*word, r.alias(bits))
		i--
	}
	for i := len(saved) - 1; i >= 0; i-- {
		fmt.Fprintf(&src, "pop %s\n", saved[i])
	}
	if inputs > 0 {
		for i := outputs - 1; i >= 0; i-- {
			fmt.Fprintf(&src, "mov %s, [%s + %d]\n", scratch, sp, i*word)
			fmt.Fprintf(&src, "mov [%s + %d], %s\n", sp, (inputs+i)*word, scratch)
		}
		fmt.Fprintf(&src, "lea %[1]s, [%[1]s + %d]\n", sp, inputs*word)
	}
	return src.String()
}

func validate(code []byte, asm *ir.InlineAssembly, regs []binding, bits int) error {
	writes := make(map[string]bool)
	for i, op := range asm.Operands {
		if op.Mode != "in" {
			writes[regs[i].reg.d] = true
		}
	}
	if asm.ClobberC {
		for _, r := range []string{"eax", "ecx", "edx"} {
			writes[r] = true
		}
		if bits == 64 {
			for _, r := range []string{"edi", "esi", "r8d", "r9d", "r10d", "r11d"} {
				writes[r] = true
			}
		}
	}
	boundaries := make(map[int]bool)
	var targets []int
	for offset := 0; offset < len(code); {
		boundaries[offset] = true
		inst, err := x86asm.Decode(code[offset:], bits)
		if err != nil || inst.Len == 0 || inst.Op == 0 {
			return fmt.Errorf("cannot verify asm instruction at offset %#x", offset)
		}
		offset += inst.Len
		op := inst.Op.String()
		if op == "SYSCALL" {
			if !asm.ClobberC || bits != 64 || asm.NoMem || asm.PreservesFlags {
				return fmt.Errorf("syscall requires clobber_abi(\"C\") and can touch memory and flags")
			}
			continue
		}
		// Inline assembly returns to the compiler's stack. Standalone
		// routines and other calling conventions belong in global_asm.
		if strings.HasPrefix(op, "RET") || strings.HasPrefix(op, "IRET") ||
			strings.HasPrefix(op, "CALL") || strings.HasPrefix(op, "PUSH") ||
			strings.HasPrefix(op, "POP") && op != "POPCNT" ||
			op == "INT" || op == "ENTER" || op == "LEAVE" {
			return fmt.Errorf("%s changes control flow or stack; use global_asm", op)
		}
		flagSafe := preservesFlags(op)
		if asm.PreservesFlags && !flagSafe {
			return fmt.Errorf("%s violates asm option preserves_flags", op)
		}
		if asm.NoMem && (op == "XLAT" || strings.HasPrefix(op, "STOS") ||
			strings.HasPrefix(op, "LODS") || strings.HasPrefix(op, "SCAS") ||
			strings.HasPrefix(op, "MOVS") && op != "MOVSX" && op != "MOVSXD" ||
			strings.HasPrefix(op, "CMPS")) {
			return fmt.Errorf("%s violates asm option nomem", op)
		}
		for _, arg := range inst.Args {
			switch a := arg.(type) {
			case x86asm.Rel:
				targets = append(targets, offset+int(a))
			case x86asm.Mem:
				if asm.NoMem && op != "LEA" {
					return fmt.Errorf("%s violates asm option nomem", op)
				}
				if asm.NoStack && (a.Base == x86asm.RSP || a.Base == x86asm.ESP) {
					return fmt.Errorf("%s violates asm option nostack", op)
				}
			}
		}
		if op == "JMP" {
			if _, local := inst.Args[0].(x86asm.Rel); !local {
				return fmt.Errorf("inline asm cannot branch through a register or memory")
			}
		}
		if err := checkWrites(inst, op, writes, bits); err != nil {
			return err
		}
	}
	boundaries[len(code)] = true
	for _, target := range targets {
		if !boundaries[target] {
			return fmt.Errorf("asm branch does not land on an instruction in the template")
		}
	}
	return nil
}

func preservesFlags(op string) bool {
	switch op {
	case "MOV", "LEA", "MOVSX", "MOVSXD", "MOVZX", "XCHG", "NOP", "IN", "OUT",
		"PAUSE", "LFENCE", "SFENCE", "MFENCE", "CPUID", "RDTSC", "RDTSCP",
		"LGDT", "LIDT", "SGDT", "SIDT", "HLT", "UD2", "RDMSR", "WRMSR", "BSWAP":
		return true
	}
	return strings.HasPrefix(op, "J") || strings.HasPrefix(op, "SET") ||
		strings.HasPrefix(op, "CMOV")
}

func checkWrites(inst x86asm.Inst, op string, writes map[string]bool, bits int) error {
	require := func(name string) error {
		alias := strings.ToLower(name)
		if alias == "ah" || alias == "bh" || alias == "ch" || alias == "dh" {
			alias = alias[:1] + "l"
		}
		if r, ok := physical(alias, bits); ok && !writes[r.d] {
			return fmt.Errorf("%s writes undeclared register %s", op, name)
		}
		return nil
	}
	var implicit []string
	switch op {
	case "CPUID":
		implicit = []string{"eax", "ebx", "ecx", "edx"}
	case "RDTSCP":
		implicit = []string{"eax", "ecx", "edx"}
	case "RDTSC", "RDMSR", "DIV", "IDIV", "MUL":
		implicit = []string{"eax", "edx"}
	case "CMP", "TEST", "OUT", "WRMSR", "LGDT", "LIDT":
		return nil
	}
	for _, r := range implicit {
		if err := require(r); err != nil {
			return err
		}
	}
	if op == "IMUL" && inst.Args[1] == nil {
		for _, r := range []string{"eax", "edx"} {
			if err := require(r); err != nil {
				return err
			}
		}
		return nil
	}
	for i, arg := range inst.Args {
		if i != 0 && !(i == 1 && (op == "XCHG" || op == "XADD")) {
			break
		}
		if r, ok := arg.(x86asm.Reg); ok {
			switch r {
			case x86asm.RSP, x86asm.ESP, x86asm.SP, x86asm.RBP, x86asm.EBP, x86asm.BP:
				return fmt.Errorf("asm cannot write the stack or frame register")
			}
			if err := require(r.String()); err != nil {
				return err
			}
		}
	}
	return nil
}
