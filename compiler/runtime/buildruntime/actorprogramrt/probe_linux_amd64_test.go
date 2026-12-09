//go:build linux && amd64

package actorprogramrt

import "encoding/binary"

type nativePayloadForTestV2 struct {
	base uint64
	data []byte
}

// The native probes have RX Code and a separate read-only payload segment.
// They do not enable SHSTK or establish production provider provenance.
func nativePayloadELFForTestV2(code, data []byte, dataAddress uint64) []byte {
	return nativeSegmentsELFForTestV2(code, []nativePayloadForTestV2{{dataAddress, data}})
}

func nativeSegmentsELFForTestV2(code []byte, payloads []nativePayloadForTestV2) []byte {
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags  uint32
		offset uint64
		base   uint64
		bytes  uint64
	}
	segments := []segment{{5, 0, 0x400000, uint64(len(image))}}
	for _, payload := range payloads {
		offset := ((len(image) + 4095) &^ 4095) + int(payload.base&4095)
		image = append(image, make([]byte, offset-len(image)+len(payload.data))...)
		copy(image[offset:], payload.data)
		segments = append(segments,
			segment{4, uint64(offset), payload.base, uint64(len(payload.data))})
	}
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], 0x401000)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], uint16(len(segments)))
	for index, segment := range segments {
		ph := image[64+index*56:][:56]
		binary.LittleEndian.PutUint32(ph[0:4], 1)
		binary.LittleEndian.PutUint32(ph[4:8], segment.flags)
		binary.LittleEndian.PutUint64(ph[8:16], segment.offset)
		binary.LittleEndian.PutUint64(ph[16:24], segment.base)
		binary.LittleEndian.PutUint64(ph[24:32], segment.base)
		binary.LittleEndian.PutUint64(ph[32:40], segment.bytes)
		binary.LittleEndian.PutUint64(ph[40:48], segment.bytes)
		binary.LittleEndian.PutUint64(ph[48:56], 4096)
	}
	return image
}
