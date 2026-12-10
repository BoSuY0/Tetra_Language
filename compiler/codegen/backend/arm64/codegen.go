package arm64

import (
	"fmt"
	"strconv"

	"tetra_language/compiler/codegen/backend/islandv2"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/ssair"
	"tetra_language/compiler/link/format/macho"
	"tetra_language/compiler/opt/optlevel"
	"tetra_language/compiler/opt/passes/ssa"
)

type Image struct {
	macho.MachOImage
	StackBytes int
	StackReloc int
}

type Config struct {
	Target     string
	Signatures map[string]Signature
	Level      optlevel.Level
}

type functionTarget struct {
	fn     ir.IRFunc
	sig    Signature
	offset int
}

type callSite struct {
	offset int
	symbol string
}

type program struct {
	assembler
	config      Config
	output      Image
	functions   map[string]functionTarget
	calls       []callSite
	rdataBlobs  map[ir.BlobKey]uint32
	dataBlobs   map[ir.BlobKey]uint32
	globalSlots int
}

const bootStackBytes = 65536

func Codegen(
	funcs []ir.IRFunc, globals [][]byte, main string, config Config,
) (*Image, error) {
	if err := islandv2.ValidateCodegenTarget(config.Target, funcs); err != nil {
		return nil, err
	}
	p := program{
		config: config, functions: make(map[string]functionTarget, len(funcs)),
		rdataBlobs: make(map[ir.BlobKey]uint32), dataBlobs: make(map[ir.BlobKey]uint32),
		globalSlots: len(globals),
	}
	for _, fn := range funcs {
		if err := ir.RejectSynchronousAsyncFallbackV1(config.Target, fn); err != nil {
			return nil, err
		}
		if err := validateABI(fn); err != nil {
			return nil, err
		}
		if _, exists := p.functions[fn.Name]; exists || fn.Name == "" {
			return nil, fmt.Errorf("duplicate or empty ARM64 symbol %q", fn.Name)
		}
		p.functions[fn.Name] = functionTarget{fn, config.Signatures[fn.Name], -1}
	}
	entry, hasEntry := p.functions[main]
	if !hasEntry || entry.fn.ParamSlots != 0 || entry.fn.ReturnSlots > 1 || entry.sig.Result.Float() {
		return nil, fmt.Errorf("ARM64 entry %q must take no arguments and return an integer or void",
			main)
	}
	for _, global := range globals {
		if len(global) != 8 && len(global) != 4 && len(global) != 1 {
			return nil, fmt.Errorf("ARM64 global slot has unsupported size %d", len(global))
		}
		begin := len(p.output.Data)
		p.output.Data = append(p.output.Data, make([]byte, 8)...)
		copy(p.output.Data[begin:], global)
	}
	p.emitEntry(main, entry.fn.ReturnSlots)

	for _, fn := range funcs {
		symbol := p.functions[fn.Name]
		symbol.offset = len(p.text)
		p.functions[fn.Name] = symbol
		if err := p.emitFunction(symbol); err != nil {
			return nil, fmt.Errorf("ARM64 function %q: %w", fn.Name, err)
		}
	}
	for _, site := range p.calls {
		if err := p.patchBranch(site.offset, p.functions[site.symbol].offset); err != nil {
			return nil, fmt.Errorf("ARM64 call to %q: %w", site.symbol, err)
		}
	}
	p.output.Text = p.text
	p.output.TextSymbols = make(map[string]int, len(funcs))
	for name, fn := range p.functions {
		p.output.TextSymbols[name] = fn.offset
	}
	return &p.output, nil
}

func (p *program) emitEntry(main string, results int) {
	switch p.config.Target {
	case "macos-arm64":
		// LC_MAIN enters with a valid stack and link register.
		p.emit(0xa9bf7bfd) // stp x29, x30, [sp, #-16]!
	case "aarch64-freestanding":
		// The linker adds a zero-filled stack after the writable data.
		p.output.StackBytes = bootStackBytes
		p.output.StackReloc = p.emit(0x90000000 | t0) // adrp x9, stack_top
		p.emit(0x91000000 | t0<<5 | t0)               // add x9, x9, #stack_top@PAGEOFF
		p.addImmediate(sp, t0, 0)
		p.constant(t0, 3<<20)   // CPACR_EL1.FPEN
		p.emit(0xd5181040 | t0) // msr cpacr_el1, x9
		p.emit(0xd5033fdf)      // isb
	}
	p.calls = append(p.calls, callSite{p.call(), main})
	if results == 0 {
		p.constant(0, 0)
	}
	switch p.config.Target {
	case "macos-arm64":
		p.emit(0xa8c17bfd) // ldp x29, x30, [sp], #16
		p.emit(0xd65f03c0) // ret
	case "linux-arm64":
		p.constant(8, 93)  // Linux __NR_exit
		p.emit(0xd4000001) // svc #0
		p.emit(0xd4200000) // brk #0 if the syscall returns
	case "aarch64-freestanding":
		p.emit(0xd503207f) // wfi
		p.emit(0x17ffffff) // b -4
	}
}

func (p *program) address(reg, offset uint32, writable bool) {
	at := p.emit(0x90000000 | reg)    // adrp reg, target
	p.emit(0x91000000 | reg<<5 | reg) // add reg, reg, #target@PAGEOFF
	reloc := macho.DataReloc{At: at, TargetOff: offset}
	if writable {
		p.output.MutableDataRelocs = append(p.output.MutableDataRelocs, reloc)
	} else {
		p.output.DataRelocs = append(p.output.DataRelocs, reloc)
	}
}

func (p *program) importCall(name string) {
	at := p.emit(0x90000010) // adrp x16, GOT
	p.emit(0xf9400210)       // ldr x16, [x16, #GOT@PAGEOFF]
	p.emit(0xd63f0200)       // blr x16
	p.output.ImportRelocs = append(p.output.ImportRelocs, macho.ImportReloc{At: at, Name: name})
}

func (p *program) write() error {
	switch p.config.Target {
	case "linux-arm64":
		p.constant(8, 64)  // Linux __NR_write
		p.emit(0xd4000001) // svc #0
	case "macos-arm64":
		p.importCall("_write")
	default:
		return fmt.Errorf("freestanding ARM64 has no console syscall; use the platform's UART")
	}
	return nil
}

var registers = machine.NativeRegisterSet{
	GPR: []machine.PhysReg{"x14", "x15", "x19", "x20", "x21", "x22", "x23", "x24", "x25",
		"x26", "x27", "x28"},
	XMM: []machine.PhysReg{
		"v16", "v17", "v8", "v9", "v10", "v11", "v12", "v13", "v14", "v15",
	},
	Volatile:               []machine.PhysReg{"x14", "x15", "v16", "v17"},
	RematerializeConstants: true,
}

func (p *program) emitFunction(target functionTarget) error {
	legalized, err := plir.NativeFromLegalized(target.fn)
	if err != nil {
		return err
	}
	body := ssair.NativeFromPLIR(legalized)
	opt := ssa.Options{Level: p.config.Level, Debug: true} // Keep source locals addressable.
	if err := ssa.Prepare(&body, opt); err != nil {
		return err
	}
	mir := machine.NativeFromSSA(body)
	clobbers := func(op *machine.NativeInstruction) bool {
		return op.Encoding.Kind == ir.IRCall || op.Encoding.Kind == ir.IRWrite ||
			op.Encoding.Kind == ir.IRInlineAssembly
	}
	allocation, err := machine.AllocateNative(&mir, registers, clobbers, nil)
	if err != nil {
		return err
	}
	f := frame{p: p, body: &mir, homes: allocation, sig: target.sig}
	return f.emit()
}

func registerNumber(reg machine.PhysReg) uint32 {
	n, _ := strconv.Atoi(string(reg[1:]))
	return uint32(n)
}
