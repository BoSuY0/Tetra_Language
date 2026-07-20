package runner

import (
	"io"
	"os"
)

const InternalLaunchArg = "__tetra_internal_launch_v1"

type LaunchSpec struct {
	LauncherPath    string
	LauncherBinding ExecutableBindingV1
	Plan            Plan
	Confinement     ConfinementSpec
	BrokerFD3       *os.File
	PolicyFD4       *os.File
	Stdout          io.Writer
	Stderr          io.Writer
}

type LaunchResult struct {
	ExitCode int
	Signal   int
}

type launchEnvelope struct {
	Schema      string          `json:"schema"`
	Plan        Plan            `json:"plan"`
	Confinement ConfinementSpec `json:"confinement"`
}
