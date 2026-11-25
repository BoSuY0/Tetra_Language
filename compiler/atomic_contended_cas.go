package compiler

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
)

const atomicContendedCASWorkers = 4

func runAtomicContendedCAS64(iters int) (uint64, error) {
	const workers = atomicContendedCASWorkers
	var counter atomic.Uint64
	var wg sync.WaitGroup
	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				for {
					old := counter.Load()
					if counter.CompareAndSwap(old, old+1) {
						break
					}
					atomicStressYield(i, worker)
				}
				atomicStressYield(i, worker+17)
			}
		}(worker)
	}
	wg.Wait()
	want := uint64(workers * iters)
	got := counter.Load()
	if got != want {
		return got, fmt.Errorf("64-bit pointer CAS counter = %d, want %d", got, want)
	}
	return got, nil
}

func atomicStressYield(iter int, salt int) {
	x := uint32(iter*1103515245 + salt*12345 + 0x9e3779b9)
	if x&7 == 0 {
		runtime.Gosched()
	}
}
