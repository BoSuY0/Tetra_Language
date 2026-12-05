package x86assembly

import (
	"bytes"
	"debug/elf"
	"fmt"

	"tetra_language/compiler/internal/ir"
)

func Naked(fn ir.IRFunc, bits int) ([]byte, error) {
	var template *ir.InlineAssembly
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRReturn:
		case ir.IRInlineAssembly:
			if template != nil || instr.Assembly == nil || len(instr.Assembly.Operands) != 0 {
				return nil, fmt.Errorf("%s: @naked accepts exactly one asm template", fn.Name)
			}
			template = instr.Assembly
		default:
			return nil, fmt.Errorf("%s: @naked cannot contain compiler-generated code", fn.Name)
		}
	}
	if template == nil {
		return nil, fmt.Errorf("%s: @naked requires asm", fn.Name)
	}
	body, err := render(template.Template, nil, bits)
	if err != nil {
		return nil, err
	}
	raw, err := Assemble(".intel_syntax noprefix\n.text\n"+body, bits)
	if err != nil {
		return nil, err
	}
	obj, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	for _, sec := range obj.Sections {
		if sec.Type == elf.SHT_REL || sec.Type == elf.SHT_RELA {
			return nil, fmt.Errorf("%s: use global_asm for naked code with relocations", fn.Name)
		}
	}
	sec := obj.Section(".text")
	if sec == nil || sec.Size == 0 {
		return nil, fmt.Errorf("%s: @naked has no code", fn.Name)
	}
	return sec.Data()
}
