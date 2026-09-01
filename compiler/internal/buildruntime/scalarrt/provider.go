package scalarrt

import (
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func SelectProvider(target string, objects []*tobj.Object) ([]*tobj.Object, error) {
	contract := runtimeabi.ScalarTrapContractV1()
	referenced := false
	var provider *tobj.Object
	for _, obj := range objects {
		if obj == nil {
			continue
		}
		if obj.Target != "" && obj.Target != target {
			return nil, fmt.Errorf(
				"SCALARRT1010 object %q target %q does not match %q",
				obj.Module,
				obj.Target,
				target,
			)
		}
		for _, reloc := range obj.Relocs {
			if reloc.Name == contract.Symbol {
				referenced = true
			}
		}
		for _, symbol := range obj.Symbols {
			if symbol.Name != contract.Symbol {
				continue
			}
			if provider != nil && provider != obj {
				return nil, fmt.Errorf("SCALARRT1011 duplicate scalar trap provider")
			}
			provider = obj
		}
	}
	if provider != nil {
		if err := ValidateObject(provider); err != nil {
			return nil, err
		}
		return append([]*tobj.Object(nil), objects...), nil
	}
	if !referenced {
		return append([]*tobj.Object(nil), objects...), nil
	}
	var builtin *tobj.Object
	var err error
	switch target {
	case "linux-x64":
		builtin, err = BuildLinuxX64Object()
	case "windows-x64":
		builtin, err = BuildWindowsX64Object()
	case "macos-x64":
		builtin, err = BuildMacOSX64Object()
	case "linux-x32":
		builtin, err = BuildLinuxX32Object()
	case "linux-x86":
		builtin, err = BuildLinuxX86Object()
	default:
		return nil, fmt.Errorf(
			"SCALARRT1012 target %q has no native scalar trap provider",
			target,
		)
	}
	if err != nil {
		return nil, err
	}
	selected := append([]*tobj.Object(nil), objects...)
	return append(selected, builtin), nil
}
