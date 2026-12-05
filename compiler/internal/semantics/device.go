package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

type DeviceSpec struct {
	Op     ir.DeviceOp
	Scalar string
	MMIO   bool
}

func (d DeviceSpec) requiresMMIO() bool {
	return d.MMIO || d.Op == ir.DeviceVolatileRead || d.Op == ir.DeviceVolatileWrite
}

func DeviceIntrinsic(name string) (DeviceSpec, bool) {
	switch name {
	case "core.volatile_read":
		return DeviceSpec{Op: ir.DeviceVolatileRead}, true
	case "core.volatile_write":
		return DeviceSpec{Op: ir.DeviceVolatileWrite}, true
	case "core.memory_barrier_read":
		return DeviceSpec{Op: ir.DeviceFenceRead}, true
	case "core.memory_barrier_write":
		return DeviceSpec{Op: ir.DeviceFenceWrite}, true
	case "core.memory_barrier_full":
		return DeviceSpec{Op: ir.DeviceFenceFull}, true
	case "core.compiler_fence":
		return DeviceSpec{Op: ir.DeviceFenceCompiler}, true
	case "core.cpu_relax":
		return DeviceSpec{Op: ir.DeviceRelax}, true
	}
	for _, candidate := range []struct {
		prefix string
		op     ir.DeviceOp
		port   bool
	}{
		{"core.mmio_read_", ir.DeviceVolatileRead, false},
		{"core.mmio_write_", ir.DeviceVolatileWrite, false},
		{"core.port_in_", ir.DevicePortIn, true},
		{"core.port_out_", ir.DevicePortOut, true},
	} {
		if width, ok := strings.CutPrefix(name, candidate.prefix); ok {
			switch width {
			case "u8", "u16", "u32":
				return DeviceSpec{candidate.op, width, true}, true
			case "u64":
				if !candidate.port {
					return DeviceSpec{candidate.op, width, true}, true
				}
			}
		}
	}
	return DeviceSpec{}, false
}

func checkDeviceCall(
	e *frontend.CallExpr, spec DeviceSpec, types map[string]*TypeInfo, module string,
	imports map[string]string, check func(frontend.Expr) (string, error),
) (string, error) {
	bad := func(message string) (string, error) {
		return "", fmt.Errorf("%s: %s: %s", frontend.FormatPos(e.At), e.Name, message)
	}
	n, results, _ := ir.DeviceOperation(spec.Op)
	if len(e.Args) != n {
		return bad(fmt.Sprintf("expected %d argument(s)", n))
	}
	scalar := spec.Scalar
	generic := scalar == "" && (spec.Op == ir.DeviceVolatileRead || spec.Op == ir.DeviceVolatileWrite)
	if generic {
		if len(e.TypeArgs) != 1 {
			return bad("expected one scalar type argument")
		}
		var err error
		scalar, err = resolveTypeName(&e.TypeArgs[0], module, imports)
		if err != nil {
			return "", err
		}
		kind := AssemblyScalar(scalar, types)
		if kind.Bits() == 0 {
			return bad("the type argument must be a scalar or raw pointer")
		}
		e.TypeArgs[0].Name = scalar
	} else if len(e.TypeArgs) != 0 {
		return bad("does not take type arguments")
	}
	if n != 0 {
		address, err := check(e.Args[0])
		if err != nil {
			return "", err
		}
		switch spec.Op {
		case ir.DevicePortIn, ir.DevicePortOut:
			if address != "u16" {
				return bad("the port number must be u16")
			}
		default:
			elem, mutable, typed := RawPointerElement(address)
			valid := typed && elem == scalar && (results != 0 || mutable)
			if spec.MMIO && address == "usize" {
				valid = true
			}
			if !valid {
				return bad("expected a matching raw pointer (mutable for writes) or MMIO address")
			}
		}
	}
	if n == 2 {
		value, err := check(e.Args[1])
		if err != nil {
			return "", err
		}
		if value != scalar {
			return bad("the value type must be " + scalar)
		}
	}
	e.ResolvedType = "void"
	if results != 0 {
		e.ResolvedType = scalar
	}
	return e.ResolvedType, nil
}
