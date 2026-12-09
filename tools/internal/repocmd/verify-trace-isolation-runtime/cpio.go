package command

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

type newcEntry struct {
	Name  string
	Inode uint64
	Mode  uint64
	UID   uint64
	GID   uint64
	Links uint64
	MTime uint64
	Data  []byte
}

func parseRuntimeOverlay(raw []byte) (map[string]newcEntry, error) {
	if len(raw) == 0 || len(raw) > 64<<20 {
		return nil, failRuntime("RUNTIME_OVERLAY_SIZE_INVALID", fmt.Sprint(len(raw)))
	}
	if len(raw)%512 != 0 {
		return nil, failRuntime("RUNTIME_OVERLAY_NEWC_ALIGNMENT", fmt.Sprint(len(raw)))
	}
	expectedOrder := []string{".", "runtime", "runtime/init"}
	for role := 1; role <= 6; role++ {
		expectedOrder = append(expectedOrder, fmt.Sprintf("runtime/role-%d", role))
	}
	entries := make(map[string]newcEntry)
	offset := 0
	trailer := false
	for offset < len(raw) {
		if len(raw)-offset < 110 || string(raw[offset:offset+6]) != "070701" {
			return nil, failRuntime(
				"RUNTIME_OVERLAY_NEWC_INVALID",
				fmt.Sprintf("header at %d", offset),
			)
		}
		fields := make([]uint64, 13)
		for index := range fields {
			text := string(raw[offset+6+index*8 : offset+14+index*8])
			value, err := strconv.ParseUint(text, 16, 32)
			if err != nil || strings.ToUpper(text) != text {
				return nil, failRuntime("RUNTIME_OVERLAY_NEWC_INVALID", "header field")
			}
			fields[index] = value
		}
		nameBytes := int(fields[11])
		fileBytes := int(fields[6])
		if nameBytes < 2 || nameBytes > 256 || fileBytes < 0 || fileBytes > 32<<20 {
			return nil, failRuntime("RUNTIME_OVERLAY_NEWC_BOUNDS", "name or file")
		}
		nameStart := offset + 110
		nameEnd := nameStart + nameBytes
		if nameEnd > len(raw) || raw[nameEnd-1] != 0 ||
			bytes.IndexByte(raw[nameStart:nameEnd-1], 0) >= 0 {
			return nil, failRuntime("RUNTIME_OVERLAY_NEWC_NAME_INVALID", fmt.Sprint(offset))
		}
		name := string(raw[nameStart : nameEnd-1])
		dataStart := align4(nameEnd)
		dataEnd := dataStart + fileBytes
		if dataStart > len(raw) || dataEnd > len(raw) {
			return nil, failRuntime("RUNTIME_OVERLAY_NEWC_TRUNCATED", name)
		}
		next := align4(dataEnd)
		if next > len(raw) || !allRuntimeZero(raw[nameEnd:dataStart]) ||
			!allRuntimeZero(raw[dataEnd:next]) {
			return nil, failRuntime("RUNTIME_OVERLAY_NEWC_PADDING", name)
		}
		if name == "TRAILER!!!" {
			if fileBytes != 0 || trailer || fields[0] != 0 || fields[1] != 0 || fields[2] != 0 ||
				fields[3] != 0 || fields[4] != 1 || fields[5] != 0 || fields[7] != 0 || fields[8] != 0 ||
				fields[9] != 0 || fields[10] != 0 || fields[12] != 0 {
				return nil, failRuntime("RUNTIME_OVERLAY_NEWC_TRAILER", name)
			}
			trailer = true
			if !allRuntimeZero(raw[next:]) {
				return nil, failRuntime("RUNTIME_OVERLAY_NEWC_TRAILING_BYTES", name)
			}
			break
		}
		if trailer || strings.HasPrefix(name, "/") || strings.Contains(name, "..") ||
			strings.ContainsRune(name, '\\') {
			return nil, failRuntime("RUNTIME_OVERLAY_NEWC_NAME_INVALID", name)
		}
		if _, exists := entries[name]; exists {
			return nil, failRuntime("RUNTIME_OVERLAY_NEWC_DUPLICATE", name)
		}
		if len(entries) >= len(expectedOrder) || name != expectedOrder[len(entries)] || fields[0] != uint64(len(entries)) ||
			fields[7] != 0 || fields[8] != 0 || fields[9] != 0 || fields[10] != 0 ||
			fields[12] != 0 {
			return nil, failRuntime("RUNTIME_OVERLAY_NEWC_ORDER_OR_HEADER", name)
		}
		entry := newcEntry{
			Name:  name,
			Inode: fields[0],
			Mode:  fields[1],
			UID:   fields[2],
			GID:   fields[3],
			Links: fields[4],
			MTime: fields[5],
			Data:  append([]byte(nil), raw[dataStart:dataEnd]...),
		}
		entries[name] = entry
		offset = next
	}
	if !trailer {
		return nil, failRuntime("RUNTIME_OVERLAY_NEWC_TRAILER", "absent")
	}
	expected := make(map[string]bool, len(expectedOrder))
	for _, name := range expectedOrder {
		expected[name] = true
	}
	if len(entries) != len(expected) {
		return nil, failRuntime("RUNTIME_OVERLAY_ENTRY_SET", fmt.Sprint(len(entries)))
	}
	for name, entry := range entries {
		if !expected[name] || entry.UID != 0 || entry.GID != 0 || entry.MTime != 0 {
			return nil, failRuntime("RUNTIME_OVERLAY_ENTRY_INVALID", name)
		}
		kind := entry.Mode & 0o170000
		if name == "." || name == "runtime" {
			if kind != 0o040000 || len(entry.Data) != 0 || entry.Mode&0o777 != 0o755 ||
				entry.Links != 2 {
				return nil, failRuntime("RUNTIME_OVERLAY_DIRECTORY_INVALID", name)
			}
		} else if kind != 0o100000 || len(entry.Data) == 0 || entry.Mode&0o777 != 0o555 || entry.Links != 1 {
			return nil, failRuntime("RUNTIME_OVERLAY_EXECUTABLE_INVALID", name)
		}
	}
	return entries, nil
}

func align4(value int) int { return (value + 3) &^ 3 }

func allRuntimeZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}
