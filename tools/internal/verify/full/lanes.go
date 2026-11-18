package full

import (
	"context"
	"sync"

	"tetra_language/tools/internal/verify/ledger"
)

// legOutcome is what one finished leg returned.
type legOutcome struct {
	result  legResult
	results []ledger.Result
	err     error
}

// legLanes runs independent lanes of legs at the same time. Each lane runs its
// own legs one after another, in the order given. A leg that returns an error
// stops every lane: the legs still running are canceled and the later ones do
// not start.
type legLanes struct {
	cancel context.CancelFunc
	done   map[string]chan legOutcome
	wait   sync.WaitGroup
	mu     sync.Mutex
	first  error
}

func startLanes(parent context.Context, lanes [][]inventoryLeg,
	run func(context.Context, inventoryLeg) legOutcome,
) *legLanes {
	ctx, cancel := context.WithCancel(parent)
	l := &legLanes{cancel: cancel, done: make(map[string]chan legOutcome)}
	for _, lane := range lanes {
		for _, leg := range lane {
			l.done[leg.ID] = make(chan legOutcome, 1)
		}
	}
	for _, lane := range lanes {
		l.wait.Add(1)
		go func(lane []inventoryLeg) {
			defer l.wait.Done()
			for _, leg := range lane {
				if stopped := l.firstError(); stopped != nil {
					l.done[leg.ID] <- legOutcome{err: stopped, result: legResult{ID: leg.ID,
						Kind: leg.Kind, Status: "incomplete",
						Detail: "not run: another leg did not complete"}}
					continue
				}
				outcome := run(ctx, leg)
				if outcome.err != nil {
					l.mu.Lock()
					if l.first == nil {
						l.first = outcome.err
					}
					l.mu.Unlock()
					cancel()
				}
				l.done[leg.ID] <- outcome
			}
		}(lane)
	}
	return l
}

func (l *legLanes) firstError() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.first
}

// take waits for one leg. A leg that was canceled because another leg failed
// reports that first failure, not its own cancellation.
func (l *legLanes) take(id string) legOutcome {
	outcome := <-l.done[id]
	if outcome.err != nil {
		outcome.err = l.firstError()
	}
	return outcome
}

// stop cancels the legs that still run and waits for the lanes to end.
func (l *legLanes) stop() {
	l.cancel()
	l.wait.Wait()
}
