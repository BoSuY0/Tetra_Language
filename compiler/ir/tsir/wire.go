package tsir

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"

	"tetra_language/compiler/ir/scalar"
)

const magic = "TETRATDX\x01"

const (
	maxWireNodes   = 250000
	maxRenderItems = 4096
	maxRenderDepth = 32
)

type Bundle struct {
	payload []byte
	signer  [ed25519.PublicKeySize]byte
	digest  [sha256.Size]byte
}

func (b *Bundle) Digest() [sha256.Size]byte { return b.digest }

// Signer is a SHA-256 fingerprint of the Ed25519 public key.
func (b *Bundle) Signer() [sha256.Size]byte { return sha256.Sum256(b.signer[:]) }

// Program returns an independent copy of the verified payload.
func (b *Bundle) Program() Program {
	d := decoder{buf: b.payload, budget: maxWireNodes}
	return d.program()
}

func Sign(p Program, key ed25519.PrivateKey) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("TSIR: invalid Ed25519 private key length")
	}
	if err := Verify(p); err != nil {
		return nil, err
	}
	e := encoder{buf: append([]byte(magic), key.Public().(ed25519.PublicKey)...)}
	e.program(p)
	if e.err != nil {
		return nil, e.err
	}
	if len(e.buf) > MaxBundleSize-ed25519.SignatureSize {
		return nil, fmt.Errorf("TSIR: bundle exceeds size limit")
	}
	d := decoder{buf: e.buf[len(magic)+ed25519.PublicKeySize:], budget: maxWireNodes}
	d.program()
	if d.err != nil {
		return nil, d.err
	}
	sig := ed25519.Sign(key, e.buf)
	return append(e.buf, sig...), nil
}

// Open verifies the signature before decoding and checks all executable
// semantics before returning a bundle. The public key is not a trust decision.
func Open(src io.Reader) (*Bundle, error) {
	raw, err := io.ReadAll(io.LimitReader(src, MaxBundleSize+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxBundleSize {
		return nil, fmt.Errorf("TSIR: bundle exceeds size limit")
	}
	const header = len(magic) + ed25519.PublicKeySize
	if len(raw) <= header+ed25519.SignatureSize || string(raw[:len(magic)]) != magic {
		return nil, fmt.Errorf("TSIR: invalid Todex header or version")
	}
	signer := raw[len(magic):header]
	message := raw[:len(raw)-ed25519.SignatureSize]
	if !ed25519.Verify(signer, message, raw[len(message):]) {
		return nil, fmt.Errorf("TSIR: invalid Ed25519 signature")
	}
	b := &Bundle{payload: message[header:], digest: sha256.Sum256(raw)}
	copy(b.signer[:], signer)
	d := decoder{buf: b.payload, budget: maxWireNodes}
	p := d.program()
	if d.err != nil {
		return nil, d.err
	}
	if len(d.buf) != 0 {
		return nil, fmt.Errorf("TSIR: trailing payload bytes")
	}
	if err := Verify(p); err != nil {
		return nil, err
	}
	return b, nil
}

type encoder struct {
	buf []byte
	err error
}

func (e *encoder) put(n uint32) {
	e.putWide(uint64(n))
}

func (e *encoder) putWide(n uint64) {
	if e.err == nil {
		e.buf = binary.AppendUvarint(e.buf, n)
	}
}

func (e *encoder) text(s string) {
	if len(s) > MaxBundleSize-len(e.buf) {
		e.err = fmt.Errorf("TSIR: bundle exceeds size limit")
		return
	}
	e.put(uint32(len(s)))
	if e.err == nil {
		e.buf = append(e.buf, s...)
	}
}

func (e *encoder) present(b bool) {
	var n uint32
	if b {
		n = 1
	}
	e.put(n)
}

func putList[T any](e *encoder, rows []T, put func(T)) {
	e.put(uint32(len(rows)))
	for _, row := range rows {
		if e.err != nil {
			return
		}
		put(row)
	}
}

func (e *encoder) types(t []Type) {
	putList(e, t, func(t Type) { e.put(uint32(t)) })
}

func (e *encoder) refs(rs []Ref) {
	putList(e, rs, func(r Ref) { e.put(uint32(r)) })
}

func (e *encoder) program(p Program) {
	e.text(p.Main)
	e.put(uint32(p.Allow))
	putList(e, p.Functions, e.function)
	putList(e, p.Memory, func(f MemoryFact) {
		e.put(f.Function)
		e.put(f.Block)
		e.put(f.Instruction)
		e.put(f.Bytes)
	})
	e.present(p.TargetCaps.HasGPU)
	e.present(p.TargetCaps.HasCompute)
	e.present(p.TargetCaps.HasSIMD)
	e.text(string(p.TargetCaps.PixelFormat))
	e.put(p.TargetCaps.MemoryLimit)
	e.render(p.Render)
	if p.Allow&(SurfaceLibrary|ServiceLibrary) != 0 {
		e.text(p.LibraryDigest)
		putList(e, p.Units, e.unit)
	}
}

func (e *encoder) function(f Function) {
	e.text(f.Name)
	e.types(f.Params)
	e.put(uint32(f.Result))
	if f.Result == Multiple {
		e.types(f.Results)
	}
	e.put(uint32(f.Uses))
	e.present(f.Generic != nil)
	if f.Generic != nil {
		e.text(f.Generic.Template)
		e.types(f.Generic.Arguments)
	}
	putList(e, f.Blocks, e.block)
}

func (e *encoder) block(b Block) {
	e.types(b.Params)
	putList(e, b.Code, func(i Instr) {
		e.put(uint32(i.Op))
		switch i.Op {
		case Const:
			e.put(uint32(i.Int<<1) ^ uint32(i.Int>>31))
		case ConstUnsigned, ConstWide:
			e.putWide(i.Bits)
		case Scalar:
			e.put(uint32(i.Numeric.Op))
			e.put(uint32(i.Numeric.Kind))
			e.put(uint32(i.Numeric.Aux))
		case NewBuffer:
			e.put(uint32(i.Buffer))
		case Call:
			e.text(i.Name)
		case Write, LiteralBuffer:
			e.text(i.Text)
		}
		e.refs(i.Args)
	})
	e.put(uint32(b.End.Kind))
	if b.End.Kind == ReturnMany {
		e.refs(b.End.Values)
		return
	}
	e.put(uint32(b.End.Value))
	if b.End.Kind != Return {
		e.edge(b.End.Next)
	}
	if b.End.Kind == Branch {
		e.edge(b.End.Zero)
	}
}

func (e *encoder) edge(edge Edge) {
	e.put(edge.Block)
	e.refs(edge.Args)
}

type decoder struct {
	buf    []byte
	err    error
	budget int
}

func (d *decoder) fail(reason string) {
	if d.err == nil {
		d.err = fmt.Errorf("TSIR: %s", reason)
	}
}

func (d *decoder) get() uint32 {
	n := d.wide()
	if n > 1<<32-1 {
		d.fail("invalid or non-canonical integer")
		return 0
	}
	return uint32(n)
}

func (d *decoder) wide() uint64 {
	if d.err != nil {
		return 0
	}
	n, width := binary.Uvarint(d.buf)
	if width <= 0 || width > 1 && d.buf[width-1] == 0 {
		d.fail("invalid or non-canonical integer")
		return 0
	}
	d.buf = d.buf[width:]
	return n
}

func (d *decoder) narrow() uint8 {
	n := d.get()
	if n > 255 {
		d.fail("integer does not fit in one byte")
	}
	return uint8(n)
}

func (d *decoder) text(max uint32) string {
	size := d.get()
	if size > max || uint64(size) > uint64(len(d.buf)) {
		d.fail("invalid string length")
		return ""
	}
	s := string(d.buf[:size])
	d.buf = d.buf[size:]
	return s
}

func (d *decoder) present() bool {
	n := d.get()
	if n > 1 {
		d.fail("invalid boolean")
	}
	return n == 1
}

func getList[T any](d *decoder, max uint32, get func() T) []T {
	count := d.get()
	if count > max || uint64(count) > uint64(len(d.buf)) || int(count) > d.budget {
		d.fail("invalid list length")
		return nil
	}
	d.budget -= int(count)
	if count == 0 {
		return nil
	}
	rows := make([]T, 0, count)
	for range count {
		if d.err != nil {
			break
		}
		rows = append(rows, get())
	}
	return rows
}

func (d *decoder) types(max uint32) []Type {
	return getList(d, max, func() Type { return Type(d.narrow()) })
}

func (d *decoder) refs(max uint32) []Ref {
	return getList(d, max, func() Ref { return Ref(d.get()) })
}

func (d *decoder) program() Program {
	p := Program{
		Main:      d.text(512),
		Allow:     Effects(d.narrow()),
		Functions: getList(d, MaxFunctions, d.function),
		Memory: getList(d, maxWireNodes, func() MemoryFact {
			return MemoryFact{d.get(), d.get(), d.get(), d.get()}
		}),
	}
	p.TargetCaps.HasGPU = d.present()
	p.TargetCaps.HasCompute = d.present()
	p.TargetCaps.HasSIMD = d.present()
	p.TargetCaps.PixelFormat = pixelFormat(d.text(32))
	p.TargetCaps.MemoryLimit = d.get()
	p.Render = d.render()
	if p.Allow&(SurfaceLibrary|ServiceLibrary) != 0 {
		p.LibraryDigest = d.text(64)
		p.Units = getList(d, maxUnits, d.unit)
	}
	return p
}

func (d *decoder) function() Function {
	f := Function{
		Name: d.text(512), Params: d.types(MaxParams), Result: Type(d.narrow()),
	}
	if f.Result == Multiple {
		f.Results = d.types(MaxParams)
	}
	f.Uses = Effects(d.narrow())
	if d.present() {
		f.Generic = &Instance{Template: d.text(512), Arguments: d.types(16)}
	}
	f.Blocks = getList(d, MaxBlocks, d.block)
	return f
}

func (d *decoder) block() Block {
	b := Block{Params: d.types(MaxParams)}
	b.Code = getList(d, MaxBody, func() Instr {
		in := Instr{Op: Op(d.narrow())}
		switch in.Op {
		case Const:
			n := d.get()
			in.Int = int32(n>>1) ^ -int32(n&1)
		case ConstUnsigned:
			in.Bits = uint64(d.get())
		case ConstWide:
			in.Bits = d.wide()
		case Scalar:
			in.Numeric = Numeric{
				Op: scalar.Op(d.narrow()), Kind: scalar.Kind(d.narrow()), Aux: scalar.Kind(d.narrow()),
			}
		case NewBuffer:
			in.Buffer = Type(d.narrow())
		case Call:
			in.Name = d.text(512)
		case Write, LiteralBuffer:
			in.Text = d.text(MaxLiteral)
		}
		in.Args = d.refs(MaxParams)
		return in
	})
	b.End.Kind = Term(d.narrow())
	if b.End.Kind == ReturnMany {
		b.End.Values = d.refs(MaxParams)
		return b
	}
	b.End.Value = Ref(d.get())
	if b.End.Kind != Return {
		b.End.Next = d.edge()
	}
	if b.End.Kind == Branch {
		b.End.Zero = d.edge()
	}
	return b
}

func (d *decoder) edge() Edge { return Edge{Block: d.get(), Args: d.refs(MaxParams)} }
