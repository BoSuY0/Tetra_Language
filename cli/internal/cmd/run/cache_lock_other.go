//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package runproc

import "sync"

var cacheLock sync.Mutex

// Publication is atomic even if two processes compile the same cache entry.
func lockCache(dir string) (func(), error) {
	cacheLock.Lock()
	return cacheLock.Unlock, nil
}
