package stdlib_test

import (
	"runtime"
	"testing"
)

func TestAuthenticatedFutexGate(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the futex gate uses the authenticated Linux x86-64 memory runtime")
	}
	const source = `module app
import lib.core.sync.native_futex as futex
import lib.sys.linux as linux

func main() -> Int
uses alloc, capability, io, mem:
    let state = core.make_u8(futex.SIZE)
    unsafe:
        let memory = core.cap_mem()
        if !futex.try_lock(state, memory) || futex.try_lock(state, memory):
            return 3
        let before = futex.sequence(state, memory)
        if futex.notify(state, memory) != 0 || futex.unlock(state, memory) != 0:
            return 4
        if futex.wait_change(state, before, memory) != 0:
            return 5
        if futex.lock(state, memory) != 0 || futex.sequence(state, memory) != before + 1:
            return 6
        if futex.unlock(state, memory) != 0 || futex.unlock(state, memory) != -linux.EINVAL:
            return 7
    return 0
`
	path, err := buildVectorFixture(t, source, "optimized")
	if err != nil {
		t.Fatal(err)
	}
	run(t, path, 0, "")
}
