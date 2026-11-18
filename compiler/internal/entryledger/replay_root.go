package entryledger

import (
	"errors"
	"path/filepath"
	"sync/atomic"
)

var replayImageRoot atomic.Pointer[string]

// OverrideReplayImageRoot restores the recorded virtual root inside the worker.
// The isolated namespace deliberately does not expose a synthetic go.work.
func OverrideReplayImageRoot(root string) (func(), error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || root == string(filepath.Separator) {
		return nil, errors.New("replay image root must be a clean absolute directory")
	}
	previous := replayImageRoot.Swap(&root)
	return func() { replayImageRoot.Store(previous) }, nil
}
