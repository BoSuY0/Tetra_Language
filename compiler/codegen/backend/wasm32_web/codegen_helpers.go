package wasm32_web

import "fmt"

func validateWasmObjectExports(funcs []Function) error {
	reserved := map[string]struct{}{
		"memory":              {},
		"tetra_main":          {},
		"__tetra_heap_cursor": {},
	}
	seen := make(map[string]string)
	for _, fn := range funcs {
		if fn.ExportName == "" {
			continue
		}
		if _, exists := reserved[fn.ExportName]; exists {
			return fmt.Errorf("wasm backend: function '%s' uses reserved Web ABI export '%s'", fn.Name, fn.ExportName)
		}
		if other, exists := seen[fn.ExportName]; exists {
			return fmt.Errorf(
				"wasm backend: duplicate explicit export '%s' for functions '%s' and '%s'",
				fn.ExportName,
				other,
				fn.Name,
			)
		}
		seen[fn.ExportName] = fn.Name
	}
	return nil
}
