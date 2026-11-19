//go:build !linux || !amd64

package compilergate

import "context"

type Broker struct{}

func New(Config) (*Broker, error)                             { return nil, errUnsupported }
func (*Broker) Binding() string                               { return "" }
func (*Broker) Close() (Ledger, error)                        { return Ledger{}, errUnsupported }
func acquire(context.Context, string, string) (*Lease, error) { return nil, errUnsupported }
