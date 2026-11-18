package execkernel

import (
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

var surfaceDispatchTargetsV1 = []string{
	"tetra_surface_raster_tile_v1",
	"tetra_surface_effect_tile_v1",
	"tetra_surface_composite_tile_v1",
}

// namedSurfaceProgramCallV1 adapts the compiler's internal Tetra call
// convention to the SysV boundary used by the native Execution Kernel.
// Worker identity in r15 is stable and is deliberately not saved or restored.
func (code *nativeCodeV1) namedSurfaceProgramCallV1(name string) {
	code.emit(0x53)       // push rbx
	code.emit(0x55)       // push rbp
	code.emit(0x41, 0x54) // push r12
	code.emit(0x41, 0x55) // push r13
	code.emit(0x41, 0x56) // push r14
	code.namedCall(name)
	code.emit(0x41, 0x5e) // pop r14
	code.emit(0x41, 0x5d) // pop r13
	code.emit(0x41, 0x5c) // pop r12
	code.emit(0x5d)       // pop rbp
	code.emit(0x5b)       // pop rbx
}

// BuildSurfaceDispatchObjectV1 emits the closed compiler-owned Surface switch.
// It authenticates the physical worker before it reads the lane descriptor.
func BuildSurfaceDispatchObjectV1(
	target string,
	programRegistry []byte,
) (*tobj.Object, error) {
	if target != "linux-x64" {
		return nil, fmt.Errorf("EXECDISPATCH1001 Surface dispatch requires linux-x64, got %q", target)
	}
	profile, err := ParseProgramDispatchRegistryV1(programRegistry)
	if err != nil {
		return nil, err
	}
	baseProfile, err := ParseProgramDispatchRegistryV1(surfaceProgramDispatchRegistryV1)
	if err != nil {
		return nil, fmt.Errorf("EXECDISPATCH1002 invalid compiler Surface registry: %w", err)
	}
	if profile.SurfaceEntryCount != 3 || profile.ActorEntryCount != 0 ||
		len(profile.Entries) != len(baseProfile.Entries) ||
		profile.MaximumSurfaceLanes != 4 {
		return nil, fmt.Errorf("EXECDISPATCH1003 Surface registry closure mismatch")
	}
	for index, entry := range profile.Entries {
		if entry != baseProfile.Entries[index] {
			return nil, fmt.Errorf("EXECDISPATCH1003 Surface registry row %d mismatch", index)
		}
	}

	code := &nativeCodeV1{}
	fatal := make([]int, 0, 4)
	invalid := make([]int, 0, 3)

	code.emit(0x4d, 0x85, 0xc0) // test r8,r8
	fatal = append(fatal, code.jump(0x84))
	code.emit(0x4d, 0x39, 0xf8) // cmp r8,r15
	fatal = append(fatal, code.jump(0x85))
	code.emit(0x4d, 0x3b, 0x00) // cmp r8,[r8] (WorkerLocal.self)
	fatal = append(fatal, code.jump(0x85))
	code.emit(0x64, 0x48, 0x8b, 0x04, 0x25, 0x20, 0, 0, 0) // mov rax,fs:32
	code.emit(0x4c, 0x39, 0xc0)                            // cmp rax,r8
	fatal = append(fatal, code.jump(0x85))

	code.emit(0x48, 0x85, 0xf6) // test rsi,rsi
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x81, 0xfa, 0x80, 0, 0, 0) // cmp rdx,128
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x48, 0x83, 0xf9, 0x03) // cmp rcx,3
	invalid = append(invalid, code.jump(0x87))

	for index, name := range surfaceDispatchTargetsV1 {
		code.emit(0x83, 0xff, byte(index+1)) // cmp edi,entry_id
		next := code.jump(0x85)
		code.namedSurfaceProgramCallV1(name)
		code.emit(0xc3)
		code.patch([]int{next}, len(code.buf))
	}
	code.emit(0xb8, byte(runtimeabi.ExecStatusABIMismatchV1), 0, 0, 0, 0xc3)

	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	fatalAt := len(code.buf)
	code.emit(0xbf, 70, 0, 0, 0)      // mov edi,70
	code.emit(0xb8, 0xe7, 0, 0, 0)    // mov eax,SYS_exit_group
	code.emit(0x0f, 0x05, 0x0f, 0x0b) // syscall; ud2
	code.patch(invalid, invalidAt)
	code.patch(fatal, fatalAt)

	requirements, err := tobj.NewObjectRequirementProfileV1(
		target,
		tobj.ObjectRequirementRuntimeHandle2V1|
			tobj.ObjectRequirementOwnerSurfaceRenderV1|
			tobj.ObjectRequirementOwnerSurfaceTextV1,
	)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target: target,
		Module: ExecutionKernelSurfaceDispatchModuleV1,
		Code:   code.buf,
		Relocs: code.relocs,
		Symbols: []tobj.Symbol{{
			Name: ExecutionKernelDispatchConsumerSymbolV1, Section: tobj.SymbolSectionCodeV1,
			Offset: 0, HasSignature: true, ParamSlots: 5, ReturnSlots: 1,
		}},
		RequirementProfile: &requirements,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("EXECDISPATCH1004 invalid Surface dispatch object: %w", err)
	}
	return object, nil
}
