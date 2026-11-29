package strictjson

// scanLinearKeys is the object size up to which a new key is compared with
// the earlier keys one by one. A larger object gets a set.
const scanLinearKeys = 32

type scanFrame struct {
	object  bool
	count   int
	keyBase int
	seen    map[string]struct{}
}

type scanKey struct {
	start int
	end   int
}

// scanAccepts reports whether the token walk is certain to accept raw under
// limits. It reads raw once and, for ordinary documents, allocates nothing.
//
// It answers true only for one RFC 8259 value with optional white space around
// it, inside every limit, whose object keys are written without escapes and
// differ byte for byte inside each object. The token walk accepts every such
// input. A false answer decides nothing: the caller runs the token walk, which
// accepts the input or names its error.
//
// raw must have passed ValidateEncoding, so that unescaped keys which differ
// as bytes also differ after decoding. limits must be effective limits.
func scanAccepts(raw []byte, limits Limits) bool {
	var (
		frameStore [16]scanFrame
		keyStore   [64]scanKey
	)
	frames := frameStore[:0]
	keys := keyStore[:0]
	values := 0
	index := scanSpace(raw, 0)
	for {
		// A value starts at raw[index]; len(frames) containers enclose it.
		if limits.MaxDepth > 0 && len(frames) > limits.MaxDepth {
			return false
		}
		values++
		if limits.MaxValues > 0 && values > limits.MaxValues {
			return false
		}
		if index >= len(raw) {
			return false
		}
		opened := false
		switch raw[index] {
		case '{', '[':
			object := raw[index] == '{'
			closer := byte(']')
			if object {
				closer = '}'
			}
			index = scanSpace(raw, index+1)
			if index < len(raw) && raw[index] == closer {
				index++
			} else {
				frames = append(frames, scanFrame{object: object, keyBase: len(keys)})
				opened = true
			}
		case '"':
			end, _, ok := scanString(raw, index, limits.MaxStringBytes)
			if !ok {
				return false
			}
			index = end
		case 't':
			if !scanLiteral(raw, index, "true") {
				return false
			}
			index += len("true")
		case 'f':
			if !scanLiteral(raw, index, "false") {
				return false
			}
			index += len("false")
		case 'n':
			if !scanLiteral(raw, index, "null") {
				return false
			}
			index += len("null")
		default:
			end, ok := scanNumber(raw, index)
			if !ok {
				return false
			}
			index = end
		}
		if !opened {
			// A value has ended. Close each container that ends here, then
			// step over the comma before the next element.
			for {
				index = scanSpace(raw, index)
				if len(frames) == 0 {
					return index == len(raw)
				}
				if index >= len(raw) {
					return false
				}
				if raw[index] == ',' {
					index = scanSpace(raw, index+1)
					break
				}
				top := &frames[len(frames)-1]
				closer := byte(']')
				if top.object {
					closer = '}'
				}
				if raw[index] != closer {
					return false
				}
				keys = keys[:top.keyBase]
				top.seen = nil
				frames = frames[:len(frames)-1]
				index++
			}
		}
		// The next element of the innermost container starts at raw[index].
		top := &frames[len(frames)-1]
		top.count++
		if !top.object {
			if limits.MaxArrayItems > 0 && top.count > limits.MaxArrayItems {
				return false
			}
			continue
		}
		if limits.MaxObjectKeys > 0 && top.count > limits.MaxObjectKeys {
			return false
		}
		if index >= len(raw) || raw[index] != '"' {
			return false
		}
		end, escaped, ok := scanString(raw, index, limits.MaxStringBytes)
		if !ok || escaped {
			return false
		}
		key := scanKey{start: index + 1, end: end - 1}
		if top.seen != nil {
			if _, duplicate := top.seen[string(raw[key.start:key.end])]; duplicate {
				return false
			}
			top.seen[string(raw[key.start:key.end])] = struct{}{}
		} else {
			for _, earlier := range keys[top.keyBase:] {
				if scanSameKey(raw, earlier, key) {
					return false
				}
			}
			keys = append(keys, key)
			if top.count > scanLinearKeys {
				top.seen = make(map[string]struct{}, 2*top.count)
				for _, earlier := range keys[top.keyBase:] {
					top.seen[string(raw[earlier.start:earlier.end])] = struct{}{}
				}
			}
		}
		index = scanSpace(raw, end)
		if index >= len(raw) || raw[index] != ':' {
			return false
		}
		index = scanSpace(raw, index+1)
	}
}

func scanSameKey(raw []byte, left, right scanKey) bool {
	if left.end-left.start != right.end-right.start {
		return false
	}
	return string(raw[left.start:left.end]) == string(raw[right.start:right.end])
}

func scanSpace(raw []byte, index int) int {
	for index < len(raw) {
		switch raw[index] {
		case ' ', '\t', '\r', '\n':
			index++
		default:
			return index
		}
	}
	return index
}

func scanLiteral(raw []byte, index int, literal string) bool {
	return len(raw)-index >= len(literal) && string(raw[index:index+len(literal)]) == literal
}

// scanString reads the string whose opening quote is raw[index]. It returns the
// index after the closing quote and whether the string holds an escape. The
// written length between the quotes is never less than the decoded length, so
// a string inside limit here is inside limit for the token walk too.
func scanString(raw []byte, index, limit int) (end int, escaped, ok bool) {
	start := index + 1
	for index = start; index < len(raw); index++ {
		switch current := raw[index]; {
		case current == '"':
			if limit > 0 && index-start > limit {
				return 0, false, false
			}
			return index + 1, escaped, true
		case current == '\\':
			escaped = true
			index++
			if index >= len(raw) {
				return 0, false, false
			}
			switch raw[index] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			case 'u':
				if len(raw)-index < 5 {
					return 0, false, false
				}
				if _, isHex := hex4(raw[index+1 : index+5]); !isHex {
					return 0, false, false
				}
				index += 4
			default:
				return 0, false, false
			}
		case current < 0x20:
			return 0, false, false
		}
	}
	return 0, false, false
}

// scanNumber reads the RFC 8259 number that starts at raw[index] and returns
// the index after it. The byte after a number is checked by the caller.
func scanNumber(raw []byte, index int) (int, bool) {
	if index < len(raw) && raw[index] == '-' {
		index++
	}
	if index >= len(raw) {
		return 0, false
	}
	switch {
	case raw[index] == '0':
		index++
	case raw[index] >= '1' && raw[index] <= '9':
		index = scanDigits(raw, index)
	default:
		return 0, false
	}
	if index < len(raw) && raw[index] == '.' {
		end := scanDigits(raw, index+1)
		if end == index+1 {
			return 0, false
		}
		index = end
	}
	if index < len(raw) && (raw[index] == 'e' || raw[index] == 'E') {
		index++
		if index < len(raw) && (raw[index] == '+' || raw[index] == '-') {
			index++
		}
		end := scanDigits(raw, index)
		if end == index {
			return 0, false
		}
		index = end
	}
	return index, true
}

func scanDigits(raw []byte, index int) int {
	for index < len(raw) && raw[index] >= '0' && raw[index] <= '9' {
		index++
	}
	return index
}
