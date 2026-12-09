// Package capture passes source reads to active shadow ledger builds.
package capture

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

type Observer struct {
	Read      func(path string, data []byte, err error)
	Lookup    func(path string, err error)
	GlobStart func(pattern string)
	Glob      func(pattern string, matches []string, err error, started bool)
	Env       func(name, value string, present bool)
}

// Getenv reports a compiler environment read without retaining its value.
func Getenv(name string) string {
	value, present := os.LookupEnv(name)
	if !Active() {
		return value
	}
	observers.Lock()
	defer observers.Unlock()
	for _, observer := range observers.all {
		if observer.Env != nil {
			observer.Env(name, value, present)
		}
	}
	return value
}

var observers = struct {
	sync.Mutex
	next uint64
	all  map[uint64]Observer
}{all: make(map[uint64]Observer)}

var count atomic.Int64

// Active permits read sites to keep the normal path unchanged when disabled.
func Active() bool { return count.Load() != 0 }

// Start attaches an observer until the returned function is called. Reads are
// broadcast to overlapping builds: an extra input is safer than a missed one.
func Start(observer Observer) func() {
	observers.Lock()
	observers.next++
	id := observers.next
	observers.all[id] = observer
	count.Add(1)
	observers.Unlock()
	return func() {
		observers.Lock()
		if _, ok := observers.all[id]; ok {
			delete(observers.all, id)
			count.Add(-1)
		}
		observers.Unlock()
	}
}

// Read reports bytes actually returned by an instrumented compiler read.
func Read(path string, data []byte, err error) {
	if !Active() {
		return
	}
	observers.Lock()
	defer observers.Unlock()
	for _, observer := range observers.all {
		if observer.Read != nil {
			observer.Read(path, data, err)
		}
	}
}

// Lookup reports whether an instrumented filesystem lookup found a path.
func Lookup(path string, err error) {
	if !Active() {
		return
	}
	observers.Lock()
	defer observers.Unlock()
	for _, observer := range observers.all {
		if observer.Lookup != nil {
			observer.Lookup(path, err)
		}
	}
}

// Glob records both sides of a directory search without changing its result.
func Glob(pattern string) ([]string, error) {
	if !Active() {
		return filepath.Glob(pattern)
	}
	observers.Lock()
	started := make(map[uint64]bool, len(observers.all))
	for id, observer := range observers.all {
		if observer.GlobStart != nil {
			observer.GlobStart(pattern)
			started[id] = true
		}
	}
	observers.Unlock()
	matches, err := filepath.Glob(pattern)
	observers.Lock()
	defer observers.Unlock()
	for id, observer := range observers.all {
		if observer.Glob != nil {
			observer.Glob(pattern, matches, err, started[id])
		}
	}
	return matches, err
}
