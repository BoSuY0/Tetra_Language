package entryledger

import (
	"encoding/json"
	"sync"

	"tetra_language/compiler/internal/buildapi"
)

type incrementalSession struct {
	mu   sync.Mutex
	used bool
}

var incrementalSessions sync.Map

// RegisterIncrementalSession is called only while recording, after construction.
func RegisterIncrementalSession(session any) {
	incrementalSessions.Store(session, &incrementalSession{})
}

// AcquireIncrementalSession serializes recorded calls and proves the first call.
// An untracked or previously used session cannot be reconstructed from one entry.
func AcquireIncrementalSession(session any) (func(), bool) {
	value, ok := incrementalSessions.Load(session)
	if !ok {
		return func() {}, false
	}
	state := value.(*incrementalSession)
	state.mu.Lock()
	fresh := !state.used
	state.used = true
	return state.mu.Unlock, fresh
}

func BeginNamedBuild(name, input, output, target string, opt buildapi.BuildOptions) *Build {
	build := BeginBuild(input, output, target, opt, false)
	if build != nil {
		build.entry.Entry = name
	}
	return build
}

// Refuse keeps an observed entry visible but prevents it from proving equality.
func (build *Build) Refuse(reason string) {
	if build == nil {
		return
	}
	build.mu.Lock()
	defer build.mu.Unlock()
	build.entry.Reason += "; " + reason
}

func (build *Build) RecordValue(name string, value any) {
	if build == nil {
		return
	}
	raw, err := json.Marshal(value)
	if err != nil {
		build.Refuse("session state serialization failed")
		return
	}
	build.mu.Lock()
	defer build.mu.Unlock()
	build.entry.OutputDigests[name] = Digest(raw)
}
