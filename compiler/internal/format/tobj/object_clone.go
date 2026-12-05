package tobj

import (
	"bytes"
	"slices"
	"sync"
)

// CacheObject builds a fixed object once and returns an owned copy each time.
// Only use it with constructors whose inputs stay fixed for the process.
func CacheObject(build func() (*Object, error)) func() (*Object, error) {
	load := sync.OnceValues(build)
	return func() (*Object, error) {
		obj, err := load()
		return CloneObject(obj), err
	}
}

// CloneObject returns an exact copy of obj that shares no writable memory with
// it. A nil slice stays nil and an empty one stays empty, so the copy has the
// wire image of obj and is equal to it field by field.
//
// The copied slices have elements that hold no slice, map or pointer. The
// clone test walks the types and fails when a field needs a deeper copy.
func CloneObject(obj *Object) *Object {
	if obj == nil {
		return nil
	}
	clone := *obj
	if obj.RequirementProfile != nil {
		profile := *obj.RequirementProfile
		profile.Rows = slices.Clone(profile.Rows)
		clone.RequirementProfile = &profile
	}
	clone.Code = bytes.Clone(obj.Code)
	clone.RData = bytes.Clone(obj.RData)
	clone.Data = bytes.Clone(obj.Data)
	clone.Symbols = slices.Clone(obj.Symbols)
	clone.Relocs = slices.Clone(obj.Relocs)
	clone.NativeLayout = slices.Clone(obj.NativeLayout)
	return &clone
}
