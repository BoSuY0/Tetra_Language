//go:build race

package jsonexact_test

// underRace is set when the race detector is on. It makes sync.Pool drop what
// is put into it, so a reused buffer is not always there.
const underRace = true
