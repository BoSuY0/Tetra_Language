package memrt

import (
	"sync/atomic"

	"tetra_language/compiler/internal/format/tobj"
)

// linuxX64DomainMoveCandidateV2 is the candidate object every full-provider
// build of this process starts from. It never changes after it is kept.
var linuxX64DomainMoveCandidateV2 atomic.Pointer[tobj.Object]

// sharedLinuxX64DomainMoveCandidateObject returns the object
// buildLinuxX64DomainMoveCandidateObject builds, as a copy the caller owns.
//
// The constructor takes no input and reads only code and tables fixed for the
// process, so every build gives the same object; the share test holds it to
// that. The first object built is kept as a private copy and later callers get
// copies of it. A failed build is not kept, so it is repeated in full and the
// caller gets the constructor's own error. Safe for concurrent use: two first
// callers both build, and one copy stays.
func sharedLinuxX64DomainMoveCandidateObject() (*tobj.Object, error) {
	if kept := linuxX64DomainMoveCandidateV2.Load(); kept != nil {
		return tobj.CloneObject(kept), nil
	}
	object, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		return nil, err
	}
	linuxX64DomainMoveCandidateV2.CompareAndSwap(nil, tobj.CloneObject(object))
	return object, nil
}
