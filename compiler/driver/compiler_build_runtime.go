package driver

import (
	buildapi "tetra_language/compiler/driver/buildapi"
	"tetra_language/compiler/opt/optlevel"
)

type EmitMode = buildapi.EmitMode

const (
	EmitExe          = buildapi.EmitExe
	EmitObject       = buildapi.EmitObject
	EmitLibrary      = buildapi.EmitLibrary
	EmitNativeObject = buildapi.EmitNativeObject
	EmitBinary       = buildapi.EmitBinary
	EmitStaticLib    = buildapi.EmitStaticLib
	EmitSharedLib    = buildapi.EmitSharedLib
)

type RuntimeMode = buildapi.RuntimeMode

const (
	RuntimeAuto     = buildapi.RuntimeAuto
	RuntimeSelfHost = buildapi.RuntimeSelfHost
	RuntimeBuiltin  = buildapi.RuntimeBuiltin
)

type BuildOptions = buildapi.BuildOptions

type OptimizationLevel = optlevel.Level

const (
	OptimizeNone       = optlevel.O0
	OptimizeBasic      = optlevel.O1
	OptimizeRelease    = optlevel.O2
	OptimizeAggressive = optlevel.O3
	OptimizeSize       = optlevel.Os
)

type MemoryRuntimePolicy = buildapi.MemoryRuntimePolicy

const (
	MemoryRuntimeAuto   = buildapi.MemoryRuntimeAuto
	MemoryRuntimeLegacy = buildapi.MemoryRuntimeLegacy
	MemoryRuntimeV2     = buildapi.MemoryRuntimeV2
	MemoryRuntimeNone   = buildapi.MemoryRuntimeNone
)

type BuildStats = buildapi.BuildStats
