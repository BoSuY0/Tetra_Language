package model

import "sync/atomic"

// funcSigShareVariants bounds the signatures a share keeps per name. One build
// presents a registered function in at most two forms.
const funcSigShareVariants = 4

// funcSigShare carries values computed from a function signature from one build
// to the next, for a fixed set of names. It is meant for the functions the
// compiler registers itself: their signatures are the same in every build of a
// process, so without a share every build computes the same values again.
//
// A share keeps at most funcSigShareVariants signatures per name and nothing
// for a name outside its set, so its size has a fixed bound. Each kept signature
// is a private copy that never changes, and find returns a value only for a
// signature deeply equal to the kept one. For a pure function of the name and
// the signature the kept value is therefore the one a new computation returns,
// whatever the set of names holds.
//
// A share is safe for concurrent use, and a nil share keeps nothing.
type funcSigShare[V any] struct {
	slots map[string]*funcSigShareSlot[V]
}

// funcSigShareEntry pairs a value with a private copy of the signature it was
// computed from. An entry never changes after it is kept.
type funcSigShareEntry[V any] struct {
	sig   FuncSig
	value V
}

type funcSigShareSlot[V any] struct {
	kept atomic.Pointer[[]*funcSigShareEntry[V]]
}

func newFuncSigShare[V any](names []string) *funcSigShare[V] {
	share := &funcSigShare[V]{
		slots: make(map[string]*funcSigShareSlot[V], len(names)),
	}
	for _, name := range names {
		share.slots[name] = new(funcSigShareSlot[V])
	}
	return share
}

// newFuncSigShareEntry returns an entry for value with a private copy of sig,
// or nil when sig has no copy that is deeply equal to it. Only such a copy can
// stand in for sig in a later comparison.
func newFuncSigShareEntry[V any](sig FuncSig, value V) *funcSigShareEntry[V] {
	entry := &funcSigShareEntry[V]{value: value}
	var ok bool
	entry.sig, ok = functionContractDigestMemoCopy(sig)
	if !ok || !funcSigsDeepEqual(&entry.sig, &sig) {
		return nil
	}
	return entry
}

func (s *funcSigShare[V]) keptCount() int {
	if s == nil {
		return 0
	}
	total := 0
	for _, slot := range s.slots {
		if kept := slot.kept.Load(); kept != nil {
			total += len(*kept)
		}
	}
	return total
}

// slot returns the slot of name, or nil for a name outside the set.
func (s *funcSigShare[V]) slot(name string) *funcSigShareSlot[V] {
	if s == nil {
		return nil
	}
	return s.slots[name]
}

// find returns the kept entry whose signature is deeply equal to sig, or nil.
func (s *funcSigShareSlot[V]) find(sig *FuncSig) *funcSigShareEntry[V] {
	if s == nil {
		return nil
	}
	kept := s.kept.Load()
	if kept == nil {
		return nil
	}
	for _, entry := range *kept {
		if funcSigsDeepEqual(&entry.sig, sig) {
			return entry
		}
	}
	return nil
}

// offer keeps entry unless the slot is full. When another build changes the slot
// at the same moment the entry is dropped, and a later build offers it again.
func (s *funcSigShareSlot[V]) offer(entry *funcSigShareEntry[V]) {
	if s == nil || entry == nil {
		return
	}
	kept := s.kept.Load()
	var grown []*funcSigShareEntry[V]
	if kept != nil {
		if len(*kept) >= funcSigShareVariants {
			return
		}
		grown = make([]*funcSigShareEntry[V], len(*kept), len(*kept)+1)
		copy(grown, *kept)
	}
	grown = append(grown, entry)
	s.kept.CompareAndSwap(kept, &grown)
}
