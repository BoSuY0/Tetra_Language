package memrt

import (
	"errors"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
)

// linuxX64MemoryRemoteDrainSymbol names the hidden private owner drain.
//
// A remote lane is a single-consumer queue whose only consumer is the route
// owner, and the maintenance companion already carries the frozen drain
// algorithm: route and shard authentication, round-robin lane classification
// over the persistent drain cursor, the bounded reclamation quantum and the
// drain epoch. The provider embeds that exact body once under a private symbol
// instead of keeping a second implementation of a frozen contract. Allocate,
// span allocate and worker detach call it so a remote free is reclaimed on the
// owner's next visit, which is what `trim_v2` and `domain_close_v2` need to
// observe zero pending work without a separate maintenance call.
const linuxX64MemoryRemoteDrainSymbol = "__tetra_memrt_remote_drain_v1"

// linuxX64MemoryRemoteDrainMaxItems is the per-call reclamation cap. The
// contract admits one to sixty-four items and the owner-side drain takes the
// whole quantum: it runs only where the caller already holds the registry lock
// and is about to need the reclaimed rows.
const linuxX64MemoryRemoteDrainMaxItems = 64

// addRemoteDrainThunk appends the private drain to obj. The body is
// the maintenance worker entry, so it authenticates the caller's own TLS,
// route and shard before touching a lane and returns WORKER_NOT_ATTACHED
// rather than draining when the caller is not that owner.
func (b memoryProviderBuilder) addRemoteDrainThunk(obj *tobj.Object) (*tobj.Object, error) {
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	// The maintenance body reports a failed reclamation syscall through its own
	// diagnostic, which it addresses as read-only data at offset zero. The
	// provider's read-only data is the frozen lifecycle region set and cannot
	// grow, while its writable data already carries every fatal message, so the
	// string is appended there and the body's relocations are rebased onto it.
	obj.Data = append([]byte(nil), obj.Data...)
	if len(obj.Data) == 0 {
		// A data displacement of zero is the canonical private root load, so
		// the diagnostic must never sit at offset zero.
		return nil, errors.New(
			"memrt remote drain requires the provider fatal messages",
		)
	}
	diagnosticAt := uint32(len(obj.Data))
	obj.Data = append(obj.Data, maintenanceOSErrorDiagnosticV1...)
	firstReloc := len(obj.Relocs)
	ctx := maintenanceRuntimeEmitterV1{e: emitter, relocations: &obj.Relocs, hosted: b.hosted}
	for _, body := range []struct {
		name  string
		emit  func(maintenanceRuntimeEmitterV1) int
		param int
	}{
		{linuxX64MemoryRemoteDrainSymbol, emitMemoryRuntimeWorkerMaintenanceV1, 3},
		{linuxX64MemoryRemoteRouteDrainSymbol, emitMemoryRuntimeRouteDrainV1, 2},
	} {
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name:         body.name,
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(len(emitter.Buf)),
			HasSignature: true,
			ParamSlots:   body.param,
			ReturnSlots:  1,
		})
		obj.Relocs = append(obj.Relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32, At: uint32(body.emit(ctx)),
		})
	}
	for index := firstReloc; index < len(obj.Relocs); index++ {
		if obj.Relocs[index].Kind != tobj.RelocRDataDisp32 {
			continue
		}
		obj.Relocs[index].Kind = tobj.RelocDataDisp32
		obj.Relocs[index].Addend += diagnosticAt
	}
	obj.Code = emitter.Buf
	return obj, nil
}

// emitAllocateDrainRemoteLocked reclaims the calling worker's own remote lane
// while the caller holds the registry lock. The drain itself takes no lock:
// the lane is single-consumer and the owner is the caller.
func emitAllocateDrainRemoteLocked(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	tlsLocal int32,
) {
	e.MovRaxFromRbpDisp(tlsLocal)
	e.MovRdiRax()
	e.MovEsiImm32(linuxX64MemoryRemoteDrainMaxItems)
	e.MovEdxImm32(1)
	at := e.CallRel32()
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32,
		At:   uint32(at),
		Name: linuxX64MemoryRemoteDrainSymbol,
	})
}
