package actorsrt

import (
	"tetra_language/compiler/ir/format/tobj"
)

func BuildMacOSX64(entries []string) (*tobj.Object, error) {
	return cachedActorObject(macOSActorObjects, entries, buildMacOSX64)
}

func buildMacOSX64(entries []string) (*tobj.Object, error) {
	const macMapPrivateAnon = 0x1002
	return buildSysVUnixX64(
		entries,
		darwinLibraryCall,
		darwinLibraryCall,
		macMapPrivateAnon,
		false,
		false,
		SurfaceHostIPCOptions{},
	)
}
