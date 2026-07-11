package toon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type upstreamFixtureOptions struct {
	Delimiter    string `json:"delimiter"`
	Indent       int    `json:"indent"`
	Strict       *bool  `json:"strict"`
	KeyFolding   string `json:"keyFolding"`
	FlattenDepth *int   `json:"flattenDepth"`
	ExpandPaths  string `json:"expandPaths"`
}

type upstreamEncodeFixture struct {
	Name        string                 `json:"name"`
	Input       json.RawMessage        `json:"input"`
	Expected    string                 `json:"expected"`
	Options     upstreamFixtureOptions `json:"options"`
	SpecSection string                 `json:"specSection"`
}

type upstreamDecodeFixture struct {
	Name        string                 `json:"name"`
	Input       string                 `json:"input"`
	Expected    json.RawMessage        `json:"expected"`
	ShouldError bool                   `json:"shouldError"`
	Options     upstreamFixtureOptions `json:"options"`
	SpecSection string                 `json:"specSection"`
}

func TestUpstreamV33DefaultEncodeFixtures(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "upstream", "v3.3.0", "fixtures", "encode", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		var fixture struct {
			Tests []upstreamEncodeFixture `json:"tests"`
		}
		readFixture(t, path, &fixture)
		for _, tc := range fixture.Tests {
			if tc.Options.Delimiter != "" || tc.Options.Indent != 0 || tc.Options.KeyFolding != "" || tc.Options.FlattenDepth != nil {
				continue
			}
			t.Run(filepath.Base(path)+"/"+tc.Name, func(t *testing.T) {
				got, err := ConvertJSONToTOON(tc.Input, DefaultEncoderOptions())
				if err != nil {
					t.Fatalf("encode fixture §%s: %v", tc.SpecSection, err)
				}
				if string(got) != tc.Expected {
					t.Fatalf("encode fixture §%s mismatch\ngot:\n%s\nwant:\n%s", tc.SpecSection, got, tc.Expected)
				}
			})
		}
	}
}

func TestUpstreamV33EncodeOptionFixtures(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "upstream", "v3.3.0", "fixtures", "encode", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		var fixture struct {
			Tests []upstreamEncodeFixture `json:"tests"`
		}
		readFixture(t, path, &fixture)
		for _, tc := range fixture.Tests {
			if tc.Options.Delimiter == "" && tc.Options.Indent == 0 && tc.Options.KeyFolding == "" && tc.Options.FlattenDepth == nil {
				continue
			}
			t.Run(filepath.Base(path)+"/"+tc.Name, func(t *testing.T) {
				opts := encoderFixtureOptions(t, tc.Options)
				parsed, err := parseOrderedJSON(tc.Input, opts.Limits)
				if err != nil {
					t.Fatal(err)
				}
				got, err := encodeDocumentV33(parsed, opts)
				if err != nil {
					t.Fatalf("encode fixture §%s: %v", tc.SpecSection, err)
				}
				if string(got) != tc.Expected {
					t.Fatalf("encode fixture §%s mismatch\ngot:\n%s\nwant:\n%s", tc.SpecSection, got, tc.Expected)
				}
			})
		}
	}
}

func encoderFixtureOptions(t *testing.T, fixture upstreamFixtureOptions) EncoderOptions {
	t.Helper()
	opts := DefaultEncoderOptions()
	if fixture.Indent != 0 {
		opts.IndentSize = fixture.Indent
	}
	switch fixture.Delimiter {
	case "", ",":
	case "\t":
		opts.Delimiter = DelimiterTab
	case "|":
		opts.Delimiter = DelimiterPipe
	default:
		t.Fatalf("unsupported fixture delimiter %q", fixture.Delimiter)
	}
	if fixture.KeyFolding == "safe" {
		opts.KeyFolding = KeyFoldingSafe
	}
	if fixture.FlattenDepth != nil {
		opts.FlattenDepth = *fixture.FlattenDepth
	}
	return opts
}

func TestUpstreamV33DefaultDecodeFixtures(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "upstream", "v3.3.0", "fixtures", "decode", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		var fixture struct {
			Tests []upstreamDecodeFixture `json:"tests"`
		}
		readFixture(t, path, &fixture)
		for _, tc := range fixture.Tests {
			if tc.Options.Indent != 0 || tc.Options.ExpandPaths != "" {
				continue
			}
			t.Run(filepath.Base(path)+"/"+tc.Name, func(t *testing.T) {
				opts := DefaultDecoderOptions()
				if tc.Options.Strict != nil {
					if !*tc.Options.Strict {
						opts.Mode = DecodeLenient
					}
				}
				got, err := ConvertTOONToJSON([]byte(tc.Input), opts)
				if tc.ShouldError {
					if err == nil {
						t.Fatalf("decode fixture §%s expected an error, got %s", tc.SpecSection, got)
					}
					return
				}
				if err != nil {
					t.Fatalf("decode fixture §%s: %v", tc.SpecSection, err)
				}
				assertJSONEqual(t, got, tc.Expected)
			})
		}
	}
}

func TestUpstreamV33DecodeOptionFixtures(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "upstream", "v3.3.0", "fixtures", "decode", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		var fixture struct {
			Tests []upstreamDecodeFixture `json:"tests"`
		}
		readFixture(t, path, &fixture)
		for _, tc := range fixture.Tests {
			if tc.Options.Indent == 0 && tc.Options.ExpandPaths == "" {
				continue
			}
			t.Run(filepath.Base(path)+"/"+tc.Name, func(t *testing.T) {
				opts := DefaultDecoderOptions()
				if tc.Options.Indent != 0 {
					opts.IndentSize = tc.Options.Indent
				}
				if tc.Options.Strict != nil && !*tc.Options.Strict {
					opts.Mode = DecodeLenient
				}
				if tc.Options.ExpandPaths == "safe" {
					opts.ExpandPaths = ExpandPathsSafe
				}
				parsed, err := parseDocumentV33([]byte(tc.Input), opts)
				if tc.ShouldError {
					if err == nil {
						t.Fatalf("decode fixture §%s expected an error", tc.SpecSection)
					}
					return
				}
				if err != nil {
					t.Fatalf("decode fixture §%s: %v", tc.SpecSection, err)
				}
				got, err := appendJSON(nil, parsed)
				if err != nil {
					t.Fatal(err)
				}
				assertJSONEqual(t, got, tc.Expected)
			})
		}
	}
}

func TestV33ConfiguredLimitsAreEnforcedDuringDecode(t *testing.T) {
	opts := DefaultDecoderOptions()
	opts.Limits.MaxArrayLen = 2
	_, err := ConvertTOONToJSON([]byte("items[3]: a,b,c"), opts)
	if err == nil {
		t.Fatal("MaxArrayLen was not enforced")
	}
	opts.Limits = DefaultLimits()
	opts.Limits.MaxDepth = 1
	_, err = ConvertTOONToJSON([]byte("outer:\n  inner:\n    value: 1"), opts)
	if err == nil {
		t.Fatal("MaxDepth was not enforced during decode")
	}
}

func TestV33RootEmptyArrayRoundTripPreservesArray(t *testing.T) {
	toonData, err := ConvertJSONToTOON([]byte("[]"), DefaultEncoderOptions())
	if err != nil {
		t.Fatal(err)
	}
	jsonData, err := ConvertTOONToJSON(toonData, DefaultDecoderOptions())
	if err != nil {
		t.Fatal(err)
	}
	if string(jsonData) != "[]" {
		t.Fatalf("empty root array round trip = %s, want []", jsonData)
	}
}

func TestLenientModeIgnoresDeclaredCountWhenActualRowsAreGreater(t *testing.T) {
	opts := DefaultDecoderOptions()
	opts.Mode = DecodeLenient
	for _, input := range []string{
		"items[1]:\n  - 1\n  - 2",
		"items[1]{id}:\n  1\n  2",
	} {
		raw, err := ConvertTOONToJSON([]byte(input), opts)
		if err != nil {
			t.Fatalf("lenient count mismatch: %v", err)
		}
		if !strings.Contains(string(raw), "2") {
			t.Fatalf("extra row was discarded: %s", raw)
		}
	}
}

func TestCanonicalNumberSupportsExponentBeyondMachineInteger(t *testing.T) {
	raw := "1e999999999999999999999999999999"
	toonData, err := ConvertJSONToTOON([]byte(raw), DefaultEncoderOptions())
	if err != nil {
		t.Fatal(err)
	}
	if string(toonData) != "1e+999999999999999999999999999999" {
		t.Fatalf("canonical number = %q", toonData)
	}
}

func readFixture(t *testing.T, path string, out any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("decode fixture %s: %v", path, err)
	}
}

func sanitizeTestName(name string) string {
	return strings.ReplaceAll(name, "/", "_")
}
