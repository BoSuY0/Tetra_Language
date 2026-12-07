package wasm32_wasi

import (
	"bytes"

	"tetra_language/compiler/internal/backend/wasmcore"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const wasiExitSymbol = "__tetra_wasi_proc_exit"

func scalarTrapFunction() Function {
	contract := runtimeabi.ScalarTrapContractV1()
	const unknown, exit = 1, 2
	return Function{
		Name: contract.Symbol, ParamSlots: 1, LocalSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: int32(contract.IntegerDivideByZeroCode)},
			{Kind: ir.IRCmpEqI32},
			{Kind: ir.IRJmpIfZero, Label: unknown},
			{Kind: ir.IRStrLit, Str: contract.IntegerDivideByZeroDiagnostic},
			{Kind: ir.IRWrite},
			{Kind: ir.IRJmp, Label: exit},
			{Kind: ir.IRLabel, Label: unknown},
			{Kind: ir.IRStrLit, Str: contract.UnknownCodeDiagnostic},
			{Kind: ir.IRWrite},
			{Kind: ir.IRLabel, Label: exit},
			{Kind: ir.IRConstI32, Imm: int32(contract.ExitEquivalent)},
			{Kind: ir.IRCall, Name: wasiExitSymbol, ArgSlots: 1},
			{Kind: ir.IRTrap},
		},
	}
}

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

func emitWrite(body *bytes.Buffer, tempPtr, tempLen, fdWriteImport uint32, fd int32) {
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
	wasmcore.WriteI32Const(body, fd)
	wasmcore.WriteI32Const(body, int32(iovecAddr))
	wasmcore.WriteI32Const(body, 1)
	wasmcore.WriteI32Const(body, int32(nwrittenPtr))
	body.WriteByte(0x10)
	wasmcore.WriteULEB(body, fdWriteImport)
	body.WriteByte(0x1a) // drop errno
}
