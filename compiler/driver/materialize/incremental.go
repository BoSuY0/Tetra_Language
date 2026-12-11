package materialize

import (
	"context"
	"crypto/sha256"
	"fmt"

	"tetra_language/compiler"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/tsir"
)

type cachedObject struct {
	id  [sha256.Size]byte
	obj *tobj.Object
}

type Incremental struct {
	builder *Builder
	objects map[string]cachedObject
}

type Change struct{ Compiled, Reused int }

func (b *Builder) Incremental() (*Incremental, error) {
	if b.backend.Codegen == nil || b.opt.Render != "none" {
		return nil, fmt.Errorf("TSIR: watch requires a native object backend and --render=none")
	}
	return &Incremental{builder: b}, nil
}

// Update recompiles only changed function bodies and relinks. The previous
// output and object cache survive every failed update.
func (i *Incremental) Update(
	ctx context.Context, b *tsir.Bundle, output string,
) (Change, error) {
	if b == nil || b.Digest() == ([sha256.Size]byte{}) {
		return Change{}, fmt.Errorf("TSIR: verified bundle required")
	}
	p := b.Program()
	if err := i.builder.verifyTarget(p); err != nil {
		return Change{}, err
	}
	if len(p.Units) != 0 {
		return Change{}, fmt.Errorf("TSIR: incremental linking of library bindings is unavailable")
	}
	results := signatures(p)
	next := make(map[string]cachedObject, len(p.Functions))
	objects := make([]*tobj.Object, 0, len(p.Functions))
	var change Change
	for _, f := range p.Functions {
		if err := ctx.Err(); err != nil {
			return change, err
		}
		id := objectID(f, results)
		item := i.objects[f.Name]
		if item.obj != nil && item.id == id {
			change.Reused++
		} else {
			fn, err := toStack(f, results, i.builder.target.Triple)
			if err != nil {
				return change, err
			}
			if err := compiler.VerifyIRFunc(fn); err != nil {
				return change, err
			}
			obj, err := i.builder.backend.Codegen(i.builder.x64)([]ir.IRFunc{fn}, nil)
			if err != nil {
				return change, err
			}
			obj.Module = "__todex_fn." + f.Name
			item = cachedObject{id, obj}
			change.Compiled++
		}
		next[f.Name] = item
		objects = append(objects, tobj.CloneObject(item.obj))
	}
	err := i.builder.publish(ctx, p, output, func(path string) error {
		return i.builder.link(path, objects, p)
	})
	if err == nil {
		i.objects = next
	}
	return change, err
}

func objectID(f tsir.Function, results map[string][]tsir.Type) [sha256.Size]byte {
	id := tsir.FunctionDigest(f)
	h := sha256.New()
	h.Write(id[:])
	for _, block := range f.Blocks {
		for _, in := range block.Code {
			if in.Op == tsir.Call {
				for _, kind := range results[in.Name] {
					h.Write([]byte{byte(kind)})
				}
				h.Write([]byte{0})
			}
		}
	}
	var out [sha256.Size]byte
	h.Sum(out[:0])
	return out
}
