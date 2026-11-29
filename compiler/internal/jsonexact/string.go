package jsonexact

import (
	"encoding/binary"
	"math/bits"
	"unicode/utf8"
	"unsafe"
)

const hexDigits = "0123456789abcdef"

// plainByte holds the bytes json.Marshal copies into a string as they are:
// ASCII from the space up, without the quote, the backslash, and the three
// characters it escapes for HTML.
var plainByte = func() (plain [256]bool) {
	for value := 0x20; value < utf8.RuneSelf; value++ {
		switch value {
		case '"', '\\', '<', '>', '&':
		default:
			plain[value] = true
		}
	}
	return plain
}()

const (
	everyByte = 0x0101010101010101
	topBits   = 0x8080808080808080
)

// firstChangedByte looks at eight bytes at once. It returns zero when all of
// them are plain. Otherwise the lowest set bit of the result is the top bit
// of the first byte that is not plain; the bits above it mean nothing.
//
// Each test is the usual "is there a zero byte" trick, which can also mark a
// byte above a real match and never one below it.
func firstChangedByte(word uint64) uint64 {
	// A quote and an ampersand differ in one bit, and so do the two angle
	// brackets, so one test finds either of a pair.
	quoteOrAmpersand := (word | everyByte*0x04) ^ everyByte*'&'
	angleBracket := (word | everyByte*0x02) ^ everyByte*'>'
	backslash := word ^ everyByte*'\\'

	changed := word | (word-everyByte*0x20)&^word
	changed |= (quoteOrAmpersand - everyByte) &^ quoteOrAmpersand
	changed |= (angleBracket - everyByte) &^ angleBracket
	changed |= (backslash - everyByte) &^ backslash
	return changed & topBits
}

// appendString appends text the way json.Marshal writes a string: in quotes,
// with the quote, the backslash, control characters, "<", ">", "&", the line
// and paragraph separators escaped, and every byte that is not UTF-8 replaced
// by \ufffd.
func appendString(dst []byte, text string) []byte {
	dst = append(dst, '"')
	raw := unsafe.Slice(unsafe.StringData(text), len(text))
	copied, at := 0, 0
	for at < len(raw) {
		if len(raw)-at >= 8 {
			changed := firstChangedByte(binary.LittleEndian.Uint64(raw[at:]))
			if changed == 0 {
				at += 8
				continue
			}
			at += bits.TrailingZeros64(changed) >> 3
		} else if plainByte[raw[at]] {
			at++
			continue
		}

		// raw[at] is not written as it is, or starts a longer character.
		char := raw[at]
		if char < utf8.RuneSelf {
			dst = append(dst, raw[copied:at]...)
			switch char {
			case '\\', '"':
				dst = append(dst, '\\', char)
			case '\b':
				dst = append(dst, '\\', 'b')
			case '\f':
				dst = append(dst, '\\', 'f')
			case '\n':
				dst = append(dst, '\\', 'n')
			case '\r':
				dst = append(dst, '\\', 'r')
			case '\t':
				dst = append(dst, '\\', 't')
			default:
				dst = append(dst, '\\', 'u', '0', '0', hexDigits[char>>4], hexDigits[char&0xF])
			}
			at++
			copied = at
			continue
		}
		long, size := utf8.DecodeRune(raw[at:])
		switch {
		case long == utf8.RuneError && size == 1:
			dst = append(dst, raw[copied:at]...)
			dst = append(dst, `\ufffd`...)
			at += size
			copied = at
		case long == '\u2028' || long == '\u2029':
			dst = append(dst, raw[copied:at]...)
			dst = append(dst, '\\', 'u', '2', '0', '2', hexDigits[long&0xF])
			at += size
			copied = at
		default:
			at += size
		}
	}
	dst = append(dst, raw[copied:]...)
	return append(dst, '"')
}
