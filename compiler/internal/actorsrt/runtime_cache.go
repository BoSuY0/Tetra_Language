package actorsrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/format/tobj"
)

var (
	linuxActorObjects   = tobj.NewObjectCache[string](32)
	macOSActorObjects   = tobj.NewObjectCache[string](32)
	windowsActorObjects = tobj.NewObjectCache[string](32)
)

func cachedActorObject(
	cache *tobj.ObjectCache[string],
	entries []string,
	build func([]string) (*tobj.Object, error),
) (*tobj.Object, error) {
	const maxKeyBytes = 4096
	var key []byte
	for _, entry := range entries {
		key = binary.AppendUvarint(key, uint64(len(entry)))
		if len(entry) > maxKeyBytes-len(key) {
			return build(entries)
		}
		key = append(key, entry...)
	}
	return cache.Build(string(key), func() (*tobj.Object, error) { return build(entries) })
}
