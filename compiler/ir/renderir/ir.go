// Package renderir defines the shared contract for programmable render kernels.
package renderir

type Stage string

const (
	Vertex   Stage = "vertex"
	Fragment Stage = "fragment"
	Compute  Stage = "compute"
)

type Type string

const (
	Void      Type = ""
	Bool      Type = "bool"
	F32       Type = "f32"
	I32       Type = "i32"
	U32       Type = "u32"
	Vec2      Type = "vec2"
	Vec3      Type = "vec3"
	Vec4      Type = "vec4"
	UVec3     Type = "vec3<u32>"
	Mat4      Type = "mat4"
	Texture2D Type = "texture2d"
	Sampler   Type = "sampler"
)

func (t Type) Lanes() int {
	switch t {
	case Bool, F32, I32, U32:
		return 1
	case Vec2:
		return 2
	case Vec3, UVec3:
		return 3
	case Vec4:
		return 4
	case Mat4:
		return 16
	default:
		return 0
	}
}

func (t Type) Element() Type {
	switch t {
	case Vec2, Vec3, Vec4:
		return F32
	case UVec3:
		return U32
	case Mat4:
		return Vec4
	default:
		return t
	}
}

func (t Type) IsFloat() bool { return t.Element() == F32 }
func (t Type) IsInt() bool   { return t.Element() == I32 || t.Element() == U32 }

// Layout returns byte alignment and size for a value in a buffer or push block.
// A matrix has four columns in column-major order. A zero alignment is invalid.
func (t Type) Layout() (align, size uint32) {
	switch t {
	case F32, I32, U32:
		return 4, 4
	case Vec2:
		return 8, 8
	case Vec3, UVec3:
		return 16, 12
	case Vec4:
		return 16, 16
	case Mat4:
		return 16, 64
	default:
		return 0, 0
	}
}

func (t Type) Stride() uint32 {
	align, size := t.Layout()
	return Align(size, align)
}

func Align(offset, align uint32) uint32 {
	return (offset + align - 1) &^ (align - 1)
}

type PixelFormat string

const (
	RGBA8Unorm PixelFormat = "rgba8unorm"
	RGBA16F    PixelFormat = "rgba16f"
	RGBA32F    PixelFormat = "rgba32f"
)

func (f PixelFormat) Valid() bool { return f == RGBA8Unorm || f == RGBA16F || f == RGBA32F }

// TargetCaps is consumed by semantic checking. No capability checks survive in the IR.
type TargetCaps struct {
	HasGPU, HasCompute, HasSIMD bool
	PixelFormat                 PixelFormat
	MemoryLimit                 uint32 // Bytes; zero means that no limit is advertised.
}

type Module struct {
	Kernels []Kernel
	Passes  []PassSignature `json:",omitempty"`
}

// PassSignature links entry points. The host supplies attachments and schedules passes.
type PassSignature struct {
	Name     string
	Vertex   string      `json:",omitempty"`
	Fragment string      `json:",omitempty"`
	Compute  string      `json:",omitempty"`
	Color    PixelFormat `json:",omitempty"`
}

type Kernel struct {
	Name          string
	Stage         Stage
	Inputs        []Input        `json:",omitempty"`
	Outputs       []Type         `json:",omitempty"`
	Bindings      []Binding      `json:",omitempty"`
	PushConstants []PushConstant `json:",omitempty"`
	WorkgroupSize [3]uint32      `json:",omitzero"`
	Body          Block
}

type Builtin string

const (
	FragCoord     Builtin = "frag_coord"
	VertexIndex   Builtin = "vertex_index"
	InstanceIndex Builtin = "instance_index"
	GlobalID      Builtin = "global_id"
)

type Input struct {
	Name     string
	Type     Type
	Location uint32  `json:",omitempty"`
	Builtin  Builtin `json:",omitempty"`
}

type BindingKind string

const (
	Uniform BindingKind = "uniform"
	Storage BindingKind = "storage"
	Texture BindingKind = "texture"
	Filter  BindingKind = "sampler"
)

type BindingKey struct{ Set, Slot uint32 }

type Binding struct {
	Name string
	Kind BindingKind
	Type Type
	BindingKey
}

type PushConstant struct {
	Name   string
	Type   Type
	Offset uint32
}

// Value identifies a definition. Zero is reserved for instructions without a result.
type Value uint32

type Block struct {
	Instructions []Instruction `json:",omitempty"`
	Return       *Return       `json:",omitempty"`
}

type Return struct {
	Values []Value `json:",omitempty"`
}

// Instruction operands refer to earlier definitions in this block or an enclosing block.
// Imm holds literal bits, an input/binding/push index, or a composite component index.
type Instruction struct {
	Op        Op
	ID        Value      `json:",omitempty"`
	Type      Type       `json:",omitempty"`
	Args      []Value    `json:",omitempty"`
	Imm       uint32     `json:",omitempty"`
	Selection *Selection `json:",omitempty"`
}

type Selection struct {
	Then, Else Block
}

// Materializer accepts a kernel and validates it before producing target code.
type Materializer interface {
	Materialize(Kernel) ([]byte, error)
}
