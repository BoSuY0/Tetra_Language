// Package debuginfo carries source and frame descriptions to native format writers.
package debuginfo

type Position struct {
	File   string
	Line   int
	Column int
}

type Encoding uint8

const (
	Opaque Encoding = iota
	Signed
	Unsigned
	Boolean
	Float
	Pointer
	Record
	Array
)

// Type describes the source value as it is laid out in the private ABI's
// logical slots. A raw allocation or a C parameter can have a different layout.
type Type struct {
	Name     string
	Encoding Encoding
	Bytes    int
	Element  *Type
	Count    int
	Fields   []Field
}

type Field struct {
	Name   string
	Type   *Type
	Offset int
}

type Variable struct {
	Name      string
	Type      *Type
	Slot      int
	Slots     int
	At        Position
	Parameter bool
}

// Source describes the checked names and frame slots. Treat it as immutable
// after lowering.
type Source struct {
	Name      string
	At        Position
	Return    *Type
	Variables []Variable
}

type Line struct {
	PC int
	At Position
}

type Save struct {
	PC       int
	Register uint8
	// Offset is in bytes relative to the canonical frame address.
	Offset int
}

type Epilogue struct {
	LeaveEnd  int
	ReturnEnd int
}

// Function addresses are relative to the object's text until linking. The
// line and frame event offsets are relative to the function.
type Function struct {
	Name                      string
	Start, Size               int
	Source                    *Source
	Lines                     []Line
	PushFrameEnd, SetFrameEnd int
	Saves                     []Save
	Epilogues                 []Epilogue
}

func (f Function) Clone() Function {
	f.Lines = clone(f.Lines)
	f.Saves = clone(f.Saves)
	f.Epilogues = clone(f.Epilogues)
	if f.Source != nil {
		source := *f.Source
		types := make(map[*Type]*Type)
		source.Return = cloneType(source.Return, types)
		source.Variables = clone(source.Variables)
		for i := range source.Variables {
			source.Variables[i].Type = cloneType(source.Variables[i].Type, types)
		}
		f.Source = &source
	}
	return f
}

func cloneType(t *Type, seen map[*Type]*Type) *Type {
	if t == nil {
		return nil
	}
	if copy := seen[t]; copy != nil {
		return copy
	}
	copy := *t
	seen[t] = &copy
	copy.Element = cloneType(t.Element, seen)
	copy.Fields = clone(t.Fields)
	for i := range copy.Fields {
		copy.Fields[i].Type = cloneType(copy.Fields[i].Type, seen)
	}
	return &copy
}

func clone[T any](s []T) []T {
	if s == nil {
		return nil
	}
	return append(make([]T, 0, len(s)), s...)
}
