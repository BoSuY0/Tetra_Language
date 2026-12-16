package x64core

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64obj"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
	ssapass "tetra_language/compiler/opt/passes/ssa"
	"tetra_language/compiler/opt/pgo"
)

const (
	profileSysWrite     = 1
	profileSysClose     = 3
	profileSysOpenAt    = 257
	profileSysExitGroup = 231
)

// BuildProfileRuntime emits a private counter table and Linux system calls to
// write it on normal main return. An ordinary build does not link this object.
func BuildProfileRuntime(profile *pgo.Profile) (*tobj.Object, error) {
	if !profile.Generating() {
		return nil, fmt.Errorf("PGO: missing native generation plan")
	}
	const diagnostic = "tetra: cannot write PGO profile (destination must be new and writable)\n"
	path := append([]byte(profile.Path()), 0)
	data := profile.InitialData()
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	lea := func(at int, kind tobj.RelocKind, addend int) {
		relocs = append(relocs, tobj.Reloc{Kind: kind, At: uint32(at), Addend: uint32(addend)})
	}
	// The hit helper preserves the entire private calling convention and flags.
	e.Emit(0x9c)             // pushfq
	e.Emit(0x41, 0x81, 0xfb) // cmp r11d, counter count
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(profile.Count()))
	invalid := e.JaeRel32()
	e.PushRax()
	lea(e.LeaRaxRipDisp(), tobj.RelocDataDisp32, pgo.HeaderBytes)
	e.Emit(0xf0, 0x4a, 0xff, 0x04, 0xd8) // lock inc qword [rax+r11*8]
	e.PopRax()
	if err := x64.PatchRel32(e.Buf, invalid, len(e.Buf)); err != nil {
		return nil, err
	}
	e.Emit(0x9d) // popfq
	e.Ret()
	flush := len(e.Buf)

	// openat(AT_FDCWD, path, O_WRONLY|O_CREAT|O_EXCL|O_CLOEXEC, 0600)
	const currentDirectory int32 = -100
	e.MovEdiImm32(uint32(int64(currentDirectory) & 0xffffffff))
	lea(e.LeaRsiRipDisp(), tobj.RelocRDataDisp32, 0)
	e.MovEdxImm32(0o2000301)
	e.MovR10dImm32(0o600)
	e.MovEaxImm32(profileSysOpenAt)
	e.Syscall()
	e.TestRaxRax()
	badOpen := e.JlRel32()
	e.MovR8Rax()
	lea(e.LeaRsiRipDisp(), tobj.RelocDataDisp32, 0)
	e.MovEdxImm32(uint32(len(data)))
	write := len(e.Buf)
	e.MovRdiR8()
	e.MovEaxImm32(profileSysWrite)
	e.Syscall()
	e.CmpRaxImm32(-4) // EINTR
	retry := e.JzRel32()
	e.TestRaxRax()
	badWrite := e.JleRel32()
	e.Emit(0x48, 0x01, 0xc6) // add rsi, rax
	e.Emit(0x48, 0x29, 0xc2) // sub rdx, rax
	more := e.JnzRel32()
	e.MovRdiR8()
	e.MovEaxImm32(profileSysClose)
	e.Syscall()
	e.TestRaxRax()
	badClose := e.JlRel32()
	e.Ret()

	fail := len(e.Buf)
	e.MovEdiImm32(2)
	lea(e.LeaRsiRipDisp(), tobj.RelocRDataDisp32, len(path))
	e.MovEdxImm32(uint32(len(diagnostic)))
	e.MovEaxImm32(profileSysWrite)
	e.Syscall()
	e.MovEdiImm32(125)
	e.MovEaxImm32(profileSysExitGroup)
	e.Syscall()
	e.Emit(0x0f, 0x0b) // ud2 if exit_group returns
	for _, fix := range [...][2]int{
		{retry, write}, {more, write}, {badOpen, fail}, {badWrite, fail}, {badClose, fail},
	} {
		if err := x64.PatchRel32(e.Buf, fix[0], fix[1]); err != nil {
			return nil, err
		}
	}
	return &tobj.Object{
		Module: "__pgo", Target: "linux-x64", Code: e.Buf,
		Data: data, RData: append(path, diagnostic...), Relocs: relocs,
		Symbols: []tobj.Symbol{
			{Name: pgo.HitSymbol, Section: tobj.SymbolSectionCodeV1},
			{Name: pgo.FlushSymbol, Section: tobj.SymbolSectionCodeV1, Offset: uint32(flush)},
		},
	}, nil
}

func emitProfileHit(e *x64.Emitter, calls *[]x64obj.CallPatch, index int) {
	e.PushR11()
	e.Emit(0x41, 0xbb) // mov r11d, counter index
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(index))
	*calls = append(*calls, x64obj.CallPatch{Name: pgo.HitSymbol, At: e.CallSymbol()})
	e.PopR11()
}

func emitProfileFlush(e *x64.Emitter, calls *[]x64obj.CallPatch) {
	// The Linux process entry reads eax after main returns.
	e.PushRax()
	*calls = append(*calls, x64obj.CallPatch{Name: pgo.FlushSymbol, At: e.CallSymbol()})
	e.PopRax()
}

type profileEmitter struct {
	e     *x64.Emitter
	calls *[]x64obj.CallPatch
	p     *pgo.Profile
	name  string
}

func (g profileEmitter) guide(options ssapass.Options) ssapass.Options {
	local := options.Resolve
	options.Resolve = func(name string) (ir.IRFunc, bool) {
		if fn, ok := local(name); ok {
			return fn, true
		}
		return g.p.ResolveHot(g.name, name)
	}
	options.HotCall = g.p.HotCallee
	return options
}

func (g profileEmitter) entry() {
	if g.p.Generating() {
		if index, ok := g.p.EntryIndex(g.name); ok {
			emitProfileHit(g.e, g.calls, index)
		}
	}
}

func (g profileEmitter) exit() {
	if g.p.Generating() && g.p.Main() == g.name {
		emitProfileFlush(g.e, g.calls)
	}
}

// Returns the jump to the original taken target, after accounting for both edges.
func (g profileEmitter) branch(cc byte, source int) (int, error) {
	if !g.p.Generating() {
		return scalarBranch(g.e, cc), nil
	}
	index, ok := g.p.BranchIndex(g.name, source)
	if !ok {
		return 0, fmt.Errorf("PGO: branch %d of %s has no counter", source, g.name)
	}
	notTaken := scalarBranch(g.e, cc^1)
	emitProfileHit(g.e, g.calls, index+1)
	taken := g.e.JmpRel32()
	if err := x64.PatchRel32(g.e.Buf, notTaken, len(g.e.Buf)); err != nil {
		return 0, err
	}
	emitProfileHit(g.e, g.calls, index)
	return taken, nil
}
