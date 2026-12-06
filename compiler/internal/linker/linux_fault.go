package linker

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/debuginfo"
	"tetra_language/compiler/internal/faultabi"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

func linuxFaultEntry(objects []*tobj.Object) bool {
	for _, obj := range objects {
		for _, sym := range obj.Symbols {
			if sym.Name == faultabi.Init && obj.Module == "__fault_abi" {
				return true
			}
		}
	}
	return false
}

// Add an init call without changing the startup registers or the process
// argument record. The later entry stub owns the ABI for the program's main.
func prependLinuxFaultEntry(stub []byte) ([]byte, int, int) {
	e := &x64.Emitter{}
	e.PushRax()
	e.PushRdx()
	initAt := e.CallRel32()
	e.PopRdx()
	e.PopRax()
	return append(e.Buf, stub...), len(e.Buf), initAt
}

func bindLinuxFaultEntry(res *linkcore.Result, at int) error {
	return patchLinuxFaultEntry(res.Text, res, at)
}

func patchLinuxFaultEntry(code []byte, res *linkcore.Result, at int) error {
	init, ok := res.Symbols[faultabi.Init]
	if !ok {
		return fmt.Errorf("missing Linux fault handler initializer")
	}
	return x64.PatchRel32(code, at, init)
}

func prependLinuxTrustFaultEntry(stub *runtimeTrustEntryStubV1) int {
	code, delta, initAt := prependLinuxFaultEntry(stub.code)
	stub.code = code
	shift := func(offset *int) {
		if *offset != 0 {
			*offset += delta
		}
	}
	for _, offset := range []*int{
		&stub.mainCallAt, &stub.coordinatorEnterAt, &stub.coordinatorShutdownAt,
		&stub.kernelInitAt, &stub.kernelShutdownAt, &stub.workerAttachAt, &stub.workerDetachAt,
		&stub.profileAddressAt, &stub.configurationAddressAt, &stub.runtimeGlobalAt,
		&stub.domainOpenAt, &stub.domainCloseAt, &stub.privacyContextAt,
	} {
		shift(offset)
	}
	for _, offsets := range [][]int{
		stub.typedOwnerBindAt[:], stub.typedOwnerDigestAt[:], stub.shutdownOwnerBaseAt[:],
	} {
		for i := range offsets {
			shift(&offsets[i])
		}
	}
	return initAt
}

// reserveLinuxTrace places the signal-safe index in mapped read-only data.
// It uses the same symbol lengths and frame rules as .symtab and .eh_frame.
func reserveLinuxTrace(
	res *linkcore.Result, debug *elf.DebugInfo, objects []*tobj.Object, main string,
) error {
	anchor, ok := res.Symbols[faultabi.Index]
	if !ok {
		return fmt.Errorf("missing Linux fault index accessor")
	}
	site := slices.IndexFunc(res.RDataRelocs, func(reloc linkcore.RDataDisp32Reloc) bool {
		return reloc.At == anchor+3 // The index accessor is a RIP-relative LEA.
	})
	if site < 0 {
		return fmt.Errorf("missing Linux fault index relocation")
	}
	data, err := linuxTraceTable(res, debug, objects, main)
	if err != nil {
		return err
	}
	res.RData = append(res.RData, make([]byte, (-len(res.RData))&7)...)
	res.RDataRelocs[site].TargetOff = len(res.RData)
	res.RData = append(res.RData, data...)
	return nil
}

func linuxTraceTable(
	res *linkcore.Result, debug *elf.DebugInfo, objects []*tobj.Object, main string,
) ([]byte, error) {
	origin, ok := res.Symbols[faultabi.Origin]
	if !ok {
		return nil, fmt.Errorf("missing Linux fault text origin")
	}
	if debug == nil {
		var err error
		debug, err = linuxLinkedDebug(objects, res, main, true)
		if err != nil {
			return nil, err
		}
	}
	data, err := linuxTraceRecords(debug, res.Text)
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint64(data[8:], uint64(origin))
	return data, nil
}

func planLinuxTrustTrace(
	objects []*tobj.Object, res *linkcore.Result, main string,
) ([]*tobj.Object, error) {
	data, err := linuxTraceTable(res, nil, objects, main)
	if err != nil {
		return nil, err
	}
	// Materialize the index before the runtime trust plan seals the ordinary
	// input. Text placement is the same because only this object's data grows.
	for i, obj := range objects {
		if obj.Module == "__fault_abi" {
			planned := slices.Clone(objects)
			planned[i] = tobj.CloneObject(obj)
			planned[i].RData = data
			return planned, nil
		}
	}
	return nil, fmt.Errorf("missing Linux fault index object")
}

func linuxTraceRecords(debug *elf.DebugInfo, code []byte) ([]byte, error) {
	if len(code) > math.MaxInt32 {
		return nil, fmt.Errorf("Linux fault index text exceeds displacement range")
	}
	frames := make(map[int]debuginfo.Function, len(debug.Functions))
	for _, fn := range debug.Functions {
		frames[fn.Start] = fn
	}
	var symbols []elf.DebugSymbol
	for _, sym := range debug.Symbols {
		if sym.Start < 0 || sym.Size <= 0 || sym.Start > len(code)-sym.Size {
			continue
		}
		if count := len(symbols); count != 0 && symbols[count-1].Start == sym.Start {
			if fn, found := frames[sym.Start]; sym.Name == "main" || (found && sym.Name == fn.Name) {
				symbols[count-1] = sym
			}
			continue
		}
		symbols = append(symbols, sym)
	}
	if len(symbols) > (math.MaxInt32-faultabi.Records)/faultabi.RowSize {
		return nil, fmt.Errorf("Linux fault index has too many symbols")
	}
	data := make([]byte, faultabi.Records+len(symbols)*faultabi.RowSize)
	binary.LittleEndian.PutUint32(data, faultabi.Magic)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(symbols)))
	binary.LittleEndian.PutUint32(data[16:], uint32(len(code)))
	addText := func(at int, value string) {
		binary.LittleEndian.PutUint32(data[at:], uint32(len(data)))
		binary.LittleEndian.PutUint32(data[at+4:], uint32(len(value)))
		data = append(data, value...)
	}
	for i, label := range faultabi.Labels() {
		addText(24+i*8, label)
	}
	for i, sym := range symbols {
		at := faultabi.Records + i*faultabi.RowSize
		size := sym.Size
		if i+1 < len(symbols) {
			size = min(size, symbols[i+1].Start-sym.Start)
		}
		binary.LittleEndian.PutUint32(data[at:], uint32(sym.Start))
		binary.LittleEndian.PutUint32(data[at+4:], uint32(size))
		addText(at+8, sym.Name)
		fn := frames[sym.Start]
		if fn.PushFrameEnd == 0 && bytes.HasPrefix(code[sym.Start:], []byte{0x55, 0x48, 0x89, 0xe5}) {
			// An ordinary, non-debug build still emits the standard x64 frame.
			fn.PushFrameEnd, fn.SetFrameEnd = 1, 4
		}
		binary.LittleEndian.PutUint32(data[at+16:], uint32(fn.PushFrameEnd))
		binary.LittleEndian.PutUint32(data[at+20:], uint32(fn.SetFrameEnd))
		binary.LittleEndian.PutUint32(data[at+24:], uint32(len(data)))
		binary.LittleEndian.PutUint32(data[at+28:], uint32(len(fn.Epilogues)))
		for _, span := range fn.Epilogues {
			data = binary.LittleEndian.AppendUint32(data, uint32(span.LeaveEnd))
			data = binary.LittleEndian.AppendUint32(data, uint32(span.ReturnEnd))
		}
	}
	return data, nil
}
