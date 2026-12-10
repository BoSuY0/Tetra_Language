package x64

// Stack operands store one lane per eight-byte slot. Gather their low
// dwords into registers, operate on the packed values, then scatter back.
func (e *Emitter) AVX2PackedI32Stack(op PackedI32Op, left, right int32) {
	e.widePackedI32Stack(op, left, right, 2)
}

func (e *Emitter) AVX512FPackedI32Stack(op PackedI32Op, left, right int32) {
	e.widePackedI32Stack(op, left, right, 4)
}

func (e *Emitter) widePackedI32Stack(op PackedI32Op, left, right int32, chunks byte) {
	wide := chunks == 4
	for dst, base := range []int32{left, right} {
		out := byte(dst)
		e.gatherStackDWords(out, base)
		for chunk := byte(1); chunk < chunks; chunk++ {
			e.gatherStackDWords(2, base+int32(chunk)*32)
			if wide {
				e.insertStackI32Chunk512(out, chunk)
			} else {
				e.insertStackI32Chunk256(out, chunk)
			}
		}
	}
	if wide {
		e.AVX512FPackedI32Binary(op, 0, 0, 1)
	} else {
		e.AVX2PackedI32Binary(op, 0, 0, 1)
	}
	e.zeroStackDWordPadding()
	for chunk := byte(1); chunk < chunks; chunk++ {
		if wide {
			e.extractStackI32Chunk512(chunk)
		} else {
			e.extractStackI32Chunk256(chunk)
		}
		e.scatterStackDWords(2, left+int32(chunk)*32)
	}
	e.scatterStackDWords(0, left)
}
