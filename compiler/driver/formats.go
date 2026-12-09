package driver

import (
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/frontend/formats"
)

type FormatInfo = formats.Info

const (
	T4SourceExtension          = formats.T4SourceExtension
	LegacyTetraSourceExtension = formats.LegacyTetraSourceExtension
	TodexFragmentExtension     = formats.TodexFragmentExtension
	T4SeedExtension            = formats.T4SeedExtension
	T4InterfaceExtension       = formats.T4InterfaceExtension
	T4ProofExtension           = formats.T4ProofExtension
	T4ReplayExtension          = formats.T4ReplayExtension
	T4QuestExtension           = formats.T4QuestExtension
	NeedMapExtension           = formats.NeedMapExtension

	CapsuleFileName       = formats.CapsuleFileName
	LegacyCapsuleFileName = formats.LegacyCapsuleFileName
	SemanticLockFileName  = formats.SemanticLockFileName
	DefaultSourceFileName = formats.DefaultSourceFileName
	LegacySourceFileName  = formats.LegacySourceFileName
	DefaultSeedFileName   = formats.DefaultSeedFileName
	DefaultNeedMapName    = formats.DefaultNeedMapName
)

func T4Formats() []FormatInfo {
	entryledger.Unrecordable("T4Formats", "entry replay is not implemented")
	return formats.All()
}

func SourceExtensions() []string {
	entryledger.Unrecordable("SourceExtensions", "entry replay is not implemented")
	return formats.SourceExtensions()
}

func IsSourceFile(path string) bool {
	entryledger.Unrecordable("IsSourceFile", "entry replay is not implemented")
	return formats.IsSourceFile(path)
}
