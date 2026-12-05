package module

import (
	"bytes"
	"crypto/sha256"
	"path/filepath"
	"sync"

	"tetra_language/compiler/internal/formats"
	"tetra_language/compiler/internal/frontend"
)

const (
	coreParseCapacity  = 128
	maxCoreSourceBytes = 1 << 20
)

type coreSourceKey struct {
	size   int
	mtime  int64
	digest [sha256.Size]byte
}

type coreParse struct {
	key  coreSourceKey
	load func() (*frontend.FileAST, error)
}

var coreParses = struct {
	sync.RWMutex
	entries map[string]coreParse
}{entries: make(map[string]coreParse)}

func isCoreSourcePath(path string) bool {
	ext := filepath.Ext(path)
	if ext != formats.T4SourceExtension && ext != formats.LegacyTetraSourceExtension {
		return false
	}
	for dir := filepath.Dir(path); ; {
		parent := filepath.Dir(dir)
		if filepath.Base(dir) == "core" && filepath.Base(parent) == "lib" {
			return filepath.IsAbs(path)
		}
		if dir == parent {
			return false
		}
		dir = parent
	}
}

func parseCoreSource(path string, src []byte, mtime int64) (*frontend.FileAST, error) {
	// A same-size replacement can have the original timestamp. Only reuse
	// the parse if the bytes read by this load still match.
	key := coreSourceKey{len(src), mtime, sha256.Sum256(src)}
	coreParses.RLock()
	entry := coreParses.entries[path]
	coreParses.RUnlock()
	if entry.load == nil || entry.key != key {
		coreParses.Lock()
		entry = coreParses.entries[path]
		if entry.load == nil || entry.key != key {
			if entry.load == nil && len(coreParses.entries) >= coreParseCapacity {
				for old := range coreParses.entries {
					delete(coreParses.entries, old)
					break
				}
			}
			entry = coreParse{key, sync.OnceValues(func() (*frontend.FileAST, error) {
				return parseModuleSource(path, bytes.Clone(src))
			})}
			coreParses.entries[path] = entry
		}
		coreParses.Unlock()
	}
	file, err := entry.load()
	if err != nil {
		return nil, err
	}
	// Fragment merging and semantic checking mutate files in a world.
	if bytes.Equal(file.Src, src) {
		view := *file
		view.Src = nil
		copied := frontend.CloneParsedFile(&view)
		copied.Src = src // This load already owns these bytes.
		return copied, nil
	}
	return frontend.CloneParsedFile(file), nil
}
