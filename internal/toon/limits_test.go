package toon

import (
	"errors"
	"strings"
	"testing"
)

func TestEncodeRejectsDepthLimit(t *testing.T) {
	input := []byte(`{"outer":{"inner":{"value":1}}}`)
	opts := DefaultEncoderOptions()
	opts.Limits.MaxDepth = 1
	_, err := ConvertJSONToTOON(input, opts)
	assertTOONErrorCode(t, err, CodeLimitDepth)
}

func TestDecoderLimitBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		input string
		set   func(*Limits, int)
		at    int
	}{
		{name: "input", input: "a: 1", at: len("a: 1"), set: func(l *Limits, n int) { l.MaxInputBytes = n }},
		{name: "depth", input: "a:\n  b:\n    c: 1", at: 2, set: func(l *Limits, n int) { l.MaxDepth = n }},
		{name: "array", input: "a[2]: 1,2", at: 2, set: func(l *Limits, n int) { l.MaxArrayLen = n }},
		{name: "object", input: "a: 1\nb: 2", at: 2, set: func(l *Limits, n int) { l.MaxObjectKeys = n }},
		{name: "values", input: "a: 1", at: 2, set: func(l *Limits, n int) { l.MaxValues = n }},
		{name: "line", input: "a: 1", at: len("a: 1"), set: func(l *Limits, n int) { l.MaxLineBytes = n }},
		{name: "string", input: "a: abc", at: 3, set: func(l *Limits, n int) { l.MaxStringBytes = n }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, delta := range []int{-1, 0, 1} {
				limit := tc.at + delta
				opts := DefaultDecoderOptions()
				tc.set(&opts.Limits, limit)
				_, err := ConvertTOONToJSON([]byte(tc.input), opts)
				if delta < 0 && err == nil {
					t.Fatalf("limit %d accepted boundary+1 input", limit)
				}
				if delta >= 0 && err != nil {
					t.Fatalf("limit %d rejected valid boundary: %v", limit, err)
				}
			}
		})
	}
}

func TestEncoderOutputLimitBoundary(t *testing.T) {
	baseline, err := ConvertJSONToTOON([]byte(`{"a":1}`), DefaultEncoderOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, delta := range []int{-1, 0, 1} {
		opts := DefaultEncoderOptions()
		opts.Limits.MaxOutputBytes = len(baseline) + delta
		_, err := ConvertJSONToTOON([]byte(`{"a":1}`), opts)
		if delta < 0 && err == nil {
			t.Fatal("output limit accepted boundary+1")
		}
		if delta >= 0 && err != nil {
			t.Fatalf("output limit rejected boundary: %v", err)
		}
	}
}

func TestUnlimitedLimitsIsExplicitAndNegativeOptionsAreRejected(t *testing.T) {
	opts := DefaultDecoderOptions()
	opts.Limits = UnlimitedLimits()
	if _, err := ConvertTOONToJSON([]byte("a: 1"), opts); err != nil {
		t.Fatal(err)
	}
	opts.IndentSize = -1
	_, err := ConvertTOONToJSON([]byte("a: 1"), opts)
	var toonErr *Error
	if !errors.As(err, &toonErr) || toonErr.Code != CodeInvalidOption {
		t.Fatalf("got %v, want %s", err, CodeInvalidOption)
	}
}

func TestDecodedStringLimitUsesDecodedUTF8Length(t *testing.T) {
	opts := DefaultDecoderOptions()
	opts.Limits.MaxStringBytes = 1
	if _, err := ConvertTOONToJSON([]byte(`value: "\u0061"`), opts); err != nil {
		t.Fatalf("one decoded byte rejected: %v", err)
	}
	if _, err := ConvertTOONToJSON([]byte(`value: "é"`), opts); err == nil {
		t.Fatal("two decoded UTF-8 bytes accepted")
	}
}

func TestExpandPathsCannotBypassDepthOrObjectKeyLimits(t *testing.T) {
	opts := DefaultDecoderOptions()
	opts.ExpandPaths = ExpandPathsSafe
	opts.Limits.MaxDepth = 1
	if _, err := ConvertTOONToJSON([]byte("a.b.c: 1"), opts); err == nil {
		t.Fatal("expanded path bypassed depth limit")
	}
	opts.Limits = DefaultLimits()
	opts.Limits.MaxObjectKeys = 1
	if _, err := ConvertTOONToJSON([]byte("a.b: 1\na.c: 2"), opts); err == nil {
		t.Fatal("expanded path bypassed nested object-key limit")
	}
}

func TestEncoderRejectsIndentationThatCanExceedLineLimit(t *testing.T) {
	opts := DefaultEncoderOptions()
	opts.IndentSize = 8
	opts.Limits.MaxDepth = 2
	opts.Limits.MaxLineBytes = 15
	if _, err := ConvertJSONToTOON([]byte(`{"a":{"b":1}}`), opts); err == nil {
		t.Fatal("unsafe indentation amplification accepted")
	}
}

func TestDecoderEnforcesJSONOutputLimit(t *testing.T) {
	opts := DefaultDecoderOptions()
	opts.Limits.MaxOutputBytes = 3
	if _, err := ConvertTOONToJSON([]byte("a: 1"), opts); err == nil {
		t.Fatal("decoder ignored JSON output limit")
	}
}

func TestInvalidEncoderAndDecoderOptionsAreRejected(t *testing.T) {
	encoderCases := []EncoderOptions{
		func() EncoderOptions { o := DefaultEncoderOptions(); o.IndentSize = -1; return o }(),
		func() EncoderOptions { o := DefaultEncoderOptions(); o.Delimiter = ';'; return o }(),
		func() EncoderOptions { o := DefaultEncoderOptions(); o.KeyFolding = 99; return o }(),
		func() EncoderOptions { o := DefaultEncoderOptions(); o.FlattenDepth = -1; return o }(),
	}
	for _, opts := range encoderCases {
		if _, err := ConvertJSONToTOON([]byte(`{"a":1}`), opts); err == nil {
			t.Fatalf("accepted invalid encoder options: %#v", opts)
		}
	}
	decoderCases := []DecoderOptions{
		func() DecoderOptions { o := DefaultDecoderOptions(); o.IndentSize = -1; return o }(),
		func() DecoderOptions { o := DefaultDecoderOptions(); o.Mode = 99; return o }(),
		func() DecoderOptions { o := DefaultDecoderOptions(); o.ExpandPaths = 99; return o }(),
	}
	for _, opts := range decoderCases {
		if _, err := ConvertTOONToJSON([]byte("a: 1"), opts); err == nil {
			t.Fatalf("accepted invalid decoder options: %#v", opts)
		}
	}
}

func TestDecodeRejectsObjectKeyLimit(t *testing.T) {
	input := []byte("a: 1\nb: 2")
	opts := DefaultDecoderOptions()
	opts.Limits.MaxObjectKeys = 1
	_, err := ConvertTOONToJSON(input, opts)
	assertTOONErrorCode(t, err, CodeLimitObjectKeys)
}

func TestDecodeRejectsMalformedIndentation(t *testing.T) {
	input := []byte("outer:\n child: 1")
	_, err := ConvertTOONToJSON(input, DefaultDecoderOptions())
	assertTOONErrorCode(t, err, CodeMalformedDocument)
}

func TestMarshalDeterministicAcrossRuns(t *testing.T) {
	input := map[string]any{
		"zeta":  1,
		"alpha": []any{"b", "a"},
		"users": []any{
			map[string]any{"name": "Ada", "id": 1},
			map[string]any{"name": "Linus", "id": 2},
		},
	}
	first, err := Marshal(input)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	if strings.HasSuffix(string(first), " ") || strings.HasSuffix(string(first), "\n") {
		t.Fatalf("TOON output has trailing whitespace/newline: %q", first)
	}
	for i := 0; i < 50; i++ {
		next, err := Marshal(input)
		if err != nil {
			t.Fatalf("Marshal run %d failed: %v", i, err)
		}
		if string(next) != string(first) {
			t.Fatalf("Marshal run %d was nondeterministic\ngot:\n%s\nwant:\n%s", i, next, first)
		}
	}
}
