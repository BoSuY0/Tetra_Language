package main

import (
	"encoding/json"
	"fmt"
	"os"

	compiler "tetra_language/compiler"
)

func main() {
	stats, err := compiler.BuildFileWithStatsOpt(os.Args[1], os.Args[2], "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(stats); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
