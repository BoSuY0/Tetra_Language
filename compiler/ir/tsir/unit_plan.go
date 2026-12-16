// The bootstrap compiler must verify structured programs from the native
// compiler independently. Do not serialize Go implementation types in the
// portable plan. checkUnits still rebuilds and validates the physical plan.
package tsir

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

const planPrefix = "p1:"

func memoryRole(v Definition) byte {
	switch v.Op {
	case "param":
		switch v.Labels[0] {
		case "borrow":
			return 2
		case "inout":
			return 3
		case "consume":
			return 4
		}
		return 1
	case "local", "bind", "range":
		return 5
	case "load", "index", "member":
		return 6
	case "store":
		return 7
	case "construct":
		return 8
	case "invoke":
		if v.Name == "core.make_u8" {
			return 9
		}
		return 10
	case "return":
		return 11
	}
	return 0
}

// BindUnits checked the single-use postorder tree, including arities, before
// this call. A forward scan gives subtree starts. A reverse scan propagates
// the lexical region and unique consumer through the same edges.
func unitLifetimes(u Unit) [sha256.Size]byte {
	rows := make([]byte, 13*len(u.Code))
	row := func(i int) []byte { return rows[i*13 : (i+1)*13] }
	le := binary.LittleEndian
	for i, v := range u.Code {
		r := row(i)
		r[0] = memoryRole(v)
		first := uint32(i + 1)
		for _, child := range v.Args {
			if child != 0 {
				first = le.Uint32(row(int(child) - 1)[1:])
				break
			}
		}
		le.PutUint32(r[1:], first)
	}
	for i := len(u.Code) - 1; i >= 0; i-- {
		v := u.Code[i]
		owner := le.Uint32(row(i)[9:])
		if v.Op == "fn" || v.Op == "region" {
			owner = uint32(i + 1)
		}
		for _, child := range v.Args {
			if child != 0 {
				r := row(int(child) - 1)
				le.PutUint32(r[5:], uint32(i+1))
				le.PutUint32(r[9:], owner)
			}
		}
	}
	return sha256.Sum256(rows)
}

func portablePlans(p Program) (map[string]string, error) {
	p.Units = slices.Clone(p.Units)
	for i := range p.Units {
		p.Units[i].MemoryPlan = planPrefix + strings.Repeat("\x00", 64)
	}
	var e encoder
	e.program(p)
	if e.err != nil {
		return nil, e.err
	}
	world := sha256.Sum256(e.buf)
	var input [88]byte
	copy(input[:], "tetra.unit-memory.v1")
	copy(input[20:], world[:])
	plans := make(map[string]string, len(p.Units))
	for i, u := range p.Units {
		binary.LittleEndian.PutUint32(input[52:], uint32(i))
		rows := unitLifetimes(u)
		copy(input[56:], rows[:])
		plans[u.Name] = fmt.Sprintf("%s%x", planPrefix, sha256.Sum256(input[:]))
	}
	return plans, nil
}
