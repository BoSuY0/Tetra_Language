package model

import (
	"reflect"
	"sync"
	"unsafe"
)

// FunctionContractDigestMemo answers FunctionContractDigest and skips the
// computation for a signature it has already digested under the same name.
//
// A fixed-point loop asks for the digest of every function before and after each
// round only to learn whether the round changed anything. Most signatures do not
// change between two requests, and the functions the compiler registers itself
// never change at all, so almost every request repeats the previous one.
//
// FunctionContractDigest is a pure function of the name and the signature. The
// memo keeps one private copy of the last signature it digested per name and
// answers from memory only when the requested signature is deeply equal to that
// copy. Every other request is computed, so each result and each error is the one
// FunctionContractDigest returns.
//
// A memo belongs to one build and is not safe for concurrent use. The zero value
// is ready to use, and a nil memo computes every request.
type FunctionContractDigestMemo struct {
	entries  map[string]*funcSigShareEntry[string]
	share    *FunctionContractDigestShare
	computed int
}

func NewFunctionContractDigestMemo() *FunctionContractDigestMemo {
	return NewFunctionContractDigestMemoSharing(nil)
}

// NewFunctionContractDigestMemoSharing returns a memo that also reads and feeds
// share. A nil share gives the memo of NewFunctionContractDigestMemo.
func NewFunctionContractDigestMemoSharing(
	share *FunctionContractDigestShare,
) *FunctionContractDigestMemo {
	return &FunctionContractDigestMemo{
		entries: make(map[string]*funcSigShareEntry[string]),
		share:   share,
	}
}

// Digest returns FunctionContractDigest(name, sig). The caller keeps sig and may
// change it afterwards.
func (m *FunctionContractDigestMemo) Digest(name string, sig FuncSig) (string, error) {
	if m == nil {
		return FunctionContractDigest(name, sig)
	}
	if entry := m.entries[name]; entry != nil && funcSigsDeepEqual(&entry.sig, &sig) {
		return entry.value, nil
	}
	shared := m.share.slot(name)
	if entry := shared.find(&sig); entry != nil {
		m.keep(name, entry)
		return entry.value, nil
	}
	m.computed++
	digest, err := FunctionContractDigest(name, sig)
	if err != nil {
		return "", err
	}
	// A signature without a private copy is computed every time.
	if entry := newFuncSigShareEntry(sig, digest); entry != nil {
		m.keep(name, entry)
		shared.offer(entry)
	}
	return digest, nil
}

func (m *FunctionContractDigestMemo) keep(name string, entry *funcSigShareEntry[string]) {
	if m.entries == nil {
		m.entries = make(map[string]*funcSigShareEntry[string])
	}
	m.entries[name] = entry
}

// FunctionContractDigestShare carries contract digests from one build to the
// next for a fixed set of names; funcSigShare states what it keeps and why its
// answers are the ones FunctionContractDigest returns. It is safe for concurrent
// use, and a nil share keeps nothing.
type FunctionContractDigestShare struct {
	kept *funcSigShare[string]
}

// NewFunctionContractDigestShare returns an empty share for names.
func NewFunctionContractDigestShare(names []string) *FunctionContractDigestShare {
	return &FunctionContractDigestShare{kept: newFuncSigShare[string](names)}
}

// Kept returns how many signatures the share holds.
func (s *FunctionContractDigestShare) Kept() int {
	if s == nil {
		return 0
	}
	return s.kept.keptCount()
}

func (s *FunctionContractDigestShare) slot(name string) *funcSigShareSlot[string] {
	if s == nil {
		return nil
	}
	return s.kept.slot(name)
}

// funcSigsDeepEqual reports reflect.DeepEqual(*kept, *sig). kept is a copy a
// memo made, so it holds no cycle and the comparison ends.
func funcSigsDeepEqual(kept, sig *FuncSig) bool {
	if program := funcSigDeepEqualProgram(); program != nil {
		return program.equal(unsafe.Pointer(kept), unsafe.Pointer(sig))
	}
	return reflect.DeepEqual(*kept, *sig)
}

var funcSigDeepEqualProgram = sync.OnceValue(func() *deepEqualProgram {
	return compileDeepEqualProgram(reflect.TypeFor[FuncSig]())
})

// functionContractDigestMemoCopy returns a copy of sig that shares no slice, map
// or pointer with it, so no later change to sig can reach the copy. CloneFuncSig
// cannot serve here: it shares the type of a closure capture and two maps with
// its argument, and it turns an empty slice into nil. The copy walks the value
// itself, so a field added to FuncSig later is covered. It reports false for a
// value it cannot copy.
func functionContractDigestMemoCopy(sig FuncSig) (FuncSig, bool) {
	var out FuncSig
	ok := copySharingNoStorage(
		reflect.ValueOf(&out).Elem(),
		reflect.ValueOf(&sig).Elem(),
		0,
	)
	return out, ok
}

// copySharingNoStorage copies src into dst, which holds the zero value of the
// same type. It reports false when it meets a value it cannot copy in full: an
// unexported field, an interface, a function, a channel or a chain of references
// longer than any signature has.
func copySharingNoStorage(dst, src reflect.Value, depth int) bool {
	if depth > 64 || !dst.CanSet() {
		return false
	}
	switch src.Kind() {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		dst.Set(src)
		return true
	case reflect.Pointer:
		if src.IsNil() {
			return true
		}
		dst.Set(reflect.New(src.Type().Elem()))
		return copySharingNoStorage(dst.Elem(), src.Elem(), depth+1)
	case reflect.Struct:
		for i := 0; i < src.NumField(); i++ {
			if !copySharingNoStorage(dst.Field(i), src.Field(i), depth+1) {
				return false
			}
		}
		return true
	case reflect.Array:
		for i := 0; i < src.Len(); i++ {
			if !copySharingNoStorage(dst.Index(i), src.Index(i), depth+1) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if src.IsNil() {
			return true
		}
		dst.Set(reflect.MakeSlice(src.Type(), src.Len(), src.Len()))
		for i := 0; i < src.Len(); i++ {
			if !copySharingNoStorage(dst.Index(i), src.Index(i), depth+1) {
				return false
			}
		}
		return true
	case reflect.Map:
		if src.IsNil() {
			return true
		}
		dst.Set(reflect.MakeMapWithSize(src.Type(), src.Len()))
		entries := src.MapRange()
		for entries.Next() {
			key := reflect.New(src.Type().Key()).Elem()
			value := reflect.New(src.Type().Elem()).Elem()
			if !copySharingNoStorage(key, entries.Key(), depth+1) ||
				!copySharingNoStorage(value, entries.Value(), depth+1) {
				return false
			}
			dst.SetMapIndex(key, value)
		}
		return true
	}
	return false
}
