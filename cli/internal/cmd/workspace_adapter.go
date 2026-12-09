package cmd

import "tetra_language/cli/internal/cmd/workspace"

type workspaceManifest = workspace.Manifest

var (
	loadWorkspace               = workspace.Load
	findWorkspacePath           = workspace.Find
	parseWorkspace              = workspace.Parse
	writeWorkspaceManifest      = workspace.Write
	normalizeWorkspaceMemberArg = workspace.MemberArgument
	cleanWorkspaceMemberPath    = workspace.CleanMemberPath
)
