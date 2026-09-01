package linker

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
)

// NativeLinkISARequirement seals the highest ISA requirement of machine code
// that the native linker and executable writer add outside the TOBJ set.
type NativeLinkISARequirement struct {
	targetTriple string
	requirement  x64.EmittedISARequirement
}

// NativeLinkISARequirementForTarget derives the current target contract from
// the actual typed entry-stub emitter plus the executable-format boundary.
func NativeLinkISARequirementForTarget(
	targetTriple string,
) (NativeLinkISARequirement, error) {
	requirement, err := nativeLinkISARequirementForTarget(targetTriple)
	if err != nil {
		return NativeLinkISARequirement{}, err
	}
	result := NativeLinkISARequirement{
		targetTriple: targetTriple,
		requirement:  requirement,
	}
	if err := result.Validate(); err != nil {
		return NativeLinkISARequirement{}, err
	}
	return result, nil
}

func (r NativeLinkISARequirement) Validate() error {
	expected, err := nativeLinkISARequirementForTarget(r.targetTriple)
	if err != nil {
		return err
	}
	if r.requirement != expected {
		return fmt.Errorf(
			"native link ISA requirement %q does not match target %q requirement %q",
			r.requirement,
			r.targetTriple,
			expected,
		)
	}
	return nil
}

func (r NativeLinkISARequirement) TargetTriple() string {
	return r.targetTriple
}

func (r NativeLinkISARequirement) Requirement() (
	x64.EmittedISARequirement,
	error,
) {
	if err := r.Validate(); err != nil {
		return 0, err
	}
	return r.requirement, nil
}

func nativeLinkISARequirementForTarget(
	targetTriple string,
) (x64.EmittedISARequirement, error) {
	stubRequirement, err := nativeEntryStubISARequirementForTarget(targetTriple)
	if err != nil {
		return 0, err
	}
	formatRequirement, err := nativeExecutableFormatISARequirementForTarget(
		targetTriple,
	)
	if err != nil {
		return 0, err
	}
	formatCoversStub, err := formatRequirement.Covers(stubRequirement)
	if err != nil {
		return 0, err
	}
	if formatCoversStub {
		return formatRequirement, nil
	}
	return stubRequirement, nil
}

func nativeEntryStubISARequirementForTarget(
	targetTriple string,
) (x64.EmittedISARequirement, error) {
	switch targetTriple {
	case "linux-x64":
		e, _ := buildEntryStubSysVUnixX64(60)
		return e.EmittedISARequirement(), nil
	case "linux-x32":
		const x32SyscallBit = 0x40000000
		e, _ := buildEntryStubSysVUnixX64(x32SyscallBit + 60)
		return e.EmittedISARequirement(), nil
	case "macos-x64":
		e, _ := buildEntryStubSysVUnixX64(macosSyscallExit)
		return e.EmittedISARequirement(), nil
	case "windows-x64":
		e, _, _ := buildEntryStubWin64X64()
		return e.EmittedISARequirement(), nil
	case "linux-x86":
		return x64.EmittedISARequirementPortable, nil
	default:
		return 0, fmt.Errorf(
			"native link ISA requirement: unsupported target %q",
			targetTriple,
		)
	}
}

// Executable writers currently add only baseline scalar loader, PLT, import,
// relocation, and header bytes. This explicit boundary must change before a
// writer adds target-specific machine instructions.
func nativeExecutableFormatISARequirementForTarget(
	targetTriple string,
) (x64.EmittedISARequirement, error) {
	switch targetTriple {
	case "linux-x64", "linux-x32", "linux-x86", "macos-x64", "windows-x64":
		return x64.EmittedISARequirementPortable, nil
	default:
		return 0, fmt.Errorf(
			"native executable format ISA requirement: unsupported target %q",
			targetTriple,
		)
	}
}
