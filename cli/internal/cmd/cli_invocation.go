package cmd

import (
	"io"
	"os/exec"
	"path/filepath"
	"slices"

	"tetra_language/compiler"
)

type cliDeps struct {
	commandLookPath     func(string) (string, error)
	webRunnerProbe      func(string) error
	execNativeProgram   func(string, io.Writer, io.Writer) int
	linuxX86HostSupport func() bool
	linuxX32HostSupport func() bool
	buildFile           func(
		string, string, string, compiler.BuildOptions,
	) (*compiler.BuildStats, error)
}

type cliInvocation struct {
	workDir string
	deps    cliDeps
}

func defaultCLI() cliInvocation {
	return newCLIInvocation("", cliDeps{})
}

func newCLIInvocation(workDir string, deps cliDeps) cliInvocation {
	if deps.commandLookPath == nil {
		deps.commandLookPath = exec.LookPath
	}
	if deps.webRunnerProbe == nil {
		deps.webRunnerProbe = probeWebRunner
	}
	if deps.execNativeProgram == nil {
		deps.execNativeProgram = func(path string, stdout, stderr io.Writer) int {
			return execProgramInDir(path, workDir, stdout, stderr)
		}
	}
	if deps.linuxX86HostSupport == nil {
		deps.linuxX86HostSupport = canRunLinuxX86OnHost
	}
	if deps.linuxX32HostSupport == nil {
		deps.linuxX32HostSupport = canRunLinuxX32OnHost
	}
	if deps.buildFile == nil {
		deps.buildFile = compiler.BuildFileWithStatsOpt
	}
	return cliInvocation{workDir: workDir, deps: deps}
}

func runCLIWithDeps(args []string, workDir string, deps cliDeps, stdout, stderr io.Writer) int {
	return newCLIInvocation(workDir, deps).run(args, stdout, stderr)
}

// Run dispatches one Tetra CLI invocation.
func Run(args []string, stdout, stderr io.Writer) int {
	return runCLI(args, stdout, stderr)
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	return runCLIWithDeps(args, "", cliDeps{}, stdout, stderr)
}

func (cli cliInvocation) path(path string) string {
	if cli.workDir == "" || path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(cli.workDir, path)
}

func (cli cliInvocation) paths(paths []string) []string {
	if cli.workDir == "" {
		return paths
	}
	resolved := slices.Clone(paths)
	for i, path := range resolved {
		resolved[i] = cli.path(path)
	}
	return resolved
}

func (cli cliInvocation) defaultPath(primary, legacy string) string {
	if fileExists(cli.path(primary)) || !fileExists(cli.path(legacy)) {
		return cli.path(primary)
	}
	return cli.path(legacy)
}
