package main

import (
	"flag"
	"fmt"

	"tetra_language/compiler"
)

type optimizationFlag struct {
	name    string
	level   compiler.OptimizationLevel
	enabled *bool
}

type buildOptimizationFlags []optimizationFlag

func addBuildOptimizationFlags(fs *flag.FlagSet) buildOptimizationFlags {
	return buildOptimizationFlags{
		{"O0", compiler.OptimizeNone, fs.Bool("O0", false, "omit optimization passes")},
		{"O1", compiler.OptimizeBasic, fs.Bool("O1", false, "enable local SSA optimization")},
		{"O2", compiler.OptimizeRelease, fs.Bool("O2", false, "enable release optimization")},
		{"O3", compiler.OptimizeAggressive, fs.Bool("O3", false, "enable aggressive optimization")},
		{"Os", compiler.OptimizeSize, fs.Bool("Os", false, "optimize for code size")},
		{"release", compiler.OptimizeRelease, fs.Bool("release", false, "alias for -O2")},
	}
}

func (flags buildOptimizationFlags) level() (compiler.OptimizationLevel, error) {
	var level compiler.OptimizationLevel
	var from string
	for _, candidate := range flags {
		if !*candidate.enabled {
			continue
		}
		if level != "" && level != candidate.level {
			return "", fmt.Errorf("build -%s conflicts with -%s", candidate.name, from)
		}
		level, from = candidate.level, candidate.name
	}
	return level, nil
}

func (flags buildOptimizationFlags) args() []string {
	var args []string
	for _, option := range flags {
		if *option.enabled {
			args = append(args, "-"+option.name)
		}
	}
	return args
}
