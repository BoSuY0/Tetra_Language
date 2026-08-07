package surface2frame

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestDecodeHostPacketV2OwnsValidatedSectionsAndHashes(t *testing.T) {
	sections := [][]byte{{11, 12, 13}, {21, 22, 23, 24, 25}, {31, 32, 33, 34, 35, 36, 37, 38}, makeRuntimeMetricsFixture(70), {51, 52}}
	packet := makeHostPacketFixture(sections)
	decoded, err := DecodeHostPacket(packet)
	if err != nil {
		t.Fatalf("DecodeHostPacket: %v", err)
	}
	if decoded.Version != 2 || decoded.WindowID != 9 || decoded.Generation != 70 || decoded.Scale26_6 != 80 || decoded.AccessibilityGeneration != 71 {
		t.Fatalf("host metadata = %#v", decoded)
	}
	for i, want := range sections {
		if string(decoded.Sections[i]) != string(want) {
			t.Fatalf("section %d = %v, want %v", i, decoded.Sections[i], want)
		}
	}
	if decoded.Hashes[0][0] != 1000 || decoded.Hashes[1][7] != 1015 || decoded.Hashes[2][7] != 1023 {
		t.Fatalf("hashes were not lossless: %#v", decoded.Hashes)
	}
	if decoded.RuntimeMetrics.Generation != 70 || decoded.RuntimeMetrics.FrameBuildMicros != 4200 || decoded.RuntimeMetrics.RasterMicros != 1700 || decoded.RuntimeMetrics.AllocationCount != 4 || decoded.RuntimeMetrics.AllocatedBytes != 8192 || decoded.RuntimeMetrics.InputTimestampMS != 700 || decoded.RuntimeMetrics.InputSerial != 33 || decoded.RuntimeMetrics.WorkerWakeups != 2 {
		t.Fatalf("runtime metrics = %#v", decoded.RuntimeMetrics)
	}

	t.Run("overlap fixed header", func(t *testing.T) {
		bad := append([]byte(nil), packet...)
		binary.LittleEndian.PutUint32(bad[52:], 0)
		_, err := DecodeHostPacket(bad)
		if !errors.Is(err, ErrMalformedPacket) {
			t.Fatalf("overlap error = %v", err)
		}
	})
	t.Run("trailing byte", func(t *testing.T) {
		_, err := DecodeHostPacket(append(append([]byte(nil), packet...), 0))
		if !errors.Is(err, ErrMalformedPacket) {
			t.Fatalf("trailing-byte error = %v", err)
		}
	})
	t.Run("metrics generation", func(t *testing.T) {
		bad := append([]byte(nil), packet...)
		offset := binary.LittleEndian.Uint32(bad[(13+sectionMetrics*2)*4:])
		binary.LittleEndian.PutUint32(bad[int(offset)+8:], 71)
		_, err := DecodeHostPacket(bad)
		if !errors.Is(err, ErrMalformedPacket) {
			t.Fatalf("metrics generation error = %v", err)
		}
	})
}

func makeRuntimeMetricsFixture(generation int32) []byte {
	metrics := make([]byte, 48)
	values := []uint32{844383565, 2, uint32(generation), 7, 4200, 1700, 4, 8192, 700, 33, 2, 0}
	for index, value := range values {
		binary.LittleEndian.PutUint32(metrics[index*4:], value)
	}
	return metrics
}

func makeHostPacketFixture(sections [][]byte) []byte {
	packet := make([]byte, 256)
	put := func(word int, value int32) { binary.LittleEndian.PutUint32(packet[word*4:], uint32(value)) }
	put(0, hostPacketMagic)
	put(1, hostPacketVersion)
	put(2, hostPacketHeaderBytes)
	put(4, 0)
	put(5, 9)
	put(6, 70)
	put(7, 8192)
	put(8, 5120)
	put(9, 80)
	put(10, 71)
	put(11, hostPacketSectionCount)
	for i, section := range sections {
		offset := len(packet)
		put(13+i*2, int32(offset))
		put(14+i*2, int32(len(section)))
		packet = append(packet, section...)
		for len(packet)%8 != 0 {
			packet = append(packet, 0)
		}
	}
	for i := 0; i < 24; i++ {
		put(24+i, int32(1000+i))
	}
	put(3, int32(len(packet)))
	return packet
}
