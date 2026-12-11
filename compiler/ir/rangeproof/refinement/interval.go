// Package refinement proves bounds without importing the semantic checker.
// Endpoints are immutable and exact even at -2^63 and 2^64-1.
package refinement

import (
	"fmt"
	"math/big"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
)

type Interval struct{ low, high *big.Int }

func number(magnitude uint64, negative bool) *big.Int {
	n := new(big.Int).SetUint64(magnitude)
	if negative {
		n.Neg(n)
	}
	return n
}

func Literal(magnitude uint64, negative bool) Interval {
	n := number(magnitude, negative)
	return Interval{n, n}
}

func (r Interval) Known() bool {
	return r.low != nil && r.high != nil && r.low.Cmp(r.high) <= 0
}

func (r Interval) Contains(v Interval) bool {
	return r.Known() && v.Known() && r.low.Cmp(v.low) <= 0 && r.high.Cmp(v.high) >= 0
}

func (r Interval) String() string {
	if !r.Known() {
		return "unknown"
	}
	if r.low.Cmp(r.high) == 0 {
		return r.low.String()
	}
	return fmt.Sprintf("[%s, %s]", r.low, r.high)
}

// Domain intersects the representable values with each conjunct in order.
func Domain(kind scalar.Kind, bounds []frontend.IntegerBound) (Interval, error) {
	if !kind.Integer() {
		return Interval{}, fmt.Errorf("where requires an integer type")
	}
	r := Interval{number(kind.MinSignedMagnitude(), true), number(kind.MaxInteger(), false)}
	for _, b := range bounds {
		n := number(b.Magnitude, b.Negative)
		switch b.Op {
		case ">":
			n.Add(n, big.NewInt(1))
			fallthrough
		case ">=":
			if n.Cmp(r.low) > 0 {
				r.low = n
			}
		case "<":
			n.Sub(n, big.NewInt(1))
			fallthrough
		case "<=":
			if n.Cmp(r.high) < 0 {
				r.high = n
			}
		case "==":
			if n.Cmp(r.low) > 0 {
				r.low = n
			}
			if n.Cmp(r.high) < 0 {
				r.high = n
			}
		default:
			return Interval{}, fmt.Errorf("unknown where comparison %q", b.Op)
		}
		if !r.Known() {
			return Interval{}, fmt.Errorf("empty where range for %s", kind)
		}
	}
	return r, nil
}

// Arithmetic loses the proof rather than assuming machine arithmetic cannot wrap.
func Arithmetic(kind scalar.Kind, op frontend.TokenType, a, b Interval) Interval {
	if !a.Known() || !b.Known() {
		return Interval{}
	}
	var r Interval
	switch op {
	case frontend.TokenPlus:
		r = Interval{new(big.Int).Add(a.low, b.low), new(big.Int).Add(a.high, b.high)}
	case frontend.TokenMinus:
		r = Interval{new(big.Int).Sub(a.low, b.high), new(big.Int).Sub(a.high, b.low)}
	default:
		return Interval{}
	}
	if domain, err := Domain(kind, nil); err == nil && domain.Contains(r) {
		return r
	}
	return Interval{}
}
