//go:build !linux || !amd64

package compilergate

import (
	"context"
	"errors"
)

type Broker struct{}

func New(Config) (*Broker, error)                             { return nil, errUnsupported }
func (*Broker) Binding() string                               { return "" }
func (*Broker) Close() (Ledger, error)                        { return Ledger{}, errUnsupported }
func acquire(context.Context, string, string) (*Lease, error) { return nil, errUnsupported }

func (*Broker) PrepareReplay(ReplayRequest) (*ReplayCapability, error) {
	return nil, errUnsupported
}

func EnterReplay(string) (*Lease, error) {
	return nil, errors.Join(ErrAdmission, errUnsupported)
}
