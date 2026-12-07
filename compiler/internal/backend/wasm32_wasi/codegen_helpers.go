package wasm32_wasi

import (
	"bytes"

	"tetra_language/compiler/internal/backend/wasmcore"
)

func compileStartFunction(mainFuncIdx uint32, procExitImport int) []byte {
	var body bytes.Buffer
	wasmcore.WriteULEB(&body, 1)
	wasmcore.WriteULEB(&body, 1)
	body.WriteByte(0x7f) // local i32 rc

	body.WriteByte(0x10) // call main
	wasmcore.WriteULEB(&body, mainFuncIdx)
	body.WriteByte(0x21) // local.set 0
	wasmcore.WriteULEB(&body, 0)
	body.WriteByte(0x20) // local.get 0
	wasmcore.WriteULEB(&body, 0)
	body.WriteByte(0x10) // call proc_exit
	wasmcore.WriteULEB(&body, uint32(procExitImport))
	body.WriteByte(0x00) // unreachable
	body.WriteByte(0x0b) // end
	return body.Bytes()
}

func emitWrite(body *bytes.Buffer, tempPtr, tempLen, fdWriteImport uint32) {
	body.WriteByte(0x21)
	wasmcore.WriteULEB(body, tempLen)
	body.WriteByte(0x21)
	wasmcore.WriteULEB(body, tempPtr)
	wasmcore.WriteI32Const(body, int32(iovecAddr))
	body.WriteByte(0x20)
	wasmcore.WriteULEB(body, tempPtr)
	body.WriteByte(0x36)
	wasmcore.WriteULEB(body, 2)
	wasmcore.WriteULEB(body, 0)
	wasmcore.WriteI32Const(body, int32(iovecAddr+4))
	body.WriteByte(0x20)
	wasmcore.WriteULEB(body, tempLen)
	body.WriteByte(0x36)
	wasmcore.WriteULEB(body, 2)
	wasmcore.WriteULEB(body, 0)
	wasmcore.WriteI32Const(body, 1)
	wasmcore.WriteI32Const(body, int32(iovecAddr))
	wasmcore.WriteI32Const(body, 1)
	wasmcore.WriteI32Const(body, int32(nwrittenPtr))
	body.WriteByte(0x10)
	wasmcore.WriteULEB(body, fdWriteImport)
	body.WriteByte(0x1a) // drop errno
}
