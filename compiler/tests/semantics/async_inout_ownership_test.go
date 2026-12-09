package compiler_test

import (
	"testing"
)

func TestAsyncRejectBorrowedEscapeViaCrossModuleTryAwaitInoutAssignment(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_inout_base.t4": `module lib.ownership_async_inout_base

pub enum AsyncErr:
    case failed

pub async func producer(x: borrow ptr) -> ptr throws AsyncErr:
    return x
`,
		"app/main.t4": `module app.main
import lib.ownership_async_inout_base as base

async func caller(x: borrow ptr, out: inout ptr) -> Int throws base.AsyncErr:
    out = try await base.producer(x)
    return 0

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitInoutAssignment(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_inout_base_await.t4": `module lib.ownership_async_inout_base_await

pub async func producer(x: borrow ptr) -> ptr:
    return x
`,
		"app/main.t4": `module app.main
import lib.ownership_async_inout_base_await as base

async func caller(x: borrow ptr, out: inout ptr) -> Int:
    out = await base.producer(x)
    return 0

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitCallbackInout(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_callback_base_await.t4": `module lib.ownership_async_callback_base_await

pub async func producer(x: borrow ptr) -> ptr:
    return x

pub async func relay(x: borrow ptr, cb: fn(inout ptr) -> Int) -> Int:
    let value: ptr = await producer(x)
    return cb(value)
`,
		"app/main.t4": `module app.main
import lib.ownership_async_callback_base_await as base

async func caller(x: borrow ptr, cb: fn(inout ptr) -> Int) -> Int:
    return await base.relay(x, cb)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleRelayAwaitEnumPayloadCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_relay_base_await.t4": `module lib.ownership_async_relay_base_await

pub enum Holder:
    case some(fn(inout ptr) -> Int)
    case empty

pub async func producer(x: borrow ptr) -> ptr:
    return x

pub async func relay(x: borrow ptr, h: Holder) -> Int:
    let value: ptr = await producer(x)
    match h:
    case Holder.some(cb):
        return cb(value)
    case Holder.empty:
        return 0
`,
		"app/main.t4": `module app.main
import lib.ownership_async_relay_base_await as base

async func caller(x: borrow ptr, h: base.Holder) -> Int:
    return await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleRelayTryAwaitEnumPayloadCallbackInoutWithThrows(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_relay_base_throws_" +
			"await.t4"): (("module lib.ownership_async_relay_base_" +
			"throws_await\n\npub enum") +
			" AsyncErr:\n    case failed\n\npub enum Holder:\n    case some" +
			"(fn(inout ptr) -> Int)\n    case empty\n\npub async func produ" +
			"cer(x: borrow ptr) -> ptr throws AsyncErr:\n    return x\n\npu" +
			"b async func relay(x: borrow ptr, h: Holder) -> Int throws Asy" +
			"ncErr:\n    let value: ptr = try await producer(x)\n    match " +
			"h:\n    case Holder.some(cb):\n        return cb(value)\n    c" +
			"ase Holder.empty:\n        return 0\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_relay_base_throws_await as base

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleRelayTryAwaitOptionalEnumPayloadCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_relay_optional_pay" +
			"load_await.t4"): (("module lib.ownership_async_relay_optio" +
			"nal_payload_await\n\npub") +
			" enum AsyncErr:\n    case failed\n\npub struct Box:\n    value" +
			": ptr?\n\npub enum Holder:\n    case some(fn(inout ptr?) -> In" +
			"t)\n    case empty\n\npub async func producer(x: borrow ptr) -" +
			"> Box throws AsyncErr:\n    return Box { value: x }\n\npub asy" +
			"nc func relay(x: borrow ptr, h: Holder) -> Int throws AsyncErr" +
			":\n    let produced: Box = try await producer(x)\n    let valu" +
			"e: ptr? = produced.value\n    match h:\n    case Holder.some(c" +
			"b):\n        return cb(value)\n    case Holder.empty:\n       " +
			" return 0\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_relay_optional_payload_await as base

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleTryAwaitEnumPayloadCallbackInoutChain(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_relay_chain_base.t4": `module lib.ownership_async_relay_chain_base

pub enum AsyncErr:
    case failed

pub enum Holder:
    case some(fn(inout ptr) -> Int)
    case empty

pub async func producer(x: borrow ptr) -> ptr throws AsyncErr:
    return x

pub async func relay(x: borrow ptr, h: Holder) -> Int throws AsyncErr:
    let value: ptr = try await producer(x)
    match h:
    case Holder.some(cb):
        return cb(value)
    case Holder.empty:
        return 0
`,
		"lib/ownership_async_relay_chain_mid.t4": `module lib.ownership_async_relay_chain_mid
import lib.ownership_async_relay_chain_base as base

pub async func relay(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await base.relay(x, h)
`,
		"app/main.t4": `module app.main
import lib.ownership_async_relay_chain_base as base
import lib.ownership_async_relay_chain_mid as mid

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await mid.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitEnumPayloadCallbackInoutChain(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_relay_chain_base_n" +
			"o_throw.t4"): (("module lib.ownership_async_relay_chain" +
			"_base_no_throw\n\npub en") +
			"um Holder:\n    case some(fn(inout ptr) -> Int)\n    case empt" +
			"y\n\npub async func producer(x: borrow ptr) -> ptr:\n    retur" +
			"n x\n\npub async func relay(x: borrow ptr, h: Holder) -> Int:" +
			"\n    let value: ptr = await producer(x)\n    match h:\n    ca" +
			"se Holder.some(cb):\n        return cb(value)\n    case Holder" +
			".empty:\n        return 0\n"),
		("lib/ownership_async_relay_chain_mid_no" +
			"_throw.t4"): (("module lib.ownership_async_relay_chain" +
			"_mid_no_throw\nimport li") +
			"b.ownership_async_relay_chain_base_no_throw as base\n\npub asy" +
			"nc func relay(x: borrow ptr, h: base.Holder) -> Int:\n    retu" +
			"rn await base.relay(x, h)\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_relay_chain_base_no_throw as base
import lib.ownership_async_relay_chain_mid_no_throw as mid

async func caller(x: borrow ptr, h: base.Holder) -> Int:
    return await mid.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitOptionalEnumPayloadCallbackInoutChain(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_relay_chain_option" +
			"al_base.t4"): (("module lib.ownership_async_relay_chain" +
			"_optional_base\n\npub en") +
			"um AsyncErr:\n    case failed\n\npub struct Box:\n    value: p" +
			"tr?\n\npub enum Holder:\n    case some(fn(inout ptr?) -> Int)" +
			"\n    case empty\n\npub async func producer(x: borrow ptr) -> " +
			"Box throws AsyncErr:\n    return Box { value: x }\n\npub async" +
			" func relay(x: borrow ptr, h: Holder) -> Int throws AsyncErr:" +
			"\n    let produced: Box = try await producer(x)\n    let value" +
			": ptr? = produced.value\n    match h:\n    case Holder.some(cb" +
			"):\n        return cb(value)\n    case Holder.empty:\n        " +
			"return 0\n"),
		("lib/ownership_async_relay_chain_option" +
			"al_mid.t4"): (("module lib.ownership_async_relay_chain" +
			"_optional_mid\nimport li") +
			"b.ownership_async_relay_chain_optional_base as base\n\npub asy" +
			"nc func relay(x: borrow ptr, h: base.Holder) -> Int throws bas" +
			"e.AsyncErr:\n    return try await base.relay(x, h)\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_relay_chain_optional_base as base
import lib.ownership_async_relay_chain_optional_mid as mid

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await mid.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitStructFieldCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_callback_struct_await.t4": `module lib.ownership_async_callback_struct_await

pub struct Holder:
    cb: fn(inout ptr) -> Int

pub async func producer(x: borrow ptr) -> ptr:
    return x

pub async func relay(x: borrow ptr, h: Holder) -> Int:
    let value: ptr = await producer(x)
    return h.cb(value)
`,
		"app/main.t4": `module app.main
import lib.ownership_async_callback_struct_await as base

async func caller(x: borrow ptr, h: base.Holder) -> Int:
    return await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitOptionalStructFieldCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_callback_struct_op" +
			"tional_await.t4"): (("module lib.ownership_async_callback_st" +
			"ruct_optional_await\n\np") +
			"ub struct Box:\n    value: ptr?\n\npub struct Holder:\n    cb:" +
			" fn(inout ptr) -> Int\n\npub async func producer(x: borrow ptr" +
			") -> Box:\n    return Box { value: x }\n\npub async func relay" +
			"(x: borrow ptr, h: Holder) -> Int:\n    let produced: Box = aw" +
			"ait producer(x)\n    let value: ptr? = produced.value\n    mat" +
			"ch value:\n    case some(raw):\n        return h.cb(raw)\n    " +
			"case none:\n        return 0\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_callback_struct_optional_await as base

async func caller(x: borrow ptr, h: base.Holder) -> Int:
    return await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitEnumPayloadCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_callback_enum_await.t4": `module lib.ownership_async_callback_enum_await

pub enum Holder:
    case some(fn(inout ptr) -> Int)
    case empty

pub async func producer(x: borrow ptr) -> ptr:
    return x

pub async func relay(x: borrow ptr, h: Holder) -> Int:
    let value: ptr = await producer(x)
    match h:
    case Holder.some(cb):
        return cb(value)
    case Holder.empty:
        return 0
`,
		"app/main.t4": `module app.main
import lib.ownership_async_callback_enum_await as base

async func caller(x: borrow ptr, h: base.Holder) -> Int:
    return await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitOptionalEnumPayloadCallbackInoutChainNoThrow(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_relay_chain_option" +
			"al_base_no_throw.t4"): (("module lib.ownership_async_relay_chain" +
			"_optional_base_no_throw") +
			"\n\npub struct Box:\n    value: ptr?\n\npub enum Holder:\n    " +
			"case some(fn(inout ptr?) -> Int)\n    case empty\n\npub async " +
			"func producer(x: borrow ptr) -> Box:\n    return Box { value: " +
			"x }\n\npub async func relay(x: borrow ptr, h: Holder) -> Int:" +
			"\n    let produced: Box = await producer(x)\n    let value: pt" +
			"r? = produced.value\n    match h:\n    case Holder.some(cb):\n" +
			"        return cb(value)\n    case Holder.empty:\n        retu" +
			"rn 0\n"),
		("lib/ownership_async_relay_chain_option" +
			"al_mid_no_throw.t4"): (("module lib.ownership_async_relay_chain" +
			"_optional_mid_no_throw\n") +
			"import lib.ownership_async_relay_chain_optional_base_no_throw " +
			"as base\n\npub async func relay(x: borrow ptr, h: base.Holder)" +
			" -> Int:\n    return await base.relay(x, h)\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_relay_chain_optional_base_no_throw as base
import lib.ownership_async_relay_chain_optional_mid_no_throw as mid

async func caller(x: borrow ptr, h: base.Holder) -> Int:
    return await mid.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleAwaitStructFieldCallbackInoutChain(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_callback_struct_ch" +
			"ain_base.t4"): (("module lib.ownership_async_callback_st" +
			"ruct_chain_base\n\npub s") +
			"truct Holder:\n    cb: fn(inout ptr) -> Int\n\npub async func " +
			"producer(x: borrow ptr) -> ptr:\n    return x\n\npub async fun" +
			"c relay(x: borrow ptr, h: Holder) -> Int:\n    let value: ptr " +
			"= await producer(x)\n    return h.cb(value)\n"),
		("lib/ownership_async_callback_struct_ch" +
			"ain_mid.t4"): (("module lib.ownership_async_callback_st" +
			"ruct_chain_mid\nimport l") +
			"ib.ownership_async_callback_struct_chain_base as base\n\npub a" +
			"sync func relay(x: borrow ptr, h: base.Holder) -> Int:\n    re" +
			"turn await base.relay(x, h)\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_callback_struct_chain_base as base
import lib.ownership_async_callback_struct_chain_mid as mid

async func caller(x: borrow ptr, h: base.Holder) -> Int:
    return await mid.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleRelayTryAwaitInoutAssignment(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_inout_base.t4": `module lib.ownership_async_inout_base

pub enum AsyncErr:
    case failed

pub async func producer(x: borrow ptr) -> ptr throws AsyncErr:
    return x
`,
		"lib/ownership_async_inout_relay.t4": `module lib.ownership_async_inout_relay
import lib.ownership_async_inout_base as base

pub async func relay(x: borrow ptr, out: inout ptr) -> Int throws base.AsyncErr:
    out = try await base.producer(x)
    return 0
`,
		"app/main.t4": `module app.main
import lib.ownership_async_inout_base as base
import lib.ownership_async_inout_relay as relay

async func caller(x: borrow ptr, out: inout ptr) -> Int throws base.AsyncErr:
    return try await relay.relay(x, out)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleTryAwaitStructFieldCallbackInoutChain(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_relay_struct_chain" +
			"_base.t4"): (("module lib.ownership_async_relay_struc" +
			"t_chain_base\n\npub enum") +
			" AsyncErr:\n    case failed\n\npub struct Holder:\n    cb: fn(" +
			"inout ptr) -> Int\n\npub async func producer(x: borrow ptr) ->" +
			" ptr throws AsyncErr:\n    return x\n\npub async func relay(x:" +
			" borrow ptr, h: Holder) -> Int throws AsyncErr:\n    let value" +
			": ptr = try await producer(x)\n    return h.cb(value)\n"),
		("lib/ownership_async_relay_struct_chain" +
			"_mid.t4"): (("module lib.ownership_async_relay_struc" +
			"t_chain_mid\nimport lib.") +
			"ownership_async_relay_struct_chain_base as base\n\npub async f" +
			"unc relay(x: borrow ptr, h: base.Holder) -> Int throws base.As" +
			"yncErr:\n    return try await base.relay(x, h)\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_relay_struct_chain_base as base
import lib.ownership_async_relay_struct_chain_mid as mid

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await mid.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleTryAwaitCallbackInout(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_callback_base.t4": `module lib.ownership_async_callback_base

pub enum AsyncErr:
    case failed

pub async func producer(x: borrow ptr) -> ptr throws AsyncErr:
    return x

pub async func relay(x: borrow ptr, cb: fn(inout ptr) -> Int) -> Int throws AsyncErr:
    let value: ptr = try await producer(x)
    return cb(value)
`,
		"app/main.t4": `module app.main
import lib.ownership_async_callback_base as base

async func caller(x: borrow ptr, cb: fn(inout ptr) -> Int) -> Int throws base.AsyncErr:
    return try await base.relay(x, cb)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleTryAwaitStructFieldCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_callback_struct.t4": `module lib.ownership_async_callback_struct

pub enum AsyncErr:
    case failed

pub struct Holder:
    cb: fn(inout ptr) -> Int

pub async func producer(x: borrow ptr) -> ptr throws AsyncErr:
    return x

pub async func relay(x: borrow ptr, h: Holder) -> Int throws AsyncErr:
    let value: ptr = try await producer(x)
    return h.cb(value)
`,
		"app/main.t4": `module app.main
import lib.ownership_async_callback_struct as base

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleTryAwaitOptionalStructFieldCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		("lib/ownership_async_callback_struct_op" +
			"tional.t4"): (("module lib.ownership_async_callback_st" +
			"ruct_optional\n\npub enu") +
			"m AsyncErr:\n    case failed\n\npub struct Holder:\n    cb: fn" +
			"(inout ptr) -> Int\n\npub struct Box:\n    value: ptr?\n\npub " +
			"async func producer(x: borrow ptr) -> Box throws AsyncErr:\n  " +
			"  return Box { value: x }\n\npub async func relay(x: borrow pt" +
			"r, h: Holder) -> Int throws AsyncErr:\n    let value: Box = tr" +
			"y await producer(x)\n    match value.value:\n    case some(raw" +
			"):\n        return h.cb(raw)\n    case none:\n        return 0" +
			"\n"),
		"app/main.t4": `module app.main
import lib.ownership_async_callback_struct_optional as base

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}

func TestAsyncRejectBorrowedEscapeViaCrossModuleTryAwaitEnumPayloadCallbackInout(
	t *testing.T,
) {
	t.Parallel()
	files := map[string]string{
		"lib/ownership_async_callback_enum.t4": `module lib.ownership_async_callback_enum

pub enum AsyncErr:
    case failed

pub enum Holder:
    case some(fn(inout ptr) -> Int)
    case empty

pub async func producer(x: borrow ptr) -> ptr throws AsyncErr:
    return x

pub async func relay(x: borrow ptr, h: Holder) -> Int throws AsyncErr:
    let value: ptr = try await producer(x)
    match h:
    case Holder.some(cb):
        return cb(value)
    case Holder.empty:
        return 0
`,
		"app/main.t4": `module app.main
import lib.ownership_async_callback_enum as base

async func caller(x: borrow ptr, h: base.Holder) -> Int throws base.AsyncErr:
    return try await base.relay(x, h)

func main() -> Int:
    return 0
`,
	}

	requireCheckWorldFilesErrorContains(
		t,
		files,
		"app/main.t4",
		"borrowed local 'x' cannot escape via return",
	)
}
