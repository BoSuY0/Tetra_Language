package allocplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"

	"tetra_language/compiler/internal/ir"
	"tetra_language/internal/strictjson"
)

// loopCurrentOwnerIRFuncWireMemoBytesV1 bounds the function wires one process
// keeps.
const loopCurrentOwnerIRFuncWireMemoBytesV1 = 16 << 20

// loopCurrentOwnerIRFuncWiresV1 serves every physical row finalized in this
// process.
var loopCurrentOwnerIRFuncWiresV1 = newLoopCurrentOwnerIRFuncWireMemoV1(
	loopCurrentOwnerIRFuncWireMemoBytesV1,
)

// A loopCurrentOwnerIRFuncWireMemoV1 checks that a function wire is the
// canonical strict encoding of one ir.IRFunc, and keeps the wires that are.
//
// Every pass over a plan checks every row again, and the check decodes the
// whole function and encodes it back. Both steps depend on the bytes of the
// wire and on nothing else, so a wire with the same bytes as a kept one passes
// them too and names the same function. A lookup compares the whole wire, not
// only its SHA-256. A wire that is not kept, or that failed, takes the full
// check every time, so a rejection is never remembered.
//
// Kept wires are private copies of at most limit bytes in total; the oldest
// leave first. The memo is safe for concurrent use.
type loopCurrentOwnerIRFuncWireMemoV1 struct {
	limit int

	mu     sync.Mutex
	kept   map[[sha256.Size]byte]loopCurrentOwnerIRFuncWireEntryV1
	oldest [][sha256.Size]byte // keys of kept, oldest first
	size   int                 // bytes of all kept wires
	full   int                 // full checks run
}

// A loopCurrentOwnerIRFuncWireEntryV1 never changes after it is kept.
type loopCurrentOwnerIRFuncWireEntryV1 struct {
	wire []byte
	name string
}

func newLoopCurrentOwnerIRFuncWireMemoV1(limit int) *loopCurrentOwnerIRFuncWireMemoV1 {
	return &loopCurrentOwnerIRFuncWireMemoV1{
		limit: limit,
		kept:  make(map[[sha256.Size]byte]loopCurrentOwnerIRFuncWireEntryV1),
	}
}

// check reports what wire is; sum must be sha256.Sum256(wire). decoded says
// that wire strictly decodes into one ir.IRFunc, name is the name of that
// function, and canonical says that json.Marshal of the function gives wire
// back. A canonical wire is valid JSON, because json.Marshal wrote it.
func (m *loopCurrentOwnerIRFuncWireMemoV1) check(
	sum [sha256.Size]byte, wire []byte,
) (name string, decoded, canonical bool) {
	if name, ok := m.find(sum, wire); ok {
		return name, true, true
	}
	m.mu.Lock()
	m.full++
	m.mu.Unlock()
	var fn ir.IRFunc
	if err := strictjson.Decode(wire, &fn, strictjson.DefaultLimits()); err != nil {
		return "", false, false
	}
	canonicalWire, err := json.Marshal(fn)
	if err != nil || !bytes.Equal(canonicalWire, wire) {
		return fn.Name, true, false
	}
	// canonicalWire has the bytes of wire and belongs to no caller.
	m.keep(sum, canonicalWire, fn.Name)
	return fn.Name, true, true
}

func (m *loopCurrentOwnerIRFuncWireMemoV1) find(
	sum [sha256.Size]byte, wire []byte,
) (string, bool) {
	m.mu.Lock()
	entry, ok := m.kept[sum]
	m.mu.Unlock()
	if !ok || !bytes.Equal(entry.wire, wire) {
		return "", false
	}
	return entry.name, true
}

func (m *loopCurrentOwnerIRFuncWireMemoV1) keep(
	sum [sha256.Size]byte, wire []byte, name string,
) {
	if len(wire) > m.limit {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.kept[sum]; ok {
		return
	}
	for m.size+len(wire) > m.limit {
		first := m.oldest[0]
		m.oldest = m.oldest[1:]
		m.size -= len(m.kept[first].wire)
		delete(m.kept, first)
	}
	m.kept[sum] = loopCurrentOwnerIRFuncWireEntryV1{wire: wire, name: name}
	m.oldest = append(m.oldest, sum)
	m.size += len(wire)
}

// loopCurrentOwnerIRFuncWireSumDigestV1 is LoopCurrentOwnerIRFuncWireDigestV1
// for a caller that already holds sha256.Sum256(wire) as sum.
func loopCurrentOwnerIRFuncWireSumDigestV1(sum [sha256.Size]byte) string {
	return "loop-current-owner-ir-func:sha256:" + hex.EncodeToString(sum[:])
}
