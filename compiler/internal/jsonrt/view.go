package jsonrt

import (
	"bytes"
	"errors"
	"unicode/utf16"
	"unicode/utf8"

	"tetra_language/compiler/internal/stdlibrt"
)

var ErrInvalidViewJSON = errors.New("invalid JSON view")

type ParseViewOptions struct {
	Region         *stdlibrt.Region
	MaxInputBytes  int
	MaxDepth       int
	MaxArrayItems  int
	MaxObjectKeys  int
	MaxValues      int
	MaxStringBytes int
}

type ParseViewReport struct {
	HeapStringCopies  int
	RegionTemporaries int
	BorrowedStrings   int
	CopiedStrings     int
	// Array/Object metadata uses ordinary Go heap-backed slices. These counters
	// describe materialized containers; they are not allocation measurements.
	HeapArrayMetadata  int
	HeapObjectMetadata int
	UnsafeFacts        bool
}

type ViewMember struct {
	Name  stdlibrt.BytesView
	Value ValueView
}

type ValueView struct {
	Kind   Kind
	Bool   bool
	Number []byte
	String stdlibrt.BytesView
	Array  []ValueView
	Object []ViewMember
}

func (v ValueView) ObjectMember(name string) *ValueView {
	for i := range v.Object {
		if bytes.Equal(v.Object[i].Name.Bytes, []byte(name)) {
			return &v.Object[i].Value
		}
	}
	return nil
}

func ParseValueView(
	raw []byte,
	opts ParseViewOptions,
) (ValueView, ParseViewReport, error) {
	opts = defaultParseViewOptions(opts)
	if len(raw) > opts.MaxInputBytes || !utf8.Valid(raw) {
		return ValueView{}, ParseViewReport{}, ErrInvalidViewJSON
	}
	p := viewParser{raw: raw, opts: opts}
	value, err := p.parseValue()
	if err != nil {
		return ValueView{}, ParseViewReport{}, err
	}
	p.skipSpace()
	if p.off != len(raw) {
		return ValueView{}, p.report, ErrInvalidViewJSON
	}
	return value, p.report, nil
}

type viewParser struct {
	raw    []byte
	off    int
	depth  int
	values int
	opts   ParseViewOptions
	report ParseViewReport
}

func (p *viewParser) parseValue() (ValueView, error) {
	p.values++
	if p.values > p.opts.MaxValues {
		return ValueView{}, ErrInvalidViewJSON
	}
	p.skipSpace()
	if p.off >= len(p.raw) {
		return ValueView{}, ErrInvalidViewJSON
	}
	switch p.raw[p.off] {
	case '{':
		return p.parseObject()
	case '[':
		return p.parseArray()
	case '"':
		view, err := p.parseString()
		if err != nil {
			return ValueView{}, err
		}
		return ValueView{Kind: StringKind, String: view}, nil
	case 't':
		if !p.consumeLiteral("true") {
			return ValueView{}, ErrInvalidViewJSON
		}
		return ValueView{Kind: BoolKind, Bool: true}, nil
	case 'f':
		if !p.consumeLiteral("false") {
			return ValueView{}, ErrInvalidViewJSON
		}
		return ValueView{Kind: BoolKind}, nil
	case 'n':
		if !p.consumeLiteral("null") {
			return ValueView{}, ErrInvalidViewJSON
		}
		return ValueView{Kind: NullKind}, nil
	default:
		number, err := p.parseNumber()
		if err != nil {
			return ValueView{}, err
		}
		return ValueView{Kind: NumberKind, Number: number}, nil
	}
}

func (p *viewParser) parseObject() (ValueView, error) {
	p.depth++
	if p.depth > p.opts.MaxDepth {
		return ValueView{}, ErrInvalidViewJSON
	}
	defer func() { p.depth-- }()
	p.off++
	p.skipSpace()
	var members []ViewMember
	if p.off < len(p.raw) && p.raw[p.off] == '}' {
		p.off++
		p.report.HeapObjectMetadata++
		return ValueView{Kind: ObjectKind}, nil
	}
	for {
		p.skipSpace()
		if p.off >= len(p.raw) || p.raw[p.off] != '"' {
			return ValueView{}, ErrInvalidViewJSON
		}
		name, err := p.parseString()
		if err != nil {
			return ValueView{}, err
		}
		for _, member := range members {
			if bytes.Equal(member.Name.Bytes, name.Bytes) {
				return ValueView{}, ErrInvalidViewJSON
			}
		}
		if len(members) >= p.opts.MaxObjectKeys {
			return ValueView{}, ErrInvalidViewJSON
		}
		p.skipSpace()
		if p.off >= len(p.raw) || p.raw[p.off] != ':' {
			return ValueView{}, ErrInvalidViewJSON
		}
		p.off++
		value, err := p.parseValue()
		if err != nil {
			return ValueView{}, err
		}
		members = append(members, ViewMember{Name: name, Value: value})
		p.skipSpace()
		if p.off >= len(p.raw) {
			return ValueView{}, ErrInvalidViewJSON
		}
		if p.raw[p.off] == '}' {
			p.off++
			p.report.HeapObjectMetadata++
			return ValueView{Kind: ObjectKind, Object: members}, nil
		}
		if p.raw[p.off] != ',' {
			return ValueView{}, ErrInvalidViewJSON
		}
		p.off++
	}
}

func (p *viewParser) parseArray() (ValueView, error) {
	p.depth++
	if p.depth > p.opts.MaxDepth {
		return ValueView{}, ErrInvalidViewJSON
	}
	defer func() { p.depth-- }()
	p.off++
	p.skipSpace()
	var items []ValueView
	if p.off < len(p.raw) && p.raw[p.off] == ']' {
		p.off++
		p.report.HeapArrayMetadata++
		return ValueView{Kind: ArrayKind}, nil
	}
	for {
		if len(items) >= p.opts.MaxArrayItems {
			return ValueView{}, ErrInvalidViewJSON
		}
		value, err := p.parseValue()
		if err != nil {
			return ValueView{}, err
		}
		items = append(items, value)
		p.skipSpace()
		if p.off >= len(p.raw) {
			return ValueView{}, ErrInvalidViewJSON
		}
		if p.raw[p.off] == ']' {
			p.off++
			p.report.HeapArrayMetadata++
			return ValueView{Kind: ArrayKind, Array: items}, nil
		}
		if p.raw[p.off] != ',' {
			return ValueView{}, ErrInvalidViewJSON
		}
		p.off++
	}
}

func (p *viewParser) parseString() (stdlibrt.BytesView, error) {
	if p.off >= len(p.raw) || p.raw[p.off] != '"' {
		return stdlibrt.BytesView{}, ErrInvalidViewJSON
	}
	p.off++
	start := p.off
	for p.off < len(p.raw) {
		c := p.raw[p.off]
		switch {
		case c == '"':
			if p.off-start > p.opts.MaxStringBytes {
				return stdlibrt.BytesView{}, ErrInvalidViewJSON
			}
			view := stdlibrt.BytesView{
				Bytes:      p.raw[start:p.off],
				Storage:    stdlibrt.StorageBorrowed,
				Provenance: "json.input",
			}
			p.off++
			p.report.BorrowedStrings++
			return view, nil
		case c == '\\':
			return p.parseEscapedString(start)
		case c < 0x20:
			return stdlibrt.BytesView{}, ErrInvalidViewJSON
		default:
			p.off++
		}
	}
	return stdlibrt.BytesView{}, ErrInvalidViewJSON
}

func (p *viewParser) parseEscapedString(start int) (stdlibrt.BytesView, error) {
	if p.opts.Region != nil {
		return p.parseEscapedStringIntoRegion(start)
	}
	decodedLength, err := measureJSONString(p.raw, start, p.opts.MaxStringBytes)
	if err != nil {
		return stdlibrt.BytesView{}, err
	}
	out := make([]byte, 0, decodedLength)
	out = append(out, p.raw[start:p.off]...)
	for p.off < len(p.raw) {
		c := p.raw[p.off]
		if c == '"' {
			if len(out) > p.opts.MaxStringBytes {
				return stdlibrt.BytesView{}, ErrInvalidViewJSON
			}
			p.off++
			p.report.HeapStringCopies++
			p.report.CopiedStrings++
			return stdlibrt.BytesView{
				Bytes: out, Storage: stdlibrt.StorageHeap,
				Provenance: "json.unescaped", Copied: true,
			}, nil
		}
		if c < 0x20 {
			return stdlibrt.BytesView{}, ErrInvalidViewJSON
		}
		if c != '\\' {
			out = append(out, c)
			p.off++
			continue
		}
		p.off++
		if p.off >= len(p.raw) {
			return stdlibrt.BytesView{}, ErrInvalidViewJSON
		}
		escaped := p.raw[p.off]
		p.off++
		switch escaped {
		case '"', '\\', '/':
			out = append(out, escaped)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			var err error
			out, err = p.appendUnicodeEscape(out)
			if err != nil {
				return stdlibrt.BytesView{}, err
			}
		default:
			return stdlibrt.BytesView{}, ErrInvalidViewJSON
		}
	}
	return stdlibrt.BytesView{}, ErrInvalidViewJSON
}

func (p *viewParser) parseEscapedStringIntoRegion(
	start int,
) (stdlibrt.BytesView, error) {
	decodedLength, err := measureJSONString(p.raw, start, p.opts.MaxStringBytes)
	if err != nil {
		return stdlibrt.BytesView{}, err
	}
	buf, err := p.opts.Region.Alloc(decodedLength)
	if err != nil {
		return stdlibrt.BytesView{}, err
	}
	out := buf[:0]
	out = append(out, p.raw[start:p.off]...)
	for p.off < len(p.raw) {
		c := p.raw[p.off]
		if c == '"' {
			if len(out) > p.opts.MaxStringBytes {
				return stdlibrt.BytesView{}, ErrInvalidViewJSON
			}
			p.off++
			p.report.CopiedStrings++
			p.report.RegionTemporaries++
			return stdlibrt.BytesView{
				Bytes:      out,
				Storage:    stdlibrt.StorageRegion,
				RegionID:   p.opts.Region.ID(),
				Provenance: "json.unescaped",
				Copied:     true,
			}, nil
		}
		if c < 0x20 {
			return stdlibrt.BytesView{}, ErrInvalidViewJSON
		}
		if c != '\\' {
			out = append(out, c)
			p.off++
			continue
		}
		p.off++
		if p.off >= len(p.raw) {
			return stdlibrt.BytesView{}, ErrInvalidViewJSON
		}
		escaped := p.raw[p.off]
		p.off++
		switch escaped {
		case '"', '\\', '/':
			out = append(out, escaped)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			var err error
			out, err = p.appendUnicodeEscape(out)
			if err != nil {
				return stdlibrt.BytesView{}, err
			}
		default:
			return stdlibrt.BytesView{}, ErrInvalidViewJSON
		}
	}
	return stdlibrt.BytesView{}, ErrInvalidViewJSON
}

func measureJSONString(raw []byte, start, limit int) (int, error) {
	length := 0
	for index := start; index < len(raw); index++ {
		current := raw[index]
		switch {
		case current == '"':
			return length, nil
		case current < 0x20:
			return 0, ErrInvalidViewJSON
		case current != '\\':
			length++
		case index+1 >= len(raw):
			return 0, ErrInvalidViewJSON
		default:
			index++
			escaped := raw[index]
			if escaped != 'u' {
				switch escaped {
				case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
					length++
				default:
					return 0, ErrInvalidViewJSON
				}
				break
			}
			if index+4 >= len(raw) {
				return 0, ErrInvalidViewJSON
			}
			first, ok := parseHex4(raw[index+1 : index+5])
			if !ok {
				return 0, ErrInvalidViewJSON
			}
			index += 4
			r := rune(first)
			if first >= 0xD800 && first <= 0xDBFF {
				if index+6 >= len(raw) || raw[index+1] != '\\' || raw[index+2] != 'u' {
					return 0, ErrInvalidViewJSON
				}
				second, ok := parseHex4(raw[index+3 : index+7])
				if !ok || second < 0xDC00 || second > 0xDFFF {
					return 0, ErrInvalidViewJSON
				}
				index += 6
				r = utf16.DecodeRune(rune(first), rune(second))
			} else if first >= 0xDC00 && first <= 0xDFFF {
				return 0, ErrInvalidViewJSON
			}
			length += utf8.RuneLen(r)
		}
		if limit > 0 && length > limit {
			return 0, ErrInvalidViewJSON
		}
	}
	return 0, ErrInvalidViewJSON
}

func defaultParseViewOptions(opts ParseViewOptions) ParseViewOptions {
	if opts.MaxInputBytes == 0 {
		opts.MaxInputBytes = 64 << 20
	}
	if opts.MaxDepth == 0 {
		opts.MaxDepth = 256
	}
	if opts.MaxArrayItems == 0 {
		opts.MaxArrayItems = 1_000_000
	}
	if opts.MaxObjectKeys == 0 {
		opts.MaxObjectKeys = 100_000
	}
	if opts.MaxValues == 0 {
		opts.MaxValues = 2_000_000
	}
	if opts.MaxStringBytes == 0 {
		opts.MaxStringBytes = 16 << 20
	}
	return opts
}

func (p *viewParser) appendUnicodeEscape(out []byte) ([]byte, error) {
	if len(p.raw)-p.off < 4 {
		return nil, ErrInvalidViewJSON
	}
	first, ok := parseHex4(p.raw[p.off : p.off+4])
	if !ok {
		return nil, ErrInvalidViewJSON
	}
	p.off += 4
	r := rune(first)
	if first >= 0xD800 && first <= 0xDBFF {
		if len(p.raw)-p.off < 6 || p.raw[p.off] != '\\' || p.raw[p.off+1] != 'u' {
			return nil, ErrInvalidViewJSON
		}
		second, ok := parseHex4(p.raw[p.off+2 : p.off+6])
		if !ok || second < 0xDC00 || second > 0xDFFF {
			return nil, ErrInvalidViewJSON
		}
		p.off += 6
		r = utf16.DecodeRune(rune(first), rune(second))
	} else if first >= 0xDC00 && first <= 0xDFFF {
		return nil, ErrInvalidViewJSON
	}
	var encoded [utf8.UTFMax]byte
	size := utf8.EncodeRune(encoded[:], r)
	return append(out, encoded[:size]...), nil
}

func (p *viewParser) parseNumber() ([]byte, error) {
	start := p.off
	if p.off < len(p.raw) && p.raw[p.off] == '-' {
		p.off++
	}
	if p.off >= len(p.raw) || p.raw[p.off] < '0' || p.raw[p.off] > '9' {
		return nil, ErrInvalidViewJSON
	}
	if p.raw[p.off] == '0' {
		p.off++
	} else {
		for p.off < len(p.raw) && p.raw[p.off] >= '0' && p.raw[p.off] <= '9' {
			p.off++
		}
	}
	if p.off < len(p.raw) && p.raw[p.off] == '.' {
		p.off++
		if p.off >= len(p.raw) || p.raw[p.off] < '0' || p.raw[p.off] > '9' {
			return nil, ErrInvalidViewJSON
		}
		for p.off < len(p.raw) && p.raw[p.off] >= '0' && p.raw[p.off] <= '9' {
			p.off++
		}
	}
	if p.off < len(p.raw) && (p.raw[p.off] == 'e' || p.raw[p.off] == 'E') {
		p.off++
		if p.off < len(p.raw) && (p.raw[p.off] == '+' || p.raw[p.off] == '-') {
			p.off++
		}
		if p.off >= len(p.raw) || p.raw[p.off] < '0' || p.raw[p.off] > '9' {
			return nil, ErrInvalidViewJSON
		}
		for p.off < len(p.raw) && p.raw[p.off] >= '0' && p.raw[p.off] <= '9' {
			p.off++
		}
	}
	return p.raw[start:p.off], nil
}

func (p *viewParser) consumeLiteral(lit string) bool {
	if len(p.raw)-p.off < len(lit) {
		return false
	}
	for i := 0; i < len(lit); i++ {
		if p.raw[p.off+i] != lit[i] {
			return false
		}
	}
	p.off += len(lit)
	return true
}

func (p *viewParser) skipSpace() {
	for p.off < len(p.raw) {
		switch p.raw[p.off] {
		case ' ', '\n', '\r', '\t':
			p.off++
		default:
			return
		}
	}
}

func parseHex4(raw []byte) (int, bool) {
	if len(raw) != 4 {
		return 0, false
	}
	value := 0
	for _, c := range raw {
		var digit int
		switch {
		case c >= '0' && c <= '9':
			digit = int(c - '0')
		case c >= 'a' && c <= 'f':
			digit = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			digit = int(c-'A') + 10
		default:
			return 0, false
		}
		value = value*16 + digit
	}
	return value, true
}
