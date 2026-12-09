package driver

import (
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/driver/version"
)

func Version() string {
	entryledger.Unrecordable("Version", "entry replay is not implemented")
	return version.CompilerVersion
}
