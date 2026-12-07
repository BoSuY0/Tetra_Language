package arm64

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/machine"
)

func (f *frame) assembly(op *machine.NativeInstruction) error {
	spec := op.Encoding.Assembly
	inputs, outputs := uint32(0), uint32(0)
	var tied []uint32
	seen := 0
	for _, operand := range spec.Operands {
		reg, ok := assemblyRegister(operand.Register)
		if !ok {
			return fmt.Errorf("ARM64 inline assembly needs a fixed x0 through x7 register")
		}
		bit := uint32(1) << reg
		if operand.Mode == "in" {
			if inputs&bit != 0 {
				return fmt.Errorf("duplicate ARM64 assembly input %s", operand.Register)
			}
			f.read(op.Uses[seen], reg)
			seen++
			inputs |= bit
			continue
		}
		if outputs&bit != 0 || inputs&bit != 0 && operand.Mode != "lateout" {
			return fmt.Errorf("overlapping ARM64 assembly register %s", operand.Register)
		}
		outputs |= bit
		if !operand.Discard {
			tied = append(tied, reg)
		}
	}
	assigned := uint32(0)
	for line := range strings.FieldsFuncSeq(spec.Template, func(c rune) bool {
		return c == '\n' || c == ';'
	}) {
		words := strings.Fields(strings.ReplaceAll(strings.ToLower(line), ",", " "))
		if len(words) == 0 {
			continue
		}
		word, written, err := encodeAssembly(
			words, inputs|assigned, outputs, f.p.config.Target == "aarch64-freestanding",
		)
		if err != nil {
			return err
		}
		assigned |= written
		f.p.emit(word)
	}
	if assigned != outputs {
		return fmt.Errorf("ARM64 assembly did not set all declared outputs")
	}
	for i, reg := range tied {
		f.put(op.Defs[i], reg)
	}
	return nil
}

func encodeAssembly(
	words []string, inputs, outputs uint32, freestanding bool,
) (uint32, uint32, error) {
	if len(words) == 1 {
		if words[0] == "nop" {
			return 0xd503201f, 0, nil
		}
		if words[0] == "wfi" && freestanding {
			return 0xd503207f, 0, nil
		}
	}
	if len(words) <= 2 {
		word, ok := map[string]uint32{
			"isb": 0xd5033fdf, "isb sy": 0xd5033fdf, "dsb sy": 0xd5033f9f,
			"dsb ish": 0xd5033b9f, "dmb sy": 0xd5033fbf, "dmb ish": 0xd5033bbf,
			"dmb ishld": 0xd50339bf, "dmb ishst": 0xd5033abf,
		}[strings.Join(words, " ")]
		if ok {
			return word, 0, nil
		}
	}
	if freestanding && len(words) == 2 && words[0] == "hvc" && words[1] == "#0" &&
		inputs&1 != 0 {
		return 0xd4000002, outputs & 1, nil
	}
	if freestanding && len(words) == 3 {
		if words[0] == "msr" && (words[1] == "daifset" || words[1] == "daifclr") {
			value, err := assemblyImmediate(words[2], 15)
			if err == nil {
				word := uint32(0xd50340df) // msr daifset, #imm
				if words[1] == "daifclr" {
					word |= 0x20
				}
				return word | value<<8, 0, nil
			}
		}
		if words[0] == "mrs" {
			if reg, ok := assemblyRegister(words[1]); ok && outputs&(1<<reg) != 0 {
				if word, ok := systemRegisters[words[2]]; ok {
					return word | reg, 1 << reg, nil
				}
			}
		}
		if words[0] == "msr" {
			if reg, ok := assemblyRegister(words[2]); ok && inputs&(1<<reg) != 0 {
				if word, ok := writableSystemRegisters[words[1]]; ok {
					return word | reg, 0, nil
				}
			}
		}
	}
	return 0, 0, fmt.Errorf("unsupported ARM64 assembly or missing operand: %s",
		strings.Join(words, " "))
}

var systemRegisters = map[string]uint32{
	"currentel": 0xd5384240, "mpidr_el1": 0xd53800a0, "daif": 0xd53b4220,
	"sctlr_el1": 0xd5381000, "vbar_el1": 0xd538c000, "cpacr_el1": 0xd5381040,
	"cntfrq_el0": 0xd53be000, "cntpct_el0": 0xd53be020, "cntvct_el0": 0xd53be040,
	"cntp_tval_el0": 0xd53be200, "cntp_ctl_el0": 0xd53be220, "cntp_cval_el0": 0xd53be240,
}

var writableSystemRegisters = map[string]uint32{
	"daif": 0xd51b4220, "sctlr_el1": 0xd5181000, "vbar_el1": 0xd518c000, "cpacr_el1": 0xd5181040,
	"cntp_tval_el0": 0xd51be200, "cntp_ctl_el0": 0xd51be220, "cntp_cval_el0": 0xd51be240,
}

func assemblyRegister(s string) (uint32, bool) {
	if len(s) != 2 || s[0] != 'x' || s[1] < '0' || s[1] > '7' {
		return 0, false
	}
	return uint32(s[1] - '0'), true
}

func assemblyImmediate(s string, maxValue uint64) (uint32, error) {
	if !strings.HasPrefix(s, "#") {
		return 0, fmt.Errorf("missing ARM64 immediate")
	}
	n, err := strconv.ParseUint(s[1:], 0, 32)
	if err != nil || n > maxValue {
		return 0, fmt.Errorf("ARM64 immediate is out of range")
	}
	return uint32(n), nil
}
