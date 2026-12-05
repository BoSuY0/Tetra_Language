package x64

import "tetra_language/compiler/internal/debuginfo"

func (e *Emitter) StartDebugFunction(name string, source *debuginfo.Source) {
	e.DebugFunction = &debuginfo.Function{Name: name, Source: source, Start: len(e.Buf)}
}

func (e *Emitter) EndDebugFunction() debuginfo.Function {
	f := *e.DebugFunction
	if f.Size == 0 {
		f.Size = len(e.Buf) - f.Start
	}
	e.DebugFunction = nil
	return f
}

func (e *Emitter) NoteDebugLine(start int, at debuginfo.Position) {
	f := e.DebugFunction
	if f == nil || f.Source == nil || start >= len(e.Buf) || at.File == "" || at.Line < 1 {
		return
	}
	if n := len(f.Lines); n == 0 || f.Lines[n-1].At != at {
		f.Lines = append(f.Lines, debuginfo.Line{PC: start - f.Start, At: at})
	}
}

// PushDebugFrame is the standard x64 frame setup. Frame notes describe real
// machine boundaries, including prefixes and any alternative instruction sizes.
func (e *Emitter) PushDebugFrame() {
	e.PushRbp()
	if f := e.DebugFunction; f != nil {
		f.PushFrameEnd = len(e.Buf) - f.Start
	}
	e.MovRbpRsp()
	if f := e.DebugFunction; f != nil {
		f.SetFrameEnd = len(e.Buf) - f.Start
	}
}

func (e *Emitter) NoteDebugSave(machineRegister byte, rbpOffset int) {
	if f := e.DebugFunction; f != nil {
		// DWARF uses a different order for the first eight registers.
		reg := machineRegister
		if reg < 8 {
			reg = [...]byte{0, 2, 1, 3, 7, 6, 4, 5}[reg]
		}
		f.Saves = append(f.Saves, debuginfo.Save{
			PC: len(e.Buf) - f.Start, Register: reg, Offset: rbpOffset - 16,
		})
	}
}

func (e *Emitter) ReturnDebugFrame() {
	e.Leave()
	leaveEnd := len(e.Buf)
	e.Ret()
	if f := e.DebugFunction; f != nil {
		f.Epilogues = append(f.Epilogues, debuginfo.Epilogue{
			LeaveEnd: leaveEnd - f.Start, ReturnEnd: len(e.Buf) - f.Start,
		})
	}
}
