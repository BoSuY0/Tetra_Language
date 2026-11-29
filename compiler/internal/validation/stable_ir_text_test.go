package validation

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

// stableIRTextForTest formats the text of a program with the verbs that
// define it.
func stableIRTextForTest(prog *ir.IRProgram) string {
	if prog == nil {
		return "<nil>\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "main:%s index:%d funcs:%d\n", prog.MainName, prog.MainIndex, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		fmt.Fprintf(
			&b,
			"func:%s export:%s params:%d locals:%d returns:%d budget:%t consent:%t\n",
			fn.Name,
			fn.ExportName,
			fn.ParamSlots,
			fn.LocalSlots,
			fn.ReturnSlots,
			fn.Policy.HasBudget,
			fn.Policy.HasConsent,
		)
		for _, instr := range fn.Instrs {
			fmt.Fprintf(
				&b,
				"  kind:%d imm:%d local:%d label:%d name:%s args:%d rets:%d proof:%s "+
					"str:%x blob_storage:%d\n",
				instr.Kind,
				instr.Imm,
				instr.Local,
				instr.Label,
				instr.Name,
				instr.ArgSlots,
				instr.RetSlots,
				instr.ProofID,
				instr.Str,
				instr.BlobStorage,
			)
		}
	}
	return b.String()
}

func requireStableIRText(t *testing.T, name string, prog *ir.IRProgram) {
	t.Helper()
	want := stableIRTextForTest(prog)
	var got bytes.Buffer
	writeStableIRText(&got, prog)
	if got.String() != want {
		at := 0
		for at < got.Len() && at < len(want) && got.Bytes()[at] == want[at] {
			at++
		}
		t.Fatalf("%s: the text differs at byte %d of %d (%d written)",
			name, at, len(want), got.Len())
	}
	wantHash := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(want)))
	if hash := stableIRHash(prog); hash != wantHash || !isStableHash(hash) {
		t.Fatalf("%s: hash = %s, want %s", name, hash, wantHash)
	}
}

func TestStableIRTextKeepsEveryByte(t *testing.T) {
	requireStableIRText(t, "no program", nil)
	requireStableIRText(t, "an empty program", &ir.IRProgram{})
	requireStableIRText(t, "a program of no functions", &ir.IRProgram{
		MainName: "main", MainIndex: -1, Funcs: []ir.IRFunc{},
	})
	requireStableIRText(t, "a function of no instructions", &ir.IRProgram{
		MainName: "app.main", MainIndex: 1,
		Funcs: []ir.IRFunc{{Name: "empty"}, {Name: "app.main", Instrs: []ir.IRInstr{}}},
	})

	policy := ir.IRFunc{Name: "policy", ExportName: "exported"}
	policy.Policy.HasBudget = true
	consent := ir.IRFunc{Name: "consent"}
	consent.Policy.HasConsent = true
	requireStableIRText(t, "edge values", &ir.IRProgram{
		MainName:  "main:%s %d\n\xff\xfe",
		MainIndex: math.MinInt,
		Funcs: []ir.IRFunc{
			policy,
			consent,
			{
				Name: "edge\n  kind:1", ExportName: "%!x(MISSING)\x00",
				ParamSlots: math.MaxInt, LocalSlots: math.MinInt, ReturnSlots: -1,
				Instrs: []ir.IRInstr{
					{},
					{
						Kind: ir.IRInstrKind(math.MinInt), Imm: math.MinInt32,
						Local: math.MinInt, Label: math.MaxInt, Name: "\xc3", ArgSlots: -7,
						RetSlots: math.MaxInt, ProofID: "proof %d\n", Str: []byte{},
						BlobStorage: 255,
					},
					{
						Kind: ir.IRInstrKind(math.MaxInt), Imm: math.MaxInt32,
						Name: "名前 é", ProofID: "\x00", Str: []byte{0x00, 0x0f, 0xf0, 0xff},
						BlobStorage: 1,
					},
					{Kind: ir.IRCall, Name: "callee", ArgSlots: 2, RetSlots: 1, Str: nil},
				},
			},
		},
	})

	// Text longer than one chunk, in instructions of every size around it.
	random := rand.New(rand.NewSource(20261112))
	for _, strLen := range []int{0, 1, 500, stableIRTextChunk / 2, stableIRTextChunk, 200 << 10} {
		prog := &ir.IRProgram{MainName: "main"}
		for f := 0; f < 5; f++ {
			fn := ir.IRFunc{Name: fmt.Sprintf("fn%d", f), ParamSlots: f, ReturnSlots: 1}
			for i := random.Intn(1500); i > 0; i-- {
				instr := ir.IRInstr{
					Kind:        ir.IRInstrKind(random.Intn(400)),
					Imm:         int32(random.Uint32()),
					Local:       random.Intn(1 << 20),
					Label:       random.Intn(1<<16) - 1,
					Name:        strings.Repeat("n", random.Intn(40)),
					ArgSlots:    random.Intn(9),
					RetSlots:    random.Intn(3),
					ProofID:     strings.Repeat("p", random.Intn(70)),
					BlobStorage: ir.IRBlobStorageV1(random.Intn(256)),
				}
				if random.Intn(50) == 0 {
					instr.Str = make([]byte, random.Intn(strLen+1))
					random.Read(instr.Str)
				}
				fn.Instrs = append(fn.Instrs, instr)
			}
			prog.Funcs = append(prog.Funcs, fn)
		}
		blob := make([]byte, strLen)
		random.Read(blob)
		prog.Funcs[2].Instrs = append(prog.Funcs[2].Instrs, ir.IRInstr{Str: blob})
		requireStableIRText(t, fmt.Sprintf("blobs of up to %d bytes", strLen), prog)
	}
}

// The writer gets the text in pieces of about one chunk, however long one
// instruction is, and gets no empty text for a program.
func TestStableIRTextIsWrittenInChunks(t *testing.T) {
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{Name: "fn"}}}
	for i := 0; i < 4000; i++ {
		prog.Funcs[0].Instrs = append(prog.Funcs[0].Instrs, ir.IRInstr{Name: "instruction"})
	}
	var writer chunkSizesForTest
	writeStableIRText(&writer, prog)
	if len(writer.sizes) < 5 {
		t.Fatalf("the text arrived in %d pieces", len(writer.sizes))
	}
	for _, size := range writer.sizes[:len(writer.sizes)-1] {
		if size < stableIRTextChunk || size > stableIRTextChunk+(1<<10) {
			t.Fatalf("a piece of %d bytes, chunk is %d", size, stableIRTextChunk)
		}
	}
	if writer.total != len(stableIRTextForTest(prog)) {
		t.Fatalf("%d bytes arrived, want %d", writer.total, len(stableIRTextForTest(prog)))
	}
}

type chunkSizesForTest struct {
	sizes []int
	total int
}

func (w *chunkSizesForTest) Write(p []byte) (int, error) {
	w.sizes = append(w.sizes, len(p))
	w.total += len(p)
	return len(p), nil
}
