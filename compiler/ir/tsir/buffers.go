package tsir

import "fmt"

// MaxBufferBytes bounds the size of one portable allocation on every target.
const MaxBufferBytes = 16 << 20

func (t Type) IsBuffer() bool { return t >= OwnedBytes && t <= MutableWords }
func (t Type) IsOwner() bool  { return t >= OwnedBytes && t <= OwnedWords }
func (t Type) IsMutable() bool {
	return t.IsOwner() || t >= MutableBytes && t <= MutableWords
}

func (t Type) ElementBytes() int {
	if !t.IsBuffer() {
		return 0
	}
	return 1 << ((t - OwnedBytes) % 3)
}

// Borrowing never makes a read-only buffer writable or changes its element size.
func (t Type) CanBorrow(want Type) bool {
	return t.IsBuffer() && want.IsBuffer() && !want.IsOwner() &&
		t.ElementBytes() == want.ElementBytes() && (!want.IsMutable() || t.IsMutable())
}

func (t Type) ReadOnly() Type { return ReadBytes + (t-OwnedBytes)%3 }

func bufferInstruction(f Function, in Instr, values []Type) (Type, []Type, error) {
	if f.Uses&Mem == 0 || len(in.Args) == 0 ||
		in.Args[0] == 0 || uint64(in.Args[0]) > uint64(len(values)) {
		return Void, nil, fmt.Errorf("buffer operation requires uses mem and a buffer operand")
	}
	kind := values[in.Args[0]-1]
	if !kind.IsBuffer() {
		return Void, nil, fmt.Errorf("expected a bounded buffer")
	}
	switch in.Op {
	case ReadBuffer:
		return I32, []Type{kind, I32, I32}, nil
	case WindowBuffer:
		return kind.ReadOnly(), []Type{kind, I32, I32, I32}, nil
	case WriteBuffer:
		if !kind.IsMutable() {
			return Void, nil, fmt.Errorf("cannot write a read-only buffer")
		}
		return Void, []Type{kind, I32, I32, I32}, nil
	case DropBuffer:
		if !kind.IsOwner() || f.Uses&Alloc == 0 {
			return Void, nil, fmt.Errorf("release requires uses alloc and an owned buffer")
		}
		return Void, []Type{kind}, nil
	}
	return Void, nil, fmt.Errorf("unknown buffer operation")
}

// bufferScope tracks ownership in allocation order. A reference has an owner
// in one block at a time. Mutably borrowed references remain exclusive at edges.
type bufferScope struct {
	owners []Ref
	dead   map[Ref]bool
	roots  map[Ref]Ref // A read view can refer to a live owner or exclusive borrow.
}

func (s *bufferScope) root(ref Ref) Ref {
	if root := s.roots[ref]; root != 0 {
		return root
	}
	return ref
}

func (s *bufferScope) live(ref Ref) bool { return !s.dead[s.root(ref)] }

func (s *bufferScope) view(ref, from Ref, kind Type) {
	root := s.root(from)
	if root == from && !kind.IsMutable() {
		return
	}
	if s.roots == nil {
		s.roots = make(map[Ref]Ref)
	}
	s.roots[ref] = root
}

func (s *bufferScope) add(lanes []Type, offset int) {
	for i, kind := range lanes {
		if kind.IsOwner() {
			s.owners = append(s.owners, Ref(offset+i+1))
		}
	}
}

func (s *bufferScope) drop(ref Ref) error {
	if len(s.owners) == 0 || s.owners[len(s.owners)-1] != ref {
		return fmt.Errorf("release must consume the newest live owner")
	}
	s.owners = s.owners[:len(s.owners)-1]
	if s.dead == nil {
		s.dead = make(map[Ref]bool)
	}
	s.dead[ref] = true
	return nil
}

func (s *bufferScope) transfer(refs []Ref, types []Type) bool {
	var owners int
	var mutable map[Ref]bool
	for _, r := range refs {
		// The caller checks the reference bounds before checking the transfer.
		kind := types[r-1]
		if kind.IsMutable() {
			if mutable == nil {
				mutable = make(map[Ref]bool)
			}
			if mutable[r] {
				return false
			}
			mutable[r] = true
		}
		if kind.IsOwner() {
			if owners >= len(s.owners) || s.owners[owners] != r {
				return false
			}
			owners++
		}
	}
	return owners == len(s.owners)
}

func (s *bufferScope) edgeRoots(refs []Ref, types []Type) map[Ref]Ref {
	if len(s.roots) == 0 {
		return nil
	}
	// An owner must cross the edge with all its surviving views. An
	// exclusive borrow can leave scope; without it, only reads remain.
	pos := make(map[Ref]Ref)
	for i, ref := range refs {
		if types[ref-1].IsMutable() {
			pos[ref] = Ref(i + 1)
		}
	}
	var roots map[Ref]Ref
	for i, ref := range refs {
		if root := pos[s.roots[ref]]; root != 0 {
			if roots == nil {
				roots = make(map[Ref]Ref)
			}
			roots[Ref(i+1)] = root
		}
	}
	return roots
}

func (s *bufferScope) call(args []Ref, got, want []Type) error {
	if len(args) != len(want) {
		return fmt.Errorf("wrong call arity")
	}
	uses := make(map[Ref]bool)
	var consumed []Ref
	for i, r := range args {
		if r == 0 || uint64(r) > uint64(len(got)) || !s.live(r) {
			return fmt.Errorf("unavailable call operand")
		}
		actual, formal := got[r-1], want[i]
		if actual != formal && !actual.CanBorrow(formal) {
			return fmt.Errorf("call operand %d has the wrong type", i)
		}
		if actual.IsBuffer() {
			root := s.root(r)
			if exclusive, ok := uses[root]; ok && (exclusive || formal.IsMutable()) {
				return fmt.Errorf("aliased mutable buffer in call")
			}
			uses[root] = formal.IsMutable()
		}
		if formal.IsOwner() {
			consumed = append(consumed, r)
		}
	}
	for i := len(consumed) - 1; i >= 0; i-- {
		if err := s.drop(consumed[i]); err != nil {
			return err
		}
	}
	return nil
}
