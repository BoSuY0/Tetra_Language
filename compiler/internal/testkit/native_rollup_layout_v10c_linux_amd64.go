package testkit

import "strings"

// The common Linux rollup has a mapping header and fixed-width rows. Keep
// only the header and field labels. All three measurements come from the
// current kernel read. Other layouts go through the full smaps parser.
type nativeRollupLayoutV10c struct {
	header string
	rows   []nativeRollupRowV10c
}

type nativeRollupRowV10c struct {
	label [16]byte
	field byte // 0: ignored, 1: Rss, 2: Pss, 3: AnonHugePages
}

const nativeRollupRowSizeV10c = 28 // 16-byte label, 8-byte number, " kB\n"

// learn is called only after the full parser accepts the complete record.
func (layout *nativeRollupLayoutV10c) learn(text string) {
	header, body, ok := strings.Cut(text, "\n")
	if !ok || !strings.HasSuffix(header, " [rollup]") || len(header) > 256 ||
		len(body)%nativeRollupRowSizeV10c != 0 {
		return
	}
	count := len(body) / nativeRollupRowSizeV10c
	if count < 2 || count > 64 {
		return
	}
	var rows []nativeRollupRowV10c
	if cap(layout.rows) >= count {
		rows = layout.rows[:count]
		layout.rows = nil // Do not keep a partly overwritten layout after a mismatch.
	} else {
		rows = make([]nativeRollupRowV10c, count)
	}
	seen := byte(0)
	for i := range rows {
		line := body[i*nativeRollupRowSizeV10c:][:nativeRollupRowSizeV10c]
		prefix := line[:16]
		label := strings.TrimRight(prefix, " ")
		if !strings.HasSuffix(line, " kB\n") || strings.IndexByte(line[:27], '\n') >= 0 ||
			len(label) < 2 || label[len(label)-1] != ':' {
			return
		}
		for _, c := range label[:len(label)-1] {
			if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_') {
				return
			}
		}
		field := byte(0)
		switch label {
		case "Rss:":
			field = 1
		case "Pss:":
			field = 2
		case "AnonHugePages:":
			field = 3
		}
		if field != 0 {
			bit := byte(1) << field
			if seen&bit != 0 {
				return
			}
			seen |= bit
		}
		copy(rows[i].label[:], prefix)
		rows[i].field = field
	}
	if seen&6 != 6 { // Rss and Pss are mandatory.
		return
	}
	// The input aliases the reader's buffer, which the next pread rewrites.
	layout.header, layout.rows = strings.Clone(text[:len(header)+1]), rows
}

func (layout *nativeRollupLayoutV10c) parse(text string) (NativeResidentV10c, bool) {
	var values [4]int64
	if len(layout.rows) == 0 ||
		len(text) != len(layout.header)+len(layout.rows)*nativeRollupRowSizeV10c ||
		!strings.HasPrefix(text, layout.header) {
		return NativeResidentV10c{}, false
	}
	body := text[len(layout.header):]
	for i := range layout.rows {
		row := &layout.rows[i]
		line := body[:nativeRollupRowSizeV10c]
		body = body[nativeRollupRowSizeV10c:]
		label := (*[16]byte)([]byte(line[:16]))
		if *label != row.label || line[24:] != " kB\n" {
			return NativeResidentV10c{}, false
		}
		col := line[16:24]
		if row.field == 0 {
			// The generic parser ignores this field's value, but an embedded
			// newline would start a new field. The label must also end here.
			if strings.IndexByte(col, '\n') >= 0 || row.label[15] == ':' && col[0] != ' ' {
				return NativeResidentV10c{}, false
			}
			continue
		}
		col = strings.TrimLeft(col, " ")
		if len(col) == 0 {
			return NativeResidentV10c{}, false
		}
		var n int64
		for j := 0; j < len(col); j++ {
			digit := col[j] - '0'
			if digit > 9 {
				return NativeResidentV10c{}, false
			}
			n = 10*n + int64(digit)
		}
		values[row.field] = n
	}
	return NativeResidentV10c{RSS: values[1], PSS: values[2], AnonHuge: values[3]}, true
}
