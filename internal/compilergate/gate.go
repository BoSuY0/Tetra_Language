package compilergate

import (
	"context"
	"errors"
	"os"
)

const (
	Environment = "TETRA_COMPILER_GATE"
	BuildTag    = "tetra_compiler_gate"
	Schema      = "tetra.compiler-gate.v1"
	MaxActive   = 4
)

var errUnsupported = errors.New("compiler gate requires Linux amd64 with peer pidfd support")

type Peer struct {
	PID int
	UID uint32
}

type Config struct {
	Limit     int
	Authorize func(peer Peer, hook string) (participant string, err error)
	Reconcile func(Ledger) error
}

type Event struct {
	Sequence    int    `json:"sequence"`
	Lease       int    `json:"lease"`
	Kind        string `json:"kind"`
	PID         int    `json:"pid"`
	Participant string `json:"participant"`
	Hook        string `json:"hook"`
	Active      int    `json:"active"`
	Reason      string `json:"reason,omitempty"`
}

type Ledger struct {
	Schema     string  `json:"schema"`
	Run        string  `json:"run"`
	Limit      int     `json:"limit"`
	HighWater  int     `json:"high_water"`
	Active     int     `json:"active"`
	Events     []Event `json:"events"`
	Reconciled bool    `json:"reconciled"`
	Fault      string  `json:"fault,omitempty"`
}

type Lease struct {
	finish func(string) error
}

func Enter(ctx context.Context, hook string) (*Lease, error) {
	binding, set := os.LookupEnv(Environment)
	if !required {
		if set {
			return nil, errors.New("compiler gate build tag missing")
		}
		return nil, nil
	}
	if binding == "" {
		return nil, errors.New("compiler gate binding missing")
	}
	return acquire(ctx, binding, hook)
}

func (l *Lease) Finish(errp *error) {
	if l == nil {
		return
	}
	if p := recover(); p != nil {
		_ = l.finish("abort")
		panic(p)
	}
	if err := l.finish("end"); err != nil {
		*errp = errors.Join(*errp, err)
	}
}
