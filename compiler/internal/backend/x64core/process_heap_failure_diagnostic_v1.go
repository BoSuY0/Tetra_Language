package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
)

const processHeapMmapFailureDiagnosticV1 = "tetra: process heap mmap allocation failed\n"

func emitProcessHeapMmapFailureDiagnosticV1(
	e *x64.Emitter,
	abi x64abi.ABI,
	leas *[]x64obj.LeaPatch,
	dataIndex int,
) error {
	sysv, ok := abi.(*x64abi.SysVUnix)
	if !ok || sysv.SysWrite == 0 {
		return fmt.Errorf("process heap failure diagnostic requires SysV write")
	}
	if leas == nil || dataIndex < 0 {
		return fmt.Errorf("process heap failure diagnostic is missing immutable data")
	}
	*leas = append(
		*leas,
		x64obj.LeaPatch{At: e.LeaRsiRipDisp(), DataIndex: dataIndex},
	)
	e.MovEdxImm32(uint32(len(processHeapMmapFailureDiagnosticV1)))
	e.MovEdiImm32(2)
	e.MovEaxImm32(sysv.SysWrite)
	e.Syscall()
	return nil
}
