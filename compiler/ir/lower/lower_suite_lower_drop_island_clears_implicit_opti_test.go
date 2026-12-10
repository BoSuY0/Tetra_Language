package lower

import (
	"strconv"
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func TestLowerDropIslandClearsImplicitOptionalSlicePayload(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: []u8? = bytes
        drop(isl)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	maybe := checked.Funcs[checked.MainIndex].Locals["maybe"]
	elemType := checked.Types[maybe.TypeName].ElemType
	elemSlots := checked.Types[elemType].SlotCount
	prog, err := lowerTestProgramWithOptions(
		checked,
		Options{StackAllocationLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerWithOptions: %v", err)
	}
	mainFn := findIRFunc(t, prog, "main")
	for slot := 0; slot < elemSlots; slot++ {
		local := maybe.Base + slot
		stores := 0
		for _, instr := range mainFn.Instrs {
			if instr.Kind == ir.IRStoreLocal && instr.Local == local {
				stores++
			}
		}
		if stores < 2 {
			t.Fatalf(
				"optional payload slot %d store count = %d, want init plus drop clear: %#v",
				local,
				stores,
				mainFn.Instrs,
			)
		}
	}
}

func TestLowerInlineExplicitIslandMakeSliceCarriesAllocationNames(t *testing.T) {
	prog := lowerStackAllocationProgram(t, (("\nstruct CachePair:\n    hot: []u8\n  " +
		"  cold: []u8\n\nfunc mak") +
		"e_pair(hot_region: island, cold_region: island) -> CachePair\n" +
		"uses alloc, islands, mem:\n    return CachePair(hot: core.isla" +
		"nd_make_u8(hot_region, 2), cold: core.island_make_u8(cold_regi" +
		"on, 2))\n\nfunc main() -> Int:\n    return 0\n"))
	fn := findIRFunc(t, prog, "make_pair")
	names := map[string]bool{}
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRIslandMakeSliceU8 {
			continue
		}
		if instr.Name == "" {
			t.Fatalf("inline island make slice missing allocation name: %#v", fn.Instrs)
		}
		names[instr.Name] = true
	}
	if len(names) != 2 {
		t.Fatalf(
			"inline island allocation names = %#v, want two distinct names: %#v",
			names,
			fn.Instrs,
		)
	}
}

func TestLowerCopyIntoChecksDestinationBeforeWriting(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    var src: []u8 = make_u8(4)
    var dst: []u8 = make_u8(2)
    return src.copy_into(dst)
`)
	fn := findIRFunc(t, prog, "main")
	prefixAt := -1
	storeAt := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRSlicePrefix && prefixAt < 0 {
			prefixAt = i
		}
		if instr.Kind == ir.IRIndexStoreU8 && storeAt < 0 {
			storeAt = i
		}
	}
	if prefixAt < 0 || storeAt < 0 {
		t.Fatalf(
			"copy_into IR missing prefix guard or store: prefix=%d store=%d instrs=%#v",
			prefixAt,
			storeAt,
			fn.Instrs,
		)
	}
	if prefixAt > storeAt {
		t.Fatalf(
			"copy_into writes before destination length guard: prefix=%d store=%d instrs=%#v",
			prefixAt,
			storeAt,
			fn.Instrs,
		)
	}
}

func TestJsonParseStringifyWriteMessageObjectUsesProofTaggedStores(t *testing.T) {
	prog := lowerProofFileProgram(
		t,
		jsonParseStringifyHelperSummarySource(128, "write_message_object(buf)"),
	)
	fn := findIRFunc(t, prog, "p25.json_parse_stringify.write_message_object")
	if got := countInstrKind(fn, ir.IRIndexStoreU8); got != 27 {
		t.Fatalf(
			"write_message_object u8 stores = %d, want 27; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	if got := countProofTaggedInstrKind(fn, ir.IRIndexStoreU8); got != 27 {
		t.Fatalf(
			"write_message_object proof-tagged stores = %d, want 27; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	for _, proofID := range proofIDsForKind(fn, ir.IRIndexStoreU8) {
		if !strings.HasPrefix(proofID, "proof:helper-summary:") {
			t.Fatalf(
				"write_message_object store proof id = %q, want proof:helper-summary prefix; instrs=%#v",
				proofID,
				fn.Instrs,
			)
		}
	}
}

func TestJsonParseStringifyShortBufferKeepsOutOfRangeStoreChecked(t *testing.T) {
	prog := lowerProofFileProgram(
		t,
		jsonParseStringifyHelperSummarySource(26, "write_message_object(buf)"),
	)
	fn := findIRFunc(t, prog, "p25.json_parse_stringify.write_message_object")
	if got := countProofTaggedInstrKind(fn, ir.IRIndexStoreU8); got != 0 {
		t.Fatalf(
			"short buffer helper-summary proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	if got := countInstrKind(fn, ir.IRIndexStoreU8); got != 27 {
		t.Fatalf(
			"short buffer checked/proof-tagged u8 stores = %d, want 27 retained store ops; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestJsonParseStringifyDynamicIndexDoesNotUseHelperSummaryProof(t *testing.T) {
	prog := lowerProofFileProgram(t, `
module p25.json_parse_stringify

func write_message_object(dst: inout []u8, i: Int) -> Int
uses mem:
    dst[i] = 125
    return 1

func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8(128)
    return write_message_object(buf, 0)
`)
	fn := findIRFunc(t, prog, "p25.json_parse_stringify.write_message_object")
	if got := countProofTaggedInstrKind(fn, ir.IRIndexStoreU8); got != 0 {
		t.Fatalf(
			"dynamic index helper-summary proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	if got := countInstrKind(fn, ir.IRIndexStoreU8); got != 1 {
		t.Fatalf(
			"dynamic index checked u8 stores = %d, want 1; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestJsonParseStringifyUnrelatedPublicHelperDoesNotInheritHelperSummaryProof(
	t *testing.T,
) {
	prog := lowerProofFileProgram(t, `
module p25.json_parse_stringify

func write_unrelated(dst: inout []u8) -> Int
uses mem:
    dst[0] = 125
    return 1

func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8(128)
    return 0
`)
	fn := findIRFunc(t, prog, "p25.json_parse_stringify.write_unrelated")
	if got := countProofTaggedInstrKind(fn, ir.IRIndexStoreU8); got != 0 {
		t.Fatalf(
			"unrelated helper inherited helper-summary proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestJsonParseStringifyUnsafeHelperDoesNotUseHelperSummaryProof(t *testing.T) {
	prog := lowerProofFileProgram(t, `
module p25.json_parse_stringify

func write_message_object(dst: inout []u8) -> Int
uses mem:
    unsafe:
        dst[0] = 125
    return 1

func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8(128)
    return write_message_object(buf)
`)
	fn := findIRFunc(t, prog, "p25.json_parse_stringify.write_message_object")
	if got := countProofTaggedInstrKind(fn, ir.IRIndexStoreU8); got != 0 {
		t.Fatalf(
			"unsafe helper-summary proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestPostgreSQLHelperOffsetUsesProofTaggedAccesses(t *testing.T) {
	prog := lowerProofFileProgram(t, postgresqlHelperOffsetSource(64, `
        frame[0] = frame_data_row()
        var pos: Int = write_i32_be_at(frame, 1, 12)
        pos = write_i16_be_at(frame, pos, 2)
        total = total + frame_type_at(frame, 0) + frame_payload_start(0)
`))

	frameType := findIRFunc(
		t,
		prog,
		"p25.postgresql_single_multiple_update.frame_type_at",
	)
	if got := countInstrKind(frameType, ir.IRIndexLoadU8); got != 0 {
		t.Fatalf(
			"frame_type_at checked u8 loads = %d, want 0; instrs=%#v",
			got,
			frameType.Instrs,
		)
	}
	if got := countInstrKind(frameType, ir.IRIndexLoadU8Unchecked); got != 1 {
		t.Fatalf(
			"frame_type_at unchecked u8 loads = %d, want 1; instrs=%#v",
			got,
			frameType.Instrs,
		)
	}
	if got := firstProofID(frameType, ir.IRIndexLoadU8Unchecked); !strings.HasPrefix(
		got,
		"proof:helper-offset:",
	) {
		t.Fatalf(
			"frame_type_at load proof id = %q, want proof:helper-offset prefix; instrs=%#v",
			got,
			frameType.Instrs,
		)
	}

	write32 := findIRFunc(
		t,
		prog,
		"p25.postgresql_single_multiple_update.write_i32_be_at",
	)
	if got := countInstrKind(write32, ir.IRIndexStoreU8); got != 4 {
		t.Fatalf("write_i32_be_at stores = %d, want 4; instrs=%#v", got, write32.Instrs)
	}
	if got := countProofTaggedInstrKind(write32, ir.IRIndexStoreU8); got != 4 {
		t.Fatalf(
			"write_i32_be_at proof-tagged stores = %d, want 4; instrs=%#v",
			got,
			write32.Instrs,
		)
	}
	for _, proofID := range proofIDsForKind(write32, ir.IRIndexStoreU8) {
		if !strings.HasPrefix(proofID, "proof:helper-offset:") {
			t.Fatalf(
				"write_i32_be_at store proof id = %q, want proof:helper-offset prefix; instrs=%#v",
				proofID,
				write32.Instrs,
			)
		}
	}

	write16 := findIRFunc(
		t,
		prog,
		"p25.postgresql_single_multiple_update.write_i16_be_at",
	)
	if got := countInstrKind(write16, ir.IRIndexStoreU8); got != 2 {
		t.Fatalf("write_i16_be_at stores = %d, want 2; instrs=%#v", got, write16.Instrs)
	}
	if got := countProofTaggedInstrKind(write16, ir.IRIndexStoreU8); got != 2 {
		t.Fatalf(
			"write_i16_be_at proof-tagged stores = %d, want 2; instrs=%#v",
			got,
			write16.Instrs,
		)
	}
	for _, proofID := range proofIDsForKind(write16, ir.IRIndexStoreU8) {
		if !strings.HasPrefix(proofID, "proof:helper-offset:") {
			t.Fatalf(
				"write_i16_be_at store proof id = %q, want proof:helper-offset prefix; instrs=%#v",
				proofID,
				write16.Instrs,
			)
		}
	}
}

func TestPostgreSQLHelperOffsetRejectsShortBuffer(t *testing.T) {
	prog := lowerProofFileProgram(t, postgresqlHelperOffsetSource(4, `
        var pos: Int = write_i32_be_at(frame, 1, 12)
        total = total + pos
`))
	fn := findIRFunc(t, prog, "p25.postgresql_single_multiple_update.write_i32_be_at")
	if got := countProofIDPrefixForKind(fn, ir.IRIndexStoreU8, "proof:helper-offset:"); got != 0 {
		t.Fatalf(
			"short buffer helper-offset proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	if got := countInstrKind(fn, ir.IRIndexStoreU8); got != 4 {
		t.Fatalf(
			"short buffer checked stores = %d, want 4 retained store ops; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestPostgreSQLHelperOffsetRejectsUnsafeStart(t *testing.T) {
	prog := lowerProofFileProgram(t, postgresqlHelperOffsetSource(64, `
        var pos: Int = write_i32_be_at(frame, 61, 12)
        total = total + pos
`))
	fn := findIRFunc(t, prog, "p25.postgresql_single_multiple_update.write_i32_be_at")
	if got := countProofIDPrefixForKind(fn, ir.IRIndexStoreU8, "proof:helper-offset:"); got != 0 {
		t.Fatalf(
			"unsafe start helper-offset proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestPostgreSQLHelperOffsetRejectsUnknownStart(t *testing.T) {
	prog := lowerProofFileProgram(t, postgresqlHelperOffsetSource(64, `
        var start: Int = total
        var pos: Int = write_i32_be_at(frame, start, 12)
        total = total + pos
`))
	fn := findIRFunc(t, prog, "p25.postgresql_single_multiple_update.write_i32_be_at")
	if got := countProofIDPrefixForKind(fn, ir.IRIndexStoreU8, "proof:helper-offset:"); got != 0 {
		t.Fatalf(
			"unknown start helper-offset proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestPostgreSQLHelperOffsetRejectsUnsafeLoadOffsets(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "negative",
			body: `
        total = total + frame_type_at(frame, -1)
`,
		},
		{
			name: "unknown",
			body: `
        var offset: Int = total
        total = total + frame_type_at(frame, offset)
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := lowerProofFileProgram(t, postgresqlHelperOffsetSource(64, tt.body))
			fn := findIRFunc(
				t,
				prog,
				"p25.postgresql_single_multiple_update.frame_type_at",
			)
			if got := countInstrKind(fn, ir.IRIndexLoadU8Unchecked); got != 0 {
				t.Fatalf(
					"%s load helper unchecked loads = %d, want 0; instrs=%#v",
					tt.name,
					got,
					fn.Instrs,
				)
			}
			if got := countInstrKind(fn, ir.IRIndexLoadU8); got != 1 {
				t.Fatalf(
					"%s load helper checked loads = %d, want 1; instrs=%#v",
					tt.name,
					got,
					fn.Instrs,
				)
			}
		})
	}
}

func TestPostgreSQLHelperOffsetRejectsMixedSafeUnsafeCallSites(t *testing.T) {
	prog := lowerProofFileProgram(t, postgresqlHelperOffsetSource(64, `
        var safe_pos: Int = write_i32_be_at(frame, 1, 12)
        var unsafe_pos: Int = write_i32_be_at(frame, 61, 12)
        total = total + safe_pos + unsafe_pos
`))
	fn := findIRFunc(t, prog, "p25.postgresql_single_multiple_update.write_i32_be_at")
	if got := countProofIDPrefixForKind(fn, ir.IRIndexStoreU8, "proof:helper-offset:"); got != 0 {
		t.Fatalf(
			"mixed call sites helper-offset proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestHTTPPlaintextJSONDoesNotUseHelperOffsetProofs(t *testing.T) {
	prog := lowerProofFileProgram(t, httpPlaintextJSONHelperOffsetNonTargetSource)
	for _, name := range []string{
		"p25.http_plaintext_json.write_plaintext_response",
		"p25.http_plaintext_json.write_json_response",
	} {
		fn := findIRFunc(t, prog, name)
		if got := countProofIDPrefixForKind(fn, ir.IRIndexStoreU8, "proof:helper-offset:"); got != 0 {
			t.Fatalf(
				"%s helper-offset proof-tagged stores = %d, want 0; instrs=%#v",
				name,
				got,
				fn.Instrs,
			)
		}
	}
}

func TestHTTPPlaintextJSONMultiHelperSummaryUsesProofTaggedStores(t *testing.T) {
	prog := lowerProofFileProgram(
		t,
		httpPlaintextJSONHelperSummarySource(
			192,
			192,
			"",
			httpPlaintextJSONDefaultLoopBody,
		),
	)
	tests := []struct {
		fnName string
		want   int
	}{
		{fnName: "p25.http_plaintext_json.write_plaintext_response", want: 24},
		{fnName: "p25.http_plaintext_json.write_json_response", want: 21},
	}
	for _, tt := range tests {
		t.Run(tt.fnName, func(t *testing.T) {
			fn := findIRFunc(t, prog, tt.fnName)
			if got := countInstrKind(fn, ir.IRIndexStoreU8); got != tt.want {
				t.Fatalf(
					"%s u8 stores = %d, want %d; instrs=%#v",
					tt.fnName,
					got,
					tt.want,
					fn.Instrs,
				)
			}
			if got := countProofTaggedInstrKind(fn, ir.IRIndexStoreU8); got != tt.want {
				t.Fatalf(
					"%s proof-tagged stores = %d, want %d; instrs=%#v",
					tt.fnName,
					got,
					tt.want,
					fn.Instrs,
				)
			}
			for _, proofID := range proofIDsForKind(fn, ir.IRIndexStoreU8) {
				if !strings.HasPrefix(proofID, "proof:helper-summary:") {
					t.Fatalf(
						"%s store proof id = %q, want proof:helper-summary prefix; instrs=%#v",
						tt.fnName,
						proofID,
						fn.Instrs,
					)
				}
				if strings.HasPrefix(proofID, "proof:helper-offset:") {
					t.Fatalf(
						"%s accidentally used helper-offset proof id %q; instrs=%#v",
						tt.fnName,
						proofID,
						fn.Instrs,
					)
				}
			}
		})
	}
}

func TestHTTPPlaintextJSONShortPlainRejectsOnlyPlaintextHelperSummary(t *testing.T) {
	prog := lowerProofFileProgram(
		t,
		httpPlaintextJSONHelperSummarySource(
			23,
			192,
			"",
			httpPlaintextJSONDefaultLoopBody,
		),
	)
	plain := findIRFunc(t, prog, "p25.http_plaintext_json.write_plaintext_response")
	if got := countProofTaggedInstrKind(plain, ir.IRIndexStoreU8); got != 0 {
		t.Fatalf(
			"short plain helper-summary proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			plain.Instrs,
		)
	}
	if got := countInstrKind(plain, ir.IRIndexStoreU8); got != 24 {
		t.Fatalf(
			"short plain retained stores = %d, want 24; instrs=%#v",
			got,
			plain.Instrs,
		)
	}
	json := findIRFunc(t, prog, "p25.http_plaintext_json.write_json_response")
	if got := countProofIDPrefixForKind(json, ir.IRIndexStoreU8, "proof:helper-summary:"); got != 21 {
		t.Fatalf(
			"safe json helper-summary proof-tagged stores = %d, want 21; instrs=%#v",
			got,
			json.Instrs,
		)
	}
}

func TestHTTPPlaintextJSONShortJSONRejectsOnlyJSONHelperSummary(t *testing.T) {
	prog := lowerProofFileProgram(
		t,
		httpPlaintextJSONHelperSummarySource(
			192,
			20,
			"",
			httpPlaintextJSONDefaultLoopBody,
		),
	)
	plain := findIRFunc(t, prog, "p25.http_plaintext_json.write_plaintext_response")
	if got := countProofIDPrefixForKind(plain, ir.IRIndexStoreU8, "proof:helper-summary:"); got != 24 {
		t.Fatalf(
			"safe plain helper-summary proof-tagged stores = %d, want 24; instrs=%#v",
			got,
			plain.Instrs,
		)
	}
	json := findIRFunc(t, prog, "p25.http_plaintext_json.write_json_response")
	if got := countProofTaggedInstrKind(json, ir.IRIndexStoreU8); got != 0 {
		t.Fatalf(
			"short json_buf helper-summary proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			json.Instrs,
		)
	}
	if got := countInstrKind(json, ir.IRIndexStoreU8); got != 21 {
		t.Fatalf(
			"short json_buf retained stores = %d, want 21; instrs=%#v",
			got,
			json.Instrs,
		)
	}
}

func TestHTTPPlaintextJSONMixedSafeUnsafeCallSitesRejectSameHelper(t *testing.T) {
	prog := lowerProofFileProgram(t, httpPlaintextJSONHelperSummarySource(192, 192, `
    var short_plain: []u8 = core.make_u8(8)
`, `
        total = total + write_plaintext_response(plain)
        total = total + write_plaintext_response(short_plain)
        total = total + write_json_response(json_buf)
`))
	plain := findIRFunc(t, prog, "p25.http_plaintext_json.write_plaintext_response")
	if got := countProofTaggedInstrKind(plain, ir.IRIndexStoreU8); got != 0 {
		t.Fatalf(
			"mixed safe/short plaintext call sites proof-tagged stores = %d, want 0; instrs=%#v",
			got,
			plain.Instrs,
		)
	}
	json := findIRFunc(t, prog, "p25.http_plaintext_json.write_json_response")
	if got := countProofIDPrefixForKind(json, ir.IRIndexStoreU8, "proof:helper-summary:"); got != 21 {
		t.Fatalf(
			"unmixed json helper-summary proof-tagged stores = %d, want 21; instrs=%#v",
			got,
			json.Instrs,
		)
	}
}

func TestHTTPHelperSummaryRejectsDynamicUnsafeAndParameterReadReturn(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "dynamic_index",
			src: `
module p25.http_plaintext_json

func write_plaintext_response(dst: inout []u8, i: Int) -> Int
uses mem:
    dst[i] = 72
    return 1

func main() -> Int
uses alloc, mem:
    var plain: []u8 = core.make_u8(192)
    return write_plaintext_response(plain, 0)
`,
		},
		{
			name: "unsafe_body",
			src: `
module p25.http_plaintext_json

func write_plaintext_response(dst: inout []u8) -> Int
uses mem:
    unsafe:
        dst[0] = 72
    return 1

func main() -> Int
uses alloc, mem:
    var plain: []u8 = core.make_u8(192)
    return write_plaintext_response(plain)
`,
		},
		{
			name: "parameter_read_return",
			src: `
module p25.http_plaintext_json

func write_plaintext_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    return dst[0]

func main() -> Int
uses alloc, mem:
    var plain: []u8 = core.make_u8(192)
    return write_plaintext_response(plain)
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := lowerProofFileProgram(t, tt.src)
			fn := findIRFunc(
				t,
				prog,
				"p25.http_plaintext_json.write_plaintext_response",
			)
			if got := countProofIDPrefixForKind(fn, ir.IRIndexStoreU8, "proof:helper-summary:"); got != 0 {
				t.Fatalf(
					"%s helper-summary proof-tagged stores = %d, want 0; instrs=%#v",
					tt.name,
					got,
					fn.Instrs,
				)
			}
		})
	}
}

func jsonParseStringifyHelperSummarySource(bufLen int, call string) string {
	return strings.NewReplacer(
		"$LEN", strconv.Itoa(bufLen),
		"$CALL", call,
	).Replace(`
module p25.json_parse_stringify

func write_message_object(dst: inout []u8) -> Int
uses mem:
    dst[0] = 123
    dst[1] = 34
    dst[2] = 109
    dst[3] = 101
    dst[4] = 115
    dst[5] = 115
    dst[6] = 97
    dst[7] = 103
    dst[8] = 101
    dst[9] = 34
    dst[10] = 58
    dst[11] = 34
    dst[12] = 72
    dst[13] = 101
    dst[14] = 108
    dst[15] = 108
    dst[16] = 111
    dst[17] = 44
    dst[18] = 32
    dst[19] = 87
    dst[20] = 111
    dst[21] = 114
    dst[22] = 108
    dst[23] = 100
    dst[24] = 33
    dst[25] = 34
    dst[26] = 125
    return 27

func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8($LEN)
    var i: Int = 0
    var total: Int = 0
    while i < 2048:
        total = total + $CALL
        i = i + 1
    if total == 55296:
        return 0
    return 1
`)
}

const httpPlaintextJSONDefaultLoopBody = `
        total = total + write_plaintext_response(plain)
        total = total + write_json_response(json_buf)
`

func httpPlaintextJSONHelperSummarySource(
	plainLen int,
	jsonLen int,
	extraLocals string,
	loopBody string,
) string {
	return strings.NewReplacer(
		"$PLAIN_LEN", strconv.Itoa(plainLen),
		"$JSON_LEN", strconv.Itoa(jsonLen),
		"$EXTRA_LOCALS", strings.Trim(extraLocals, "\n"),
		"$LOOP_BODY", strings.Trim(loopBody, "\n"),
	).Replace(`
module p25.http_plaintext_json

func write_plaintext_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 72
    dst[20] = 101
    dst[21] = 108
    dst[22] = 108
    dst[23] = 111
    return 24

func write_json_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 123
    dst[20] = 125
    return 21

func main() -> Int
uses alloc, mem:
    var plain: []u8 = core.make_u8($PLAIN_LEN)
    var json_buf: []u8 = core.make_u8($JSON_LEN)
$EXTRA_LOCALS
    var i: Int = 0
    var total: Int = 0
    while i < 1024:
$LOOP_BODY
        i = i + 1
    if total > 0:
        return 0
    return 1
`)
}

func postgresqlHelperOffsetSource(frameLen int, loopBody string) string {
	return strings.NewReplacer(
		"$LEN", strconv.Itoa(frameLen),
		"$LOOP_BODY", strings.Trim(loopBody, "\n"),
	).Replace(`
module p25.postgresql_single_multiple_update

func frame_data_row() -> Int:
    return 68

func frame_payload_start(offset: Int) -> Int:
    return offset + 5

func frame_type_at(src: []u8, offset: Int) -> Int
uses mem:
    return src[offset]

func write_i32_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 16777216) % 256
    dst[start + 1] = (value / 65536) % 256
    dst[start + 2] = (value / 256) % 256
    dst[start + 3] = value % 256
    return start + 4

func write_i16_be_at(dst: inout []u8, start: Int, value: Int) -> Int
uses mem:
    dst[start] = (value / 256) % 256
    dst[start + 1] = value % 256
    return start + 2

pub func main() -> Int
uses alloc, mem:
    var frame: []u8 = core.make_u8($LEN)
    var i: Int = 0
    var total: Int = 0
    while i < 2048:
$LOOP_BODY
        i = i + 1
    if total > 0:
        return 0
    return 1
`)
}

const httpPlaintextJSONHelperOffsetNonTargetSource = `
module p25.http_plaintext_json

func write_plaintext_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 72
    dst[20] = 101
    dst[21] = 108
    dst[22] = 108
    dst[23] = 111
    return 24

func write_json_response(dst: inout []u8) -> Int
uses mem:
    dst[0] = 72
    dst[1] = 84
    dst[2] = 84
    dst[3] = 80
    dst[4] = 47
    dst[5] = 49
    dst[6] = 46
    dst[7] = 49
    dst[8] = 32
    dst[9] = 50
    dst[10] = 48
    dst[11] = 48
    dst[12] = 32
    dst[13] = 79
    dst[14] = 75
    dst[15] = 13
    dst[16] = 10
    dst[17] = 13
    dst[18] = 10
    dst[19] = 123
    dst[20] = 125
    return 21

func main() -> Int
uses alloc, mem:
    var plain: []u8 = core.make_u8(192)
    var json_buf: []u8 = core.make_u8(192)
    var i: Int = 0
    var total: Int = 0
    while i < 1024:
        total = total + write_plaintext_response(plain)
        total = total + write_json_response(json_buf)
        i = i + 1
    if total > 0:
        return 0
    return 1
`

func TestLowerScalarReplacementEliminatesTinyConstantIndexSlice(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 20
    xs[1] = 22
    return xs[0] + xs[1]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRStackSliceI32) != 0 ||
		countInstrKind(fn, ir.IRMakeSliceI32) != 0 ||
		countInstrKind(fn, ir.IRAllocBytes) != 0 {
		t.Fatalf("scalar replacement still emitted allocation IR: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 ||
		countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 ||
		countInstrKind(fn, ir.IRIndexStoreI32) != 0 {
		t.Fatalf("scalar replacement still emitted indexed memory IR: %#v", fn.Instrs)
	}
}

func TestLowerSmallStructUsesScalarSlotsWithoutAllocatorIR(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
struct Pair:
    left: Int
    right: Int

func main() -> Int:
    let p: Pair = Pair(left: 20, right: 22)
    return p.left + p.right
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRAllocBytes) != 0 ||
		countInstrKind(fn, ir.IRMakeSliceU8) != 0 ||
		countInstrKind(fn, ir.IRMakeSliceU16) != 0 ||
		countInstrKind(fn, ir.IRMakeSliceI32) != 0 {
		t.Fatalf(
			"small struct scalar-slot lowering emitted allocator IR: %#v",
			fn.Instrs,
		)
	}
	if fn.LocalSlots < 2 {
		t.Fatalf(
			"small struct should occupy scalar local slots, got LocalSlots=%d instrs=%#v",
			fn.LocalSlots,
			fn.Instrs,
		)
	}
}

func TestLowerSmallFixedArrayUsesScalarSlotsWithoutAllocatorIR(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func touch(seed: [2]Int) -> Int:
    var xs: [2]Int = seed
    xs[0] = 20
    xs[1] = 22
    return xs[0] + xs[1]

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "touch")
	if countInstrKind(fn, ir.IRAllocBytes) != 0 ||
		countInstrKind(fn, ir.IRMakeSliceU8) != 0 ||
		countInstrKind(fn, ir.IRMakeSliceU16) != 0 ||
		countInstrKind(fn, ir.IRMakeSliceI32) != 0 {
		t.Fatalf(
			"small fixed-array scalar-slot lowering emitted allocator IR: %#v",
			fn.Instrs,
		)
	}
	if fn.LocalSlots < 2 {
		t.Fatalf(
			"small fixed array should occupy scalar local slots, got LocalSlots=%d instrs=%#v",
			fn.LocalSlots,
			fn.Instrs,
		)
	}
}

func TestLowerDynamicIndexKeepsTinySliceChecked(t *testing.T) {
	prog := lowerStackAllocationProgram(t, `
func touch(i: Int) -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[i] = 42
    return xs[i]

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "touch")
	if countInstrKind(fn, ir.IRStackSliceI32) != 1 {
		t.Fatalf(
			"dynamic-index tiny slice stack slice count = %d, want 1: %#v",
			countInstrKind(fn, ir.IRStackSliceI32),
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 ||
		countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"dynamic-index tiny slice should keep checked index IR: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 ||
		countProofTaggedInstrKind(fn, ir.IRIndexLoadI32) != 0 ||
		countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
		t.Fatal("dynamic-index tiny slice received a bounds proof")
	}
}

func firstInstrKind(fn ir.IRFunc, kind ir.IRInstrKind) int {
	for i, instr := range fn.Instrs {
		if instr.Kind == kind {
			return i
		}
	}
	return -1
}

func assertRegionResetImmediatelyBeforeEveryReturn(t *testing.T, fn ir.IRFunc) {
	t.Helper()
	returns := 0
	for i, instr := range fn.Instrs {
		if instr.Kind != ir.IRReturn {
			continue
		}
		returns++
		if i == 0 || fn.Instrs[i-1].Kind != ir.IRRegionReset {
			t.Fatalf(
				"%s return at instruction %d is not immediately preceded by region reset: %#v",
				fn.Name,
				i,
				fn.Instrs,
			)
		}
	}
	if returns == 0 {
		t.Fatalf("%s has no return instructions: %#v", fn.Name, fn.Instrs)
	}
	if got := countInstrKind(fn, ir.IRRegionReset); got != returns {
		t.Fatalf(
			"%s region reset count = %d, want one per return/throw exit (%d): %#v",
			fn.Name,
			got,
			returns,
			fn.Instrs,
		)
	}
}

func assertOwnedReleaseBeforeFirstReturnValue(t *testing.T, fn ir.IRFunc) {
	t.Helper()
	releaseIndex := -1
	returnIndex := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRReleaseAllocation && releaseIndex < 0 {
			releaseIndex = i
		}
		if instr.Kind == ir.IRReturn {
			returnIndex = i
			break
		}
	}
	if releaseIndex < 0 {
		t.Fatalf("%s has no IRReleaseAllocation: %#v", fn.Name, fn.Instrs)
	}
	if returnIndex < 0 {
		t.Fatalf("%s has no IRReturn: %#v", fn.Name, fn.Instrs)
	}
	returnValueIndex := -1
	for i := releaseIndex + 1; i < returnIndex; i++ {
		if fn.Instrs[i].Kind == ir.IRConstI32 && fn.Instrs[i].Imm == 0 {
			returnValueIndex = i
			break
		}
	}
	if returnValueIndex < 0 {
		t.Fatalf(
			"%s release index %d must precede a following return value before return %d: %#v",
			fn.Name,
			releaseIndex,
			returnIndex,
			fn.Instrs,
		)
	}
}

func assertOwnedReleaseBeforeFirstReturn(t *testing.T, fn ir.IRFunc) {
	t.Helper()
	releaseIndex := -1
	returnIndex := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRReleaseAllocation && releaseIndex < 0 {
			releaseIndex = i
		}
		if instr.Kind == ir.IRReturn {
			returnIndex = i
			break
		}
	}
	if releaseIndex < 0 {
		t.Fatalf("%s has no IRReleaseAllocation: %#v", fn.Name, fn.Instrs)
	}
	if returnIndex < 0 {
		t.Fatalf("%s has no IRReturn: %#v", fn.Name, fn.Instrs)
	}
	if releaseIndex > returnIndex {
		t.Fatalf(
			"%s release index %d must precede first return %d: %#v",
			fn.Name,
			releaseIndex,
			returnIndex,
			fn.Instrs,
		)
	}
}

func assertOwnedReleaseBeforeEveryReturn(t *testing.T, fn ir.IRFunc) {
	t.Helper()
	releases := 0
	returns := 0
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRReleaseAllocation {
			releases++
		}
		if instr.Kind != ir.IRReturn {
			continue
		}
		if releases <= returns {
			t.Fatalf(
				"%s return at instruction %d has no preceding owned release for that exit: %#v",
				fn.Name,
				i,
				fn.Instrs,
			)
		}
		returns++
	}
	if returns == 0 {
		t.Fatalf("%s has no IRReturn: %#v", fn.Name, fn.Instrs)
	}
}

func assertOwnedReleaseBeforeFirstJmpIfZeroTarget(t *testing.T, fn ir.IRFunc) {
	t.Helper()
	target := -1
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmpIfZero {
			target = instr.Label
			break
		}
	}
	if target < 0 {
		t.Fatalf("%s has no IRJmpIfZero: %#v", fn.Name, fn.Instrs)
	}
	targetIndex := -1
	releaseIndex := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRReleaseAllocation && releaseIndex < 0 {
			releaseIndex = i
		}
		if instr.Kind == ir.IRLabel && instr.Label == target {
			targetIndex = i
		}
	}
	if releaseIndex < 0 {
		t.Fatalf("%s has no IRReleaseAllocation: %#v", fn.Name, fn.Instrs)
	}
	if targetIndex < 0 {
		t.Fatalf("%s has no label %d: %#v", fn.Name, target, fn.Instrs)
	}
	if releaseIndex >= targetIndex {
		t.Fatalf(
			"%s release index %d must be before branch join label index %d: %#v",
			fn.Name,
			releaseIndex,
			targetIndex,
			fn.Instrs,
		)
	}
}

func assertReleaseLayoutInFirstCatchSuccessBranch(
	t *testing.T,
	fn ir.IRFunc,
	layoutID string,
) {
	t.Helper()
	successLabel := -1
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmpIfZero {
			successLabel = instr.Label
			break
		}
	}
	if successLabel < 0 {
		t.Fatalf("%s has no catch success branch jump: %#v", fn.Name, fn.Instrs)
	}
	successIndex := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel && instr.Label == successLabel {
			successIndex = i
			break
		}
	}
	if successIndex < 0 {
		t.Fatalf(
			"%s has no catch success label %d: %#v",
			fn.Name,
			successLabel,
			fn.Instrs,
		)
	}
	successEndJump := -1
	releaseIndex := -1
	for i := successIndex + 1; i < len(fn.Instrs); i++ {
		instr := fn.Instrs[i]
		if instr.Kind == ir.IRReleaseAllocation && instr.LayoutID == layoutID {
			releaseIndex = i
		}
		if instr.Kind == ir.IRJmp {
			successEndJump = i
			break
		}
	}
	if successEndJump < 0 {
		t.Fatalf(
			"%s catch success branch has no end jump after label %d: %#v",
			fn.Name,
			successLabel,
			fn.Instrs,
		)
	}
	if releaseIndex < 0 {
		t.Fatalf(
			"%s catch success branch must release %s before end jump %d: %#v",
			fn.Name,
			layoutID,
			successEndJump,
			fn.Instrs,
		)
	}
}

func assertReleaseLayoutInCatchCaseBranch(
	t *testing.T,
	fn ir.IRFunc,
	caseIndex int,
	layoutID string,
) {
	t.Helper()
	caseLabels := catchDispatchCaseLabels(fn)
	if caseIndex < 0 || caseIndex >= len(caseLabels) {
		t.Fatalf(
			"%s has %d catch case labels, need case %d: %#v",
			fn.Name,
			len(caseLabels),
			caseIndex,
			fn.Instrs,
		)
	}
	caseLabel := caseLabels[caseIndex]
	caseStart := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel && instr.Label == caseLabel {
			caseStart = i
			break
		}
	}
	if caseStart < 0 {
		t.Fatalf("%s has no catch case label %d: %#v", fn.Name, caseLabel, fn.Instrs)
	}
	caseEndJump := -1
	releaseIndex := -1
	for i := caseStart + 1; i < len(fn.Instrs); i++ {
		instr := fn.Instrs[i]
		if instr.Kind == ir.IRReleaseAllocation && instr.LayoutID == layoutID {
			releaseIndex = i
		}
		if instr.Kind == ir.IRJmp {
			caseEndJump = i
			break
		}
		if instr.Kind == ir.IRLabel {
			break
		}
	}
	if caseEndJump < 0 {
		t.Fatalf(
			"%s catch case %d has no end jump after label %d: %#v",
			fn.Name,
			caseIndex,
			caseLabel,
			fn.Instrs,
		)
	}
	if releaseIndex < 0 {
		t.Fatalf(
			"%s catch case %d must release %s before end jump %d: %#v",
			fn.Name,
			caseIndex,
			layoutID,
			caseEndJump,
			fn.Instrs,
		)
	}
}

func assertReleaseLayoutInAnyCatchCaseBranch(
	t *testing.T,
	fn ir.IRFunc,
	layoutID string,
) {
	t.Helper()
	for i, instr := range fn.Instrs {
		if instr.Kind != ir.IRReleaseAllocation || instr.LayoutID != layoutID {
			continue
		}
		if releaseIsInsideLabelToJumpBranch(fn.Instrs, i) {
			return
		}
	}
	t.Fatalf(
		"%s must release %s inside a catch case branch: %#v",
		fn.Name,
		layoutID,
		fn.Instrs,
	)
}

func assertReleaseLayoutGuardedByTagEqInAnyBranch(
	t *testing.T,
	fn ir.IRFunc,
	layoutID string,
	tagValue int32,
) {
	t.Helper()
	for releaseIndex, instr := range fn.Instrs {
		if instr.Kind != ir.IRReleaseAllocation || instr.LayoutID != layoutID {
			continue
		}
		branchStart := previousLabelIndex(fn.Instrs, releaseIndex)
		if branchStart < 0 {
			continue
		}
		guardIndex := -1
		guardLabel := -1
		for i := branchStart + 1; i+3 < releaseIndex; i++ {
			if fn.Instrs[i].Kind == ir.IRLoadLocal &&
				fn.Instrs[i+1].Kind == ir.IRConstI32 &&
				fn.Instrs[i+1].Imm == tagValue &&
				fn.Instrs[i+2].Kind == ir.IRCmpEqI32 &&
				fn.Instrs[i+3].Kind == ir.IRJmpIfZero {
				guardIndex = i
				guardLabel = fn.Instrs[i+3].Label
			}
		}
		if guardIndex < 0 {
			continue
		}
		for i := releaseIndex + 1; i < len(fn.Instrs); i++ {
			if fn.Instrs[i].Kind == ir.IRLabel && fn.Instrs[i].Label == guardLabel {
				return
			}
			if fn.Instrs[i].Kind == ir.IRJmp {
				break
			}
		}
	}
	t.Fatalf(
		"%s release %s must be guarded by enum tag == %d inside a catch case branch: %#v",
		fn.Name,
		layoutID,
		tagValue,
		fn.Instrs,
	)
}

func releaseIsInsideLabelToJumpBranch(instrs []ir.IRInstr, releaseIndex int) bool {
	if previousLabelIndex(instrs, releaseIndex) < 0 {
		return false
	}
	for i := releaseIndex + 1; i < len(instrs); i++ {
		switch instrs[i].Kind {
		case ir.IRJmp:
			return true
		case ir.IRLabel:
			return false
		}
	}
	return false
}

func previousLabelIndex(instrs []ir.IRInstr, before int) int {
	for i := before - 1; i >= 0; i-- {
		if instrs[i].Kind == ir.IRLabel {
			return i
		}
	}
	return -1
}

func catchDispatchCaseLabels(fn ir.IRFunc) []int {
	labels := []int(nil)
	for i := 1; i < len(fn.Instrs); i++ {
		instr := fn.Instrs[i]
		if instr.Kind != ir.IRJmp || fn.Instrs[i-1].Kind != ir.IRJmpIfZero {
			continue
		}
		labels = append(labels, instr.Label)
	}
	return labels
}

func assertOwnedReleaseGuardedByLocal(t *testing.T, fn ir.IRFunc, tagLocal int) {
	t.Helper()
	dropIndex := -1
	releaseIndex := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned && dropIndex < 0 {
			dropIndex = i
		}
		if instr.Kind == ir.IRReleaseAllocation && releaseIndex < 0 {
			releaseIndex = i
		}
	}
	if dropIndex < 0 || releaseIndex < 0 {
		t.Fatalf("%s has no owned drop/release: %#v", fn.Name, fn.Instrs)
	}
	guardIndex := -1
	guardLabel := -1
	for i := 0; i+1 < dropIndex; i++ {
		if fn.Instrs[i].Kind == ir.IRLoadLocal &&
			fn.Instrs[i].Local == tagLocal &&
			fn.Instrs[i+1].Kind == ir.IRJmpIfZero {
			guardIndex = i
			guardLabel = fn.Instrs[i+1].Label
			break
		}
	}
	if guardIndex < 0 {
		t.Fatalf(
			"%s owned release is not guarded by local%d tag: %#v",
			fn.Name,
			tagLocal,
			fn.Instrs,
		)
	}
	labelIndex := -1
	for i := releaseIndex + 1; i < len(fn.Instrs); i++ {
		if fn.Instrs[i].Kind == ir.IRLabel && fn.Instrs[i].Label == guardLabel {
			labelIndex = i
			break
		}
	}
	if labelIndex < 0 {
		t.Fatalf(
			"%s owned release guard at %d has no post-release label %d: %#v",
			fn.Name,
			guardIndex,
			guardLabel,
			fn.Instrs,
		)
	}
	if !(guardIndex < dropIndex && dropIndex < releaseIndex && releaseIndex < labelIndex) {
		t.Fatalf(
			("%s owned release guard/drop/release/label order is invalid: gu" +
				"ard=%d drop=%d release=%d label=%d instrs=%#v"),
			fn.Name,
			guardIndex,
			dropIndex,
			releaseIndex,
			labelIndex,
			fn.Instrs,
		)
	}
}

func assertOwnedReleaseGuardedByLocalEq(
	t *testing.T,
	fn ir.IRFunc,
	tagLocal int,
	tagValue int32,
) {
	t.Helper()
	dropIndex := -1
	releaseIndex := -1
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned && dropIndex < 0 {
			dropIndex = i
		}
		if instr.Kind == ir.IRReleaseAllocation && releaseIndex < 0 {
			releaseIndex = i
		}
	}
	if dropIndex < 0 || releaseIndex < 0 {
		t.Fatalf("%s has no owned drop/release: %#v", fn.Name, fn.Instrs)
	}
	guardIndex := -1
	guardLabel := -1
	for i := 0; i+3 < dropIndex; i++ {
		if fn.Instrs[i].Kind == ir.IRLoadLocal &&
			fn.Instrs[i].Local == tagLocal &&
			fn.Instrs[i+1].Kind == ir.IRConstI32 &&
			fn.Instrs[i+1].Imm == tagValue &&
			fn.Instrs[i+2].Kind == ir.IRCmpEqI32 &&
			fn.Instrs[i+3].Kind == ir.IRJmpIfZero {
			guardIndex = i
			guardLabel = fn.Instrs[i+3].Label
			break
		}
	}
	if guardIndex < 0 {
		t.Fatalf(
			"%s owned release is not guarded by local%d == %d tag: %#v",
			fn.Name,
			tagLocal,
			tagValue,
			fn.Instrs,
		)
	}
	labelIndex := -1
	for i := releaseIndex + 1; i < len(fn.Instrs); i++ {
		if fn.Instrs[i].Kind == ir.IRLabel && fn.Instrs[i].Label == guardLabel {
			labelIndex = i
			break
		}
	}
	if labelIndex < 0 {
		t.Fatalf(
			"%s owned release eq guard at %d has no post-release label %d: %#v",
			fn.Name,
			guardIndex,
			guardLabel,
			fn.Instrs,
		)
	}
	if !(guardIndex < dropIndex && dropIndex < releaseIndex && releaseIndex < labelIndex) {
		t.Fatalf(
			("%s owned release eq guard/drop/release/label order is invalid:" +
				" guard=%d drop=%d release=%d label=%d instrs=%#v"),
			fn.Name,
			guardIndex,
			dropIndex,
			releaseIndex,
			labelIndex,
			fn.Instrs,
		)
	}
}
