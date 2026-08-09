package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"

	"golang.org/x/text/unicode/norm"
)

const (
	xTextModule  = "golang.org/x/text"
	xTextVersion = "v0.40.0"
	xTextSum     = "h1:Ub2Z6/xjgF1WrYQz2nuITOEegKFtiIy+rieRJ5lHZKs="
)

var readBuildInfo = debug.ReadBuildInfo

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(output *os.File) error {
	if norm.Version != "13.0.0" && norm.Version != "15.0.0" {
		return fmt.Errorf("AUTHORITY_SOURCE_LOCK_MISMATCH: x/text tables differ")
	}
	info, ok := readBuildInfo()
	if !ok || info == nil {
		return fmt.Errorf("AUTHORITY_SOURCE_LOCK_MISMATCH: build information absent")
	}
	matched := 0
	for _, dependency := range info.Deps {
		if dependency == nil || dependency.Path != xTextModule {
			continue
		}
		matched++
		if dependency.Version != xTextVersion || dependency.Sum != xTextSum ||
			dependency.Replace != nil {
			return fmt.Errorf("AUTHORITY_SOURCE_LOCK_MISMATCH: x/text identity differs")
		}
	}
	if matched != 1 {
		return fmt.Errorf("AUTHORITY_SOURCE_LOCK_MISMATCH: x/text count differs")
	}
	return json.NewEncoder(output).Encode(map[string]any{
		"module": xTextModule, "module_sum": xTextSum,
		"normalization_table_version": norm.Version,
		"status":                      "PASS", "version": xTextVersion,
	})
}
