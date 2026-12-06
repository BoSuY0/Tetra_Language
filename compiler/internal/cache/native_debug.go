package cache

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/compiler/internal/debuginfo"
	"tetra_language/compiler/internal/entryledger/capture"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/internal/strictjson"
)

// Store debug data separately from the authenticated TOBJ wire format. Type IDs
// retain shared types and permit a pointer to a recursive structure.
type debugSidecar struct {
	Object [sha256.Size]byte
	Types  []debugTypeNode
	Frames []debugFrameNode
}

type debugTypeNode struct {
	Type    debuginfo.Type
	Element int
	Fields  []int
}

type debugFrameNode struct {
	Frame     debuginfo.Function
	Return    int
	Variables []int
}

func debugBuildTag(buildTag string) bool {
	buildTag = strings.TrimPrefix(buildTag, "islands-debug+")
	return buildTag == "debug-info" || strings.HasPrefix(buildTag, "debug-info+")
}

func makeDebugSidecar(wire []byte, frames []debuginfo.Function) debugSidecar {
	data := debugSidecar{Object: sha256.Sum256(wire), Frames: make([]debugFrameNode, 0, len(frames))}
	ids := make(map[*debuginfo.Type]int)
	var describe func(*debuginfo.Type) int
	describe = func(t *debuginfo.Type) int {
		if t == nil || ids[t] != 0 {
			return ids[t]
		}
		id := len(data.Types) + 1
		ids[t] = id
		data.Types = append(data.Types, debugTypeNode{})
		node := debugTypeNode{Type: *t, Element: describe(t.Element), Fields: make([]int, len(t.Fields))}
		node.Type.Element = nil
		node.Type.Fields = append([]debuginfo.Field(nil), t.Fields...)
		for i, field := range t.Fields {
			node.Fields[i] = describe(field.Type)
			node.Type.Fields[i].Type = nil
		}
		data.Types[id-1] = node
		return id
	}
	for _, fn := range frames {
		node := debugFrameNode{Frame: fn}
		if fn.Source != nil {
			source := *fn.Source
			node.Return, source.Return = describe(source.Return), nil
			source.Variables = append([]debuginfo.Variable(nil), source.Variables...)
			for i := range source.Variables {
				v := &source.Variables[i]
				node.Variables = append(node.Variables, describe(v.Type))
				v.Type = nil
			}
			node.Frame.Source = &source
		}
		data.Frames = append(data.Frames, node)
	}
	return data
}

func loadDebugSidecar(path string, wire []byte, obj *tobj.Object) bool {
	path += ".debug.json"
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			capture.Lookup(path, err)
		} else {
			capture.Read(path, nil, err)
		}
		return false
	}
	defer file.Close()
	limits := strictjson.DefaultLimits()
	raw, err := io.ReadAll(io.LimitReader(file, int64(limits.MaxInputBytes)+1))
	capture.Read(path, raw, err)
	var data debugSidecar
	if err != nil || strictjson.Decode(raw, &data, limits) != nil ||
		data.Object != sha256.Sum256(wire) || len(data.Frames) == 0 {
		return false
	}
	valid := true
	resolve := func(id int) *debuginfo.Type {
		if id == 0 {
			return nil
		}
		if id < 0 || id > len(data.Types) {
			valid = false
			return nil
		}
		return &data.Types[id-1].Type
	}
	for i := range data.Types {
		node := &data.Types[i]
		if len(node.Fields) != len(node.Type.Fields) {
			return false
		}
		node.Type.Element = resolve(node.Element)
		for j, id := range node.Fields {
			node.Type.Fields[j].Type = resolve(id)
		}
	}
	frames := make([]debuginfo.Function, 0, len(data.Frames))
	for _, node := range data.Frames {
		fn := node.Frame
		if fn.Start < 0 || fn.Size <= 0 || fn.Start > len(obj.Code)-fn.Size {
			return false
		}
		if fn.Source != nil {
			if len(node.Variables) != len(fn.Source.Variables) {
				return false
			}
			fn.Source.Return = resolve(node.Return)
			for i, id := range node.Variables {
				fn.Source.Variables[i].Type = resolve(id)
			}
		}
		frames = append(frames, fn)
	}
	if valid {
		obj.DebugFunctions = frames
	}
	return valid
}

func storeDebugSidecar(path string, wire []byte, obj *tobj.Object) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.debug.json")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	writeErr := json.NewEncoder(file).Encode(makeDebugSidecar(wire, obj.DebugFunctions))
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp, path+".debug.json")
}
