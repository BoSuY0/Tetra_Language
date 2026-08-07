package surface2frame

import (
	"encoding/binary"
	"fmt"
)

const (
	hostPacketMagic        int32 = 843600724 // "TSH2" little-endian
	hostPacketVersion      int32 = 2
	hostPacketHeaderBytes  int32 = 256
	hostPacketSectionCount int32 = 5
	hostPacketHashKinds          = 3
	hostPacketHashWords          = 8
	sectionMetrics               = 3
	runtimeMetricsBytes          = 48
	runtimeMetricsMagic    int32 = 844383565
)

type RuntimeMetrics struct {
	Generation       int32
	Flags            int32
	FrameBuildMicros int32
	RasterMicros     int32
	AllocationCount  int32
	AllocatedBytes   int32
	InputTimestampMS int32
	InputSerial      int32
	WorkerWakeups    int32
}

type HostFramePacket struct {
	Version                 int32
	WindowID                int32
	Generation              int32
	Width26_6               int32
	Height26_6              int32
	Scale26_6               int32
	AccessibilityGeneration int32
	Sections                [hostPacketSectionCount][]byte
	Hashes                  [hostPacketHashKinds][hostPacketHashWords]int32
	RuntimeMetrics          RuntimeMetrics
}

// DecodeHostPacket validates the flat caller-owned Host ABI v2 packet and
// returns immutable views into packet. The caller must retain packet for the
// complete frame lease and must not mutate it until presentation releases it.
func DecodeHostPacket(packet []byte) (HostFramePacket, error) {
	if len(packet) < int(hostPacketHeaderBytes) || len(packet) > packetMaxBytes {
		return HostFramePacket{}, packetError("host packet size %d is outside [%d,%d]", len(packet), hostPacketHeaderBytes, packetMaxBytes)
	}
	word := func(index int) int32 {
		return int32(binary.LittleEndian.Uint32(packet[index*4:]))
	}
	if word(0) != hostPacketMagic {
		return HostFramePacket{}, packetError("host packet magic is %#x", uint32(word(0)))
	}
	if word(1) != hostPacketVersion {
		return HostFramePacket{}, fmt.Errorf("%w: got host packet %d, want %d", ErrUnsupportedVersion, word(1), hostPacketVersion)
	}
	if word(2) != hostPacketHeaderBytes || word(3) != int32(len(packet)) || word(4) != 0 || word(11) != hostPacketSectionCount || word(12) != 0 {
		return HostFramePacket{}, packetError("host packet header identity is inconsistent")
	}
	if word(5) <= 0 || word(6) <= 0 || word(7) <= 0 || word(8) <= 0 || word(9) <= 0 || word(10) <= 0 {
		return HostFramePacket{}, packetError("host packet ownership or metrics are invalid")
	}
	for index := 48; index < int(hostPacketHeaderBytes/4); index++ {
		if word(index) != 0 {
			return HostFramePacket{}, packetError("host packet reserved word %d is non-zero", index)
		}
	}

	decoded := HostFramePacket{
		Version: word(1), WindowID: word(5), Generation: word(6),
		Width26_6: word(7), Height26_6: word(8), Scale26_6: word(9),
		AccessibilityGeneration: word(10),
	}
	expectedOffset := int(hostPacketHeaderBytes)
	for section := 0; section < int(hostPacketSectionCount); section++ {
		offset := int64(word(13 + section*2))
		length := int64(word(14 + section*2))
		if offset != int64(expectedOffset) || offset%8 != 0 || length < 0 || offset < 0 || offset+length > int64(len(packet)) {
			return HostFramePacket{}, packetError("host section %d offset/length is invalid", section)
		}
		end := int(offset + length)
		decoded.Sections[section] = packet[int(offset):end]
		next := alignHostSection(end)
		if next < end || next > len(packet) {
			return HostFramePacket{}, packetError("host section %d aligned extent is invalid", section)
		}
		for padding := end; padding < next; padding++ {
			if packet[padding] != 0 {
				return HostFramePacket{}, packetError("host section %d padding is non-zero", section)
			}
		}
		expectedOffset = next
	}
	if expectedOffset != len(packet) {
		return HostFramePacket{}, packetError("host packet has trailing or missing bytes")
	}
	if len(decoded.Sections[sectionMetrics]) > 0 {
		metrics, err := decodeRuntimeMetrics(decoded.Sections[sectionMetrics], decoded.Generation)
		if err != nil {
			return HostFramePacket{}, err
		}
		decoded.RuntimeMetrics = metrics
	}
	for kind := range decoded.Hashes {
		for index := range decoded.Hashes[kind] {
			decoded.Hashes[kind][index] = word(24 + kind*hostPacketHashWords + index)
		}
	}
	return decoded, nil
}

func decodeRuntimeMetrics(raw []byte, expectedGeneration int32) (RuntimeMetrics, error) {
	if len(raw) != runtimeMetricsBytes {
		return RuntimeMetrics{}, packetError("runtime metrics size is %d, want %d", len(raw), runtimeMetricsBytes)
	}
	word := func(index int) int32 { return int32(binary.LittleEndian.Uint32(raw[index*4:])) }
	if word(0) != runtimeMetricsMagic || word(1) != hostPacketVersion || word(2) != expectedGeneration ||
		word(2) <= 0 || word(3) < 0 || word(3) > 7 || word(11) != 0 {
		return RuntimeMetrics{}, packetError("runtime metrics identity is invalid")
	}
	for index := 4; index <= 10; index++ {
		if word(index) < 0 {
			return RuntimeMetrics{}, packetError("runtime metrics word %d is negative", index)
		}
	}
	flags := word(3)
	if flags&1 == 0 && (word(4) != 0 || word(5) != 0) ||
		flags&2 == 0 && (word(6) != 0 || word(7) != 0) ||
		flags&4 == 0 && (word(8) != 0 || word(9) != 0) {
		return RuntimeMetrics{}, packetError("runtime metrics contain values without validity flags")
	}
	return RuntimeMetrics{
		Generation: word(2), Flags: word(3), FrameBuildMicros: word(4), RasterMicros: word(5),
		AllocationCount: word(6), AllocatedBytes: word(7), InputTimestampMS: word(8),
		InputSerial: word(9), WorkerWakeups: word(10),
	}, nil
}

func alignHostSection(value int) int {
	if value < 0 || value > int(^uint(0)>>1)-7 {
		return -1
	}
	return (value + 7) &^ 7
}
