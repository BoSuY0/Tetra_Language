//go:build !linux || !amd64

package entryledger

func EnableReplayTrace() {}

func recorderScope() func() { return func() {} }
