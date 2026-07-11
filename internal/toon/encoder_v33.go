package toon

import (
	"fmt"
	"regexp"
	"strings"
)

var numericLikePattern = regexp.MustCompile(`^-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?$`)
var identifierSegmentPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func encodeDocumentV33(v value, opts EncoderOptions) ([]byte, error) {
	opts = normalizeEncoderOptions(opts)
	if err := validateEncoderOptions(opts); err != nil {
		return nil, err
	}
	lines, err := encodeValueV33(v, nil, 0, opts)
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		if opts.Limits.MaxLineBytes > 0 && len(line) > opts.Limits.MaxLineBytes {
			return nil, toonError(CodeLimitLine, 0, 0, "maximum output line size exceeded")
		}
	}
	out := []byte(strings.Join(lines, "\n"))
	if opts.Limits.MaxOutputBytes > 0 && len(out) > opts.Limits.MaxOutputBytes {
		return nil, toonError(CodeLimitOutput, 0, 0, "maximum output size exceeded")
	}
	return out, nil
}

func encodeValueV33(v value, key *string, depth int, opts EncoderOptions) ([]string, error) {
	if opts.Limits.MaxDepth > 0 && depth > opts.Limits.MaxDepth {
		return nil, toonError(CodeLimitDepth, 0, 0, "maximum TOON depth exceeded")
	}
	indent := indentV33(depth, opts)
	switch v.kind {
	case nullKind, boolKind, numberKind, stringKind:
		primitive, err := encodePrimitiveV33(v, rune(opts.Delimiter))
		if err != nil {
			return nil, err
		}
		if key == nil {
			return []string{primitive}, nil
		}
		return []string{indent + encodeKey(*key) + ": " + primitive}, nil
	case objectKind:
		if opts.Limits.MaxObjectKeys > 0 && len(v.object) > opts.Limits.MaxObjectKeys {
			return nil, toonError(CodeLimitObjectKeys, 0, 0, "maximum object keys exceeded")
		}
		lines := make([]string, 0)
		if key != nil {
			lines = append(lines, indent+encodeKey(*key)+":")
			depth++
		}
		members := foldedMembersV33(v.object, opts)
		for index := range members {
			member := &members[index]
			childOpts := opts
			if member.disableNestedFolding {
				childOpts.KeyFolding = KeyFoldingOff
			}
			child, err := encodeValueV33(member.value, &member.name, depth, childOpts)
			if err != nil {
				return nil, err
			}
			lines = append(lines, child...)
		}
		return lines, nil
	case arrayKind:
		return encodeArrayV33(v, key, depth, opts)
	default:
		return nil, toonError(CodeUnsupportedValue, 0, 0, "unsupported value kind")
	}
}

type foldedMemberV33 struct {
	member
	disableNestedFolding bool
}

func foldedMembersV33(members []member, opts EncoderOptions) []foldedMemberV33 {
	result := make([]foldedMemberV33, len(members))
	for index, item := range members {
		result[index].member = item
	}
	if opts.KeyFolding != KeyFoldingSafe || opts.FlattenDepth < 2 {
		return result
	}
	original := make(map[string]struct{}, len(members))
	for _, item := range members {
		original[item.name] = struct{}{}
	}
	for index, item := range members {
		if !identifierSegmentPattern.MatchString(item.name) {
			continue
		}
		segments := []string{item.name}
		current := item.value
		for len(segments) < opts.FlattenDepth && current.kind == objectKind && len(current.object) == 1 {
			next := current.object[0]
			if !identifierSegmentPattern.MatchString(next.name) {
				break
			}
			segments = append(segments, next.name)
			current = next.value
		}
		if len(segments) < 2 {
			continue
		}
		folded := strings.Join(segments, ".")
		if _, collision := original[folded]; collision {
			result[index].disableNestedFolding = true
			continue
		}
		result[index].member = member{name: folded, value: current}
		if current.kind == objectKind && len(current.object) == 1 && len(segments) == opts.FlattenDepth {
			result[index].disableNestedFolding = true
		}
	}
	return result
}

func encodeArrayV33(v value, key *string, depth int, opts EncoderOptions) ([]string, error) {
	if opts.Limits.MaxArrayLen > 0 && len(v.array) > opts.Limits.MaxArrayLen {
		return nil, toonError(CodeLimitArrayItems, 0, 0, "maximum array length exceeded")
	}
	indent := indentV33(depth, opts)
	keyText := ""
	if key != nil {
		keyText = encodeKey(*key)
	}
	if len(v.array) == 0 {
		if key == nil {
			return []string{"[]"}, nil
		}
		return []string{indent + keyText + ": []"}, nil
	}
	if fields, ok := tabularFields(v); ok {
		delimiter := string(opts.Delimiter)
		headerDelimiter := delimiterHeaderV33(opts.Delimiter)
		encodedFields := make([]string, len(fields))
		for i, field := range fields {
			encodedFields[i] = encodeKey(field)
		}
		lines := []string{fmt.Sprintf("%s%s[%d%s]{%s}:", indent, keyText, len(v.array), headerDelimiter, strings.Join(encodedFields, delimiter))}
		for _, item := range v.array {
			cells := make([]string, len(fields))
			for i, field := range fields {
				cell, err := encodePrimitiveV33(memberValue(item, field), rune(opts.Delimiter))
				if err != nil {
					return nil, err
				}
				cells[i] = cell
			}
			lines = append(lines, indentV33(depth+1, opts)+strings.Join(cells, delimiter))
		}
		return lines, nil
	}
	allPrimitive := true
	for _, item := range v.array {
		if !isPrimitive(item) {
			allPrimitive = false
			break
		}
	}
	if allPrimitive {
		parts := make([]string, len(v.array))
		for i, item := range v.array {
			part, err := encodePrimitiveV33(item, rune(opts.Delimiter))
			if err != nil {
				return nil, err
			}
			parts[i] = part
		}
		return []string{fmt.Sprintf("%s%s[%d%s]: %s", indent, keyText, len(v.array), delimiterHeaderV33(opts.Delimiter), strings.Join(parts, string(opts.Delimiter)))}, nil
	}
	lines := []string{fmt.Sprintf("%s%s[%d%s]:", indent, keyText, len(v.array), delimiterHeaderV33(opts.Delimiter))}
	for _, item := range v.array {
		child, err := encodeListItemV33(item, depth+1, opts)
		if err != nil {
			return nil, err
		}
		lines = append(lines, child...)
	}
	return lines, nil
}

func encodeListItemV33(v value, depth int, opts EncoderOptions) ([]string, error) {
	indent := indentV33(depth, opts)
	if isPrimitive(v) {
		primitive, err := encodePrimitiveV33(v, rune(opts.Delimiter))
		if err != nil {
			return nil, err
		}
		return []string{indent + "- " + primitive}, nil
	}
	if v.kind == objectKind {
		if len(v.object) == 0 {
			return []string{indent + "-"}, nil
		}
		first := v.object[0]
		firstLines, err := encodeValueV33(first.value, &first.name, depth, opts)
		if err != nil {
			return nil, err
		}
		firstLines[0] = indent + "- " + strings.TrimPrefix(firstLines[0], indent)
		extraIndent := strings.Repeat(" ", opts.IndentSize)
		for i := 1; i < len(firstLines); i++ {
			firstLines[i] = extraIndent + firstLines[i]
		}
		lines := firstLines
		for i := 1; i < len(v.object); i++ {
			member := v.object[i]
			child, err := encodeValueV33(member.value, &member.name, depth+1, opts)
			if err != nil {
				return nil, err
			}
			lines = append(lines, child...)
		}
		return lines, nil
	}
	if v.kind == arrayKind {
		if len(v.array) == 0 {
			return []string{fmt.Sprintf("%s- [0]:", indent)}, nil
		}
		allPrimitive := true
		for _, item := range v.array {
			if !isPrimitive(item) {
				allPrimitive = false
				break
			}
		}
		if allPrimitive {
			parts := make([]string, len(v.array))
			for i, item := range v.array {
				part, err := encodePrimitiveV33(item, rune(opts.Delimiter))
				if err != nil {
					return nil, err
				}
				parts[i] = part
			}
			return []string{fmt.Sprintf("%s- [%d%s]: %s", indent, len(v.array), delimiterHeaderV33(opts.Delimiter), strings.Join(parts, string(opts.Delimiter)))}, nil
		}
		lines := []string{fmt.Sprintf("%s- [%d%s]:", indent, len(v.array), delimiterHeaderV33(opts.Delimiter))}
		for _, item := range v.array {
			child, err := encodeListItemV33(item, depth+1, opts)
			if err != nil {
				return nil, err
			}
			lines = append(lines, child...)
		}
		return lines, nil
	}
	return nil, toonError(CodeUnsupportedValue, 0, 0, "unsupported list item")
}

func encodePrimitiveV33(v value, delimiter rune) (string, error) {
	switch v.kind {
	case nullKind:
		return "null", nil
	case boolKind:
		if v.bool {
			return "true", nil
		}
		return "false", nil
	case numberKind:
		return canonicalNumber(v.number)
	case stringKind:
		if mustQuoteStringV33(v.string, delimiter) {
			return quoteTOONString(v.string), nil
		}
		return v.string, nil
	default:
		return "", toonError(CodeUnsupportedValue, 0, 0, "expected primitive")
	}
}

func mustQuoteStringV33(s string, delimiter rune) bool {
	if s == "" || strings.TrimSpace(s) != s || s == "true" || s == "false" || s == "null" || s == "-" || strings.HasPrefix(s, "-") || numericLikePattern.MatchString(s) {
		return true
	}
	for _, r := range s {
		if r == delimiter || r == ':' || r == '"' || r == '\\' || r == '[' || r == ']' || r == '{' || r == '}' || r < 0x20 {
			return true
		}
	}
	return false
}

func indentV33(depth int, opts EncoderOptions) string {
	return strings.Repeat(" ", depth*opts.IndentSize)
}

func delimiterHeaderV33(delimiter Delimiter) string {
	if delimiter == DelimiterTab || delimiter == DelimiterPipe {
		return string(delimiter)
	}
	return ""
}
