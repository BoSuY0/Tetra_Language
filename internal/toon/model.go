package toon

import (
	"encoding/json"
	"fmt"
	"strings"
)

type kind uint8

const (
	nullKind kind = iota
	boolKind
	numberKind
	stringKind
	arrayKind
	objectKind
)

type member struct {
	name  string
	value value
}

type value struct {
	kind   kind
	bool   bool
	number string
	string string
	array  []value
	object []member
}

func (v value) toInterface() any {
	switch v.kind {
	case nullKind:
		return nil
	case boolKind:
		return v.bool
	case numberKind:
		return json.Number(v.number)
	case stringKind:
		return v.string
	case arrayKind:
		out := make([]any, 0, len(v.array))
		for _, item := range v.array {
			out = append(out, item.toInterface())
		}
		return out
	case objectKind:
		out := make(map[string]any, len(v.object))
		for _, item := range v.object {
			out[item.name] = item.value.toInterface()
		}
		return out
	default:
		return nil
	}
}

func appendJSON(dst []byte, v value) ([]byte, error) {
	switch v.kind {
	case nullKind:
		return append(dst, "null"...), nil
	case boolKind:
		if v.bool {
			return append(dst, "true"...), nil
		}
		return append(dst, "false"...), nil
	case numberKind:
		canonical, err := canonicalNumber(v.number)
		if err != nil {
			return nil, err
		}
		return append(dst, canonical...), nil
	case stringKind:
		return appendJSONStringV33(dst, v.string), nil
	case arrayKind:
		dst = append(dst, '[')
		for index, item := range v.array {
			if index > 0 {
				dst = append(dst, ',')
			}
			var err error
			dst, err = appendJSON(dst, item)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, ']'), nil
	case objectKind:
		dst = append(dst, '{')
		for index, item := range v.object {
			if index > 0 {
				dst = append(dst, ',')
			}
			dst = appendJSONStringV33(dst, item.name)
			dst = append(dst, ':')
			var err error
			dst, err = appendJSON(dst, item.value)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, '}'), nil
	default:
		return nil, toonError(CodeUnsupportedValue, 0, 0, "unsupported value kind")
	}
}

func appendJSONStringV33(dst []byte, input string) []byte {
	const hexadecimal = "0123456789abcdef"
	dst = append(dst, '"')
	for _, r := range input {
		switch r {
		case '"', '\\':
			dst = append(dst, '\\', byte(r))
		case '\b':
			dst = append(dst, `\b`...)
		case '\f':
			dst = append(dst, `\f`...)
		case '\n':
			dst = append(dst, `\n`...)
		case '\r':
			dst = append(dst, `\r`...)
		case '\t':
			dst = append(dst, `\t`...)
		default:
			if r < 0x20 {
				dst = append(dst, '\\', 'u', '0', '0', hexadecimal[byte(r)>>4], hexadecimal[byte(r)&0x0f])
			} else {
				dst = append(dst, string(r)...)
			}
		}
	}
	return append(dst, '"')
}

func isPrimitive(v value) bool {
	return v.kind == nullKind || v.kind == boolKind || v.kind == numberKind || v.kind == stringKind
}

func tabularFields(v value) ([]string, bool) {
	if len(v.array) == 0 || v.array[0].kind != objectKind || len(v.array[0].object) == 0 {
		return nil, false
	}
	fields := make([]string, 0, len(v.array[0].object))
	for _, item := range v.array[0].object {
		if !isPrimitive(item.value) {
			return nil, false
		}
		fields = append(fields, item.name)
	}
	for _, item := range v.array[1:] {
		if item.kind != objectKind || len(item.object) != len(fields) {
			return nil, false
		}
		for _, field := range fields {
			found := false
			for _, candidate := range item.object {
				if candidate.name == field && isPrimitive(candidate.value) {
					found = true
					break
				}
			}
			if !found {
				return nil, false
			}
		}
	}
	return fields, true
}

func memberValue(v value, name string) value {
	for _, item := range v.object {
		if item.name == name {
			return item.value
		}
	}
	return value{kind: nullKind}
}

func encodeKey(key string) string {
	if isBareKey(key) {
		return key
	}
	return quoteTOONString(key)
}

func isBareKey(key string) bool {
	if key == "" {
		return false
	}
	for index, r := range key {
		if index == 0 {
			if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
				return false
			}
			continue
		}
		if !(r == '_' || r == '.' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func quoteTOONString(input string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range input {
		switch r {
		case '\\':
			out.WriteString(`\\`)
		case '"':
			out.WriteString(`\"`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if r < 0x20 {
				out.WriteString(fmt.Sprintf(`\u%04x`, r))
			} else {
				out.WriteRune(r)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}
