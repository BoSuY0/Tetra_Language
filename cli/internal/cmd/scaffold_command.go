package cmd

import (
	"io"
	"tetra_language/cli/internal/cmd/new"
)

func runNew(args []string, stdout, stderr io.Writer) int {
	command := newcmd.Command{Target: defaultTarget(), WriteLock: func(capsulePath, lockPath string) error {
		return buildCapsuleArtifacts(
			capsulePath,
			capsuleArtifactBuildOptions{LockPath: lockPath, Jobs: 1},
		)
	}}
	return command.Run(args, stdout, stderr)
}

type surfaceAppTemplateSpec = newcmd.SurfaceTemplate

var surfaceAppSourceV2 = newcmd.SurfaceSource
