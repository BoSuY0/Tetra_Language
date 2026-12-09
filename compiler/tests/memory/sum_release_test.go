package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
)

const sumReleasePacketV1 = `enum Packet:
    case bytes([]u8)
    case empty
`

const calledSumReleaseV1 = `enum R:
    case sent
    case not_sent([]u8)
    case indeterminate([]u8)
func choose(which: Int) -> R uses alloc, mem:
    if which == 0:
        return R.sent
    if which == 1:
        return R.not_sent(make_u8(2))
    return R.indeterminate(make_u8(3))
`

// An enum or supported optional local on the canonical lane owns the leaves
// of the case it was built with. Each shape builds and runs on the v2 lane.
func TestSumReleaseRunsOnV2LaneV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source string }{
		{"enum_scope_end", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    return 0
`},
		{"enum_drop", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    drop(p)
    return 0
`},
		{"enum_match_read", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    match p:
    case Packet.bytes(x):
        return x.len - 2
    case Packet.empty:
        return 1
`},
		{"enum_drop_payloadless_case", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.empty
    drop(p)
    return 0
`},
		{"enum_drop_two_payloads", `enum Pair:
    case bytes([]u8, []u8)
func main() -> Int uses alloc, mem:
    let p: Pair = Pair.bytes(make_u8(1), make_u8(2))
    drop(p)
    return 0
`},
		{"enum_borrowed_by_callee", sumReleasePacketV1 + `func size(p: borrow Packet) -> Int:
    match p:
    case Packet.bytes(x):
        return x.len
    case Packet.empty:
        return 0
func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    let n: Int = size(p)
    drop(p)
    return n - 2
`},
		{"enum_overwrite", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    var p: Packet = Packet.bytes(make_u8(2))
    p = Packet.empty
    p = Packet.bytes(make_u8(3))
    return 0
`},
		{"enum_move_then_drop", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    let q: Packet = p
    drop(q)
    return 0
`},
		{"enum_constructor_source_alias_drop", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let raw: []u8 = make_u8(2)
    let p: Packet = Packet.bytes(raw)
    drop(raw)
    return 0
`},
		{"optional_move_from_local", `func main() -> Int uses alloc, mem:
    var raw: []u8 = make_u8(2)
    raw[0] = 7
    let x: []u8? = raw
    if let y = x:
        return y[0] - 7
    return 1
`},
		{"optional_generic_struct", `struct Box<T>:
    value: T
func main() -> Int uses alloc, mem:
    let x: Box<[]u8>? = Box<[]u8>(value: make_u8(2))
    if let b = x:
        return b.value.len - 2
    return 1
`},
		{"optional_drop_none", `struct Box<T>:
    value: T
func main() -> Int uses alloc, mem:
    let x: Box<[]u8>? = none
    drop(x)
    return 0
`},
		{"optional_birth_by_assignment", `func main() -> Int uses alloc, mem:
    var x: []u8? = none
    x = make_u8(2)
    drop(x)
    return 0
`},
		{"optional_birth_in_branch", `func main() -> Int uses alloc, mem:
    var x: []u8? = none
    let n: Int = 3
    if n > 2:
        x = make_u8(4)
    return 0
`},
		{"optional_drop", `func main() -> Int uses alloc, mem:
    let x: []u8? = make_u8(2)
    drop(x)
    return 0
`},
		{"optional_if_let_read", `func main() -> Int uses alloc, mem:
    let x: []u8? = make_u8(2)
    if let y = x:
        return y.len - 2
    return 1
`},
		{"optional_overwrite_with_none", `func main() -> Int uses alloc, mem:
    var x: []u8? = make_u8(2)
    x = none
    return 0
`},
		{"optional_overwrite_with_some", `func main() -> Int uses alloc, mem:
    var x: []u8? = make_u8(2)
    x = make_u8(3)
    return 0
`},
		// A builtin birth stored straight into the slot, then a branch reset:
		// the guarded slot releases the entry generation only when present.
		{"none_in_one_branch", `func main() -> Int uses alloc, mem:
    var x: []u8? = make_u8(2)
    let n: Int = 3
    if n > 2:
        x = none
    return 0
`},
		{"optional_move_then_overwrite", `func main() -> Int uses alloc, mem:
    var x: []u8? = make_u8(2)
    let y: []u8? = x
    x = none
    drop(y)
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "sum-release-"+test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if got := aggregateExitCodeV1(binaryPath); got != 0 {
				t.Fatalf("exit = %d, want 0", got)
			}
		})
	}
}

// A called sum arrives with the callee's authenticated release descriptor.
// These rows invoke every owning and non-owning runtime arm through each
// supported terminal action.
func TestCalledSumReleaseRunsOnV2LaneV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source string }{
		{"o08_called_optional", `func maybe(flag: Bool) -> []u8? uses alloc, mem:
    if flag:
        return make_u8(2)
    return none
func main() -> Int uses alloc, mem:
    let x: []u8? = maybe(true)
    if let y = x:
        return y.len - 2
    return 1
`},
		{"enum_drop_all_arms", calledSumReleaseV1 + `func run(which: Int) -> Int uses alloc, mem:
    let r: R = choose(which)
    drop(r)
    return 0
func main() -> Int uses alloc, mem:
    return run(0) + run(1) + run(2)
`},
		{"enum_scope_end_all_arms", calledSumReleaseV1 + `func run(which: Int) -> Int uses alloc, mem:
    let r: R = choose(which)
    return 0
func main() -> Int uses alloc, mem:
    return run(0) + run(1) + run(2)
`},
		{"enum_overwrite_and_move", calledSumReleaseV1 + `func main() -> Int uses alloc, mem:
    var r: R = choose(1)
    r = choose(0)
    r = choose(2)
    let moved: R = r
    drop(moved)
    return 0
`},
		{"optional_overwrite_and_move", `func maybe(flag: Bool, n: Int) -> []u8? uses alloc, mem:
    if flag:
        return make_u8(n)
    return none
func main() -> Int uses alloc, mem:
    var x: []u8? = maybe(true, 2)
    x = maybe(false, 3)
    x = maybe(true, 4)
    let y: []u8? = x
    drop(y)
    return 0
`},
		{
			"enum_match_consume_all_arms",
			calledSumReleaseV1 + `func consume(bytes: consume []u8) -> Int uses mem:
    return bytes.len
func run(which: Int) -> Int uses alloc, mem:
    let r: R = choose(which)
    match r:
    case R.sent:
        return 0
    case R.not_sent(bytes):
        return consume(bytes) - 2
    case R.indeterminate(bytes):
        return bytes.len - 3
func main() -> Int uses alloc, mem:
    return run(0) + run(1) + run(2)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(t, "called-sum-"+test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if got := aggregateExitCodeV1(binaryPath); got != 0 {
				t.Fatalf("exit = %d, want 0", got)
			}
		})
	}
}

// The default lane keeps the verdict it had before called-sum release was
// added to the canonical lane. Implicit inspection and scope exit still run;
// explicit ownership operations and pattern consumption stay refused.
func TestCalledSumReleaseDefaultLaneVerdictsV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, source string }{
		{"o08_called_optional", `func maybe(flag: Bool) -> []u8? uses alloc, mem:
    if flag:
        return make_u8(2)
    return none
func main() -> Int uses alloc, mem:
    let x: []u8? = maybe(true)
    if let y = x:
        return y.len - 2
    return 1
`},
		{"enum_scope_end_all_arms", calledSumReleaseV1 + `func run(which: Int) -> Int uses alloc, mem:
    let r: R = choose(which)
    return 0
func main() -> Int uses alloc, mem:
    return run(0) + run(1) + run(2)
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildDefaultLaneSourceV1(
				t, "called-sum-default-"+test.name, test.source,
			)
			if err != nil {
				t.Fatalf("default build: %v", err)
			}
			if got := aggregateExitCodeV1(binaryPath); got != 0 {
				t.Fatalf("default exit = %d, want 0", got)
			}
		})
	}
	for _, test := range []struct{ name, source, want string }{
		{"enum_drop", calledSumReleaseV1 + `func main() -> Int uses alloc, mem:
    let r: R = choose(1)
    drop(r)
    return 0
`, "drop expects an owned value, got 'R'"},
		{"enum_overwrite_and_move", calledSumReleaseV1 + `func main() -> Int uses alloc, mem:
    var r: R = choose(1)
    r = choose(0)
    r = choose(2)
    let moved: R = r
    drop(moved)
    return 0
`, "drop expects an owned value, got 'R'"},
		{
			"enum_match_consume",
			calledSumReleaseV1 + `func consume(bytes: consume []u8) -> Int uses mem:
    return bytes.len
func main() -> Int uses alloc, mem:
    let r: R = choose(1)
    match r:
    case R.sent:
        return 1
    case R.not_sent(bytes):
        return consume(bytes) - 2
    case R.indeterminate(bytes):
        return bytes.len
`,
			"consume parameter of 'consume' requires owned allocation authority for 'bytes'",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildDefaultLaneSourceV1(t, "called-sum-default-"+test.name, test.source)
			if err != nil {
				t.Fatalf("selected V2 default build: %v", err)
			}
			if err := runUnderAddressSpaceCapV1(binaryPath, 1600000); err != nil {
				t.Fatalf("selected V2 default native result: %v", err)
			}
			_, err = buildConditionalConsumeJoinSourceV1(t, "called-sum-legacy-"+test.name,
				test.source, compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("legacy build error = %v, want %q", err, test.want)
			}
		})
	}
}

// Exit status cannot prove a release. Every step allocates six 64 KiB
// payloads that it touches, through each way a sum leaf is born, moved and
// released; the peak resident set stays bounded only if all of them return.
func TestSumReleaseReturnsEveryLeafV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := sumReleasePacketV1 + `func fill() -> []u8 uses alloc, mem:
    var b: []u8 = make_u8(65536)
    var j: Int = 0
    while j < 65536:
        b[j] = 1
        j = j + 4096
    return b
func step(n: Int) -> Int uses alloc, mem:
    let kept: []u8? = fill()
    var x: []u8? = none
    if n > 2:
        x = fill()
    x = fill()
    let moved: []u8? = x
    x = none
    var p: Packet = Packet.bytes(fill())
    p = Packet.empty
    p = Packet.bytes(fill())
    let q: Packet = p
    drop(q)
    return 0
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1500:
        let r: Int = step(3)
        i = i + 1
    return 0
`
	binaryPath, err := buildBlockLocalSource(t, "sum-release-soak", source)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// A leak of every payload would reach about 560 MiB.
	const maxResidentKB = 72 * 1024
	runIsolatedNativeRSSV1(t, "sum release", binaryPath, 0, maxResidentKB)
}

// The run requests 6.29 GB through called enum results while a 4 GB
// address-space cap is active. Every payload touches each 4096-byte page. A
// bounded resident peak therefore proves that runtime-arm guards select one
// release and that no owning arm is silently skipped.
func TestCalledSumReleaseReturnsEveryRuntimeArmV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := `enum BigR:
    case sent
    case not_sent([]u8)
    case indeterminate([]u8)
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = make_u8(65536)
    var index: Int = 0
    while index < 65536:
        bytes[index] = 1
        index = index + 4096
    return bytes
func choose_big(which: Int) -> BigR uses alloc, mem:
    if which == 0:
        return BigR.sent
    if which == 1:
        return BigR.not_sent(fill())
    return BigR.indeterminate(fill())
func consume_big(bytes: consume []u8) -> Int uses mem:
    return bytes[0] - 1
func drop_arm(which: Int) -> Int uses alloc, mem:
    let value: BigR = choose_big(which)
    drop(value)
    return 0
func scope_arm(which: Int) -> Int uses alloc, mem:
    let value: BigR = choose_big(which)
    return 0
func match_arm(which: Int) -> Int uses alloc, mem:
    let value: BigR = choose_big(which)
    match value:
    case BigR.sent:
        return 0
    case BigR.not_sent(bytes):
        return consume_big(bytes)
    case BigR.indeterminate(bytes):
        return bytes[0] - 1
func overwrite_move() -> Int uses alloc, mem:
    var value: BigR = choose_big(1)
    value = choose_big(0)
    value = choose_big(2)
    let moved: BigR = value
    drop(moved)
    return 0
func main() -> Int uses alloc, mem:
    var iteration: Int = 0
    var bad: Int = 0
    while iteration < 24000:
        bad = bad + drop_arm(iteration % 3)
        bad = bad + scope_arm((iteration + 1) % 3)
        bad = bad + match_arm((iteration + 2) % 3)
        bad = bad + overwrite_move()
        iteration = iteration + 1
    return bad
`
	binaryPath, err := buildBlockLocalSource(t, "called-sum-release-soak", source)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	const maxResidentKB = 96 * 1024
	// A fresh test process excludes the compiler's inherited resident pages.
	runIsolatedNativeRSSV1(t, "called-sum release", binaryPath, 4000000, maxResidentKB)
}

func buildSumReleaseErrorV1(t *testing.T, name, source string, v2 bool) error {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, name+".tetra")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		filepath.Join(dir, name),
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: v2},
	)
	return err
}

// A sum is released at most once, only by the frame that owns it, and a
// moved sum no longer owns the leaves it handed over.
func TestSumReleaseBoundariesV1(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, want string }{
		{"called_enum_double_drop", calledSumReleaseV1 + `func main() -> Int uses alloc, mem:
    let r: R = choose(1)
    drop(r)
    drop(r)
    return 0
`, "cannot use consumed value 'r.$case1.payload0'"},
		{"called_enum_read_after_drop", calledSumReleaseV1 + `func main() -> Int uses alloc, mem:
    let r: R = choose(1)
    drop(r)
    match r:
    case R.sent:
        return 1
    case R.not_sent(bytes):
        return bytes.len - 2
    case R.indeterminate(bytes):
        return bytes.len
`, "cannot use consumed value 'bytes.len'"},
		{"double_drop", `func main() -> Int uses alloc, mem:
    let x: []u8? = make_u8(2)
    drop(x)
    drop(x)
    return 0
`, "cannot use consumed value 'x.$elem'"},
		{"use_after_drop", `func main() -> Int uses alloc, mem:
    let x: []u8? = make_u8(2)
    drop(x)
    if let y = x:
        return y.len
    return 0
`, "cannot use consumed value"},
		{
			"drop_of_borrowed_param",
			sumReleasePacketV1 + `func eat(p: borrow Packet) -> Int uses alloc, mem:
    drop(p)
    return 0
func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    return eat(p)
`,
			"drop expects an owned value, got 'Packet'",
		},
		{"drop_after_move", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    let q: Packet = p
    drop(p)
    return 0
`, "cannot use consumed value 'p.$case0.payload0'"},
		{"drop_both_after_move", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    let q: Packet = p
    drop(q)
    drop(p)
    return 0
`, "cannot use consumed value 'p.$case0.payload0'"},
		{
			"enum_constructor_source_alias_read_after_drop",
			sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    var raw: []u8 = make_u8(2)
    raw[0] = 7
    let p: Packet = Packet.bytes(raw)
    drop(raw)
    match p:
    case Packet.bytes(payload):
        return payload[0] - 7
    case Packet.empty:
        return 1
`,
			"used after release",
		},
		{"optional_drop_after_move", `func main() -> Int uses alloc, mem:
    let p: []u8? = make_u8(2)
    let q: []u8? = p
    drop(p)
    return 0
`, "cannot use consumed value 'p.$elem'"},
		// A payload binder of an owned scrutinee may be dropped
		// (sum_payload_move_out_v1_test.go); one of a borrowed scrutinee
		// names an allocation this frame does not own.
		{"drop_of_borrowed_matched_payload", sumReleasePacketV1 + `func look(p: Packet) -> Int
uses alloc, mem:
    match p:
    case Packet.bytes(x):
        drop(x)
        return 0
    case Packet.empty:
        return 1
func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    return look(p)
`, "drop requires owned allocation authority, got '[]u8'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := buildSumReleaseErrorV1(t, test.name, test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("build error = %v, want %q", err, test.want)
			}
		})
	}
}

// The legacy lane has no sum release lifecycle and keeps refusing a whole
// drop of an enum or optional.
func TestSumDropStaysRefusedOnLegacyLaneV1(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, want string }{
		{"enum", sumReleasePacketV1 + `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    drop(p)
    return 0
`, "drop expects an owned value, got 'Packet'"},
		{"optional", `func main() -> Int uses alloc, mem:
    let x: []u8? = make_u8(2)
    drop(x)
    return 0
`, "drop expects an owned value, got '[]u8?'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildConditionalConsumeJoinSourceV1(t, test.name, test.source,
				compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("build error = %v, want %q", err, test.want)
			}
		})
	}
}
