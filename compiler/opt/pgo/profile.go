// Package pgo maps native execution counters to checked compiler input.
package pgo

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"tetra_language/compiler/ir/model"
)

const (
	magic       = "TETRAPG1"
	HeaderBytes = len(magic) + sha256.Size
	maxCounters = 65536
	minSamples  = 32
	HitSymbol   = "__tetra_pgo_hit"
	FlushSymbol = "__tetra_pgo_flush"
)

type Plan struct {
	digest    [sha256.Size]byte
	main      string
	slots     int
	functions map[string]function
}

type function struct {
	entry    int
	branches map[int]int
	body     *ir.IRFunc
}

// Profile is either an instrumentation plan or immutable input to code generation.
type Profile struct {
	plan   *Plan
	path   string
	counts []uint64
}

func BuildPlan(prog *ir.IRProgram, target, compiler, optimization string) (*Plan, error) {
	ordered := append([]ir.IRFunc(nil), prog.Funcs...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	digest := sha256.New()
	enc := json.NewEncoder(digest)
	plan := &Plan{main: prog.MainName, functions: make(map[string]function, len(ordered))}
	if err := enc.Encode([]string{magic, target, compiler, optimization, plan.main}); err != nil {
		return nil, err
	}
	for i := range ordered {
		fn := &ordered[i]
		if err := enc.Encode(fn); err != nil {
			return nil, fmt.Errorf("PGO: encode function %q: %w", fn.Name, err)
		}
		if fn.Driver.Naked || fn.Driver.Interrupt || fn.CExportTarget != "" ||
			fn.Name == plan.main && fn.ReturnSlots > 1 {
			continue
		}
		row := function{entry: plan.slots, body: fn}
		plan.slots++
		for i, in := range fn.Instrs {
			if in.Kind != ir.IRJmpIfZero {
				continue
			}
			if row.branches == nil {
				row.branches = make(map[int]int)
			}
			row.branches[i] = plan.slots
			plan.slots += 2 // nonzero fallthrough, then zero target
		}
		if plan.slots > maxCounters {
			return nil, fmt.Errorf("PGO: program needs more than %d counters", maxCounters)
		}
		plan.functions[fn.Name] = row
	}
	if _, ok := plan.functions[plan.main]; !ok {
		return nil, fmt.Errorf("PGO: no instrumentable main function")
	}
	copy(plan.digest[:], digest.Sum(nil))
	return plan, nil
}

func (p *Plan) Generate(path string) *Profile { return &Profile{plan: p, path: path} }

func (p *Plan) Size() int { return HeaderBytes + p.slots*8 }

func (p *Plan) Read(r io.Reader) (*Profile, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(p.Size()+1)))
	if err != nil {
		return nil, fmt.Errorf("PGO: read profile: %w", err)
	}
	if len(data) < HeaderBytes || string(data[:len(magic)]) != magic {
		return nil, fmt.Errorf("PGO: invalid profile header")
	}
	if !bytes.Equal(data[len(magic):HeaderBytes], p.digest[:]) {
		return nil, fmt.Errorf("PGO: profile does not match the program, target or optimization level")
	}
	if len(data) != p.Size() {
		return nil, fmt.Errorf("PGO: wrong profile length: got %d, want %d", len(data), p.Size())
	}
	counts := make([]uint64, p.slots)
	for i := range counts {
		counts[i] = binary.LittleEndian.Uint64(data[HeaderBytes+i*8:])
	}
	if counts[p.functions[p.main].entry] == 0 {
		return nil, fmt.Errorf("PGO: profile has no main executions")
	}
	return &Profile{plan: p, counts: counts}, nil
}

func (p *Profile) Generating() bool { return p != nil && p.path != "" }
func (p *Profile) Guided() bool     { return p != nil && p.counts != nil }
func (p *Profile) Main() string     { return p.plan.main }
func (p *Profile) Path() string     { return p.path }
func (p *Profile) Count() int       { return p.plan.slots }

func (p *Profile) InitialData() []byte {
	data := make([]byte, p.plan.Size())
	copy(data, magic)
	copy(data[len(magic):HeaderBytes], p.plan.digest[:])
	return data
}

func (p *Profile) EntryIndex(name string) (int, bool) {
	fn, ok := p.plan.functions[name]
	return fn.entry, ok
}

func (p *Profile) BranchIndex(name string, source int) (int, bool) {
	i, ok := p.plan.functions[name].branches[source]
	return i, ok
}

func (p *Profile) EntryCount(name string) uint64 {
	if i, ok := p.EntryIndex(name); ok && p.Guided() {
		return p.counts[i]
	}
	return 0
}

func (p *Profile) BranchCounts(name string, source int) (fallthroughCount, takenCount uint64) {
	if i, ok := p.BranchIndex(name, source); ok && p.Guided() {
		return p.counts[i], p.counts[i+1]
	}
	return 0, 0
}

func (p *Profile) PreferTaken(name string, source int) bool {
	untaken, taken := p.BranchCounts(name, source)
	return taken >= minSamples && taken/3 >= untaken
}

func (p *Profile) HotCallee(caller, callee string) bool {
	hits, calls := p.EntryCount(callee), p.EntryCount(caller)
	return calls != 0 && hits >= minSamples && hits >= calls/4
}

// ResolveHot reads the compiler's already checked body, never code from the
// profile file. It makes hot callees available across module boundaries.
func (p *Profile) ResolveHot(caller, callee string) (ir.IRFunc, bool) {
	if !p.HotCallee(caller, callee) {
		return ir.IRFunc{}, false
	}
	return *p.plan.functions[callee].body, true
}
