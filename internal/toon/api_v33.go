package toon

const (
	defaultMaxBytes      = 64 << 20
	defaultMaxDepth      = 256
	defaultMaxArrayLen   = 1_000_000
	defaultMaxObjectKeys = 100_000
	defaultMaxValues     = 2_000_000
	defaultMaxTextBytes  = 16 << 20
)

type Delimiter byte

const (
	DelimiterComma Delimiter = ','
	DelimiterTab   Delimiter = '\t'
	DelimiterPipe  Delimiter = '|'
)

type KeyFoldingMode uint8

const (
	KeyFoldingOff KeyFoldingMode = iota
	KeyFoldingSafe
)

type ExpandPathsMode uint8

const (
	ExpandPathsOff ExpandPathsMode = iota
	ExpandPathsSafe
)

type DecodeMode uint8

const (
	DecodeStrict DecodeMode = iota
	DecodeLenient
)

type Limits struct {
	MaxInputBytes  int
	MaxOutputBytes int
	MaxDepth       int
	MaxArrayLen    int
	MaxObjectKeys  int
	MaxValues      int
	MaxLineBytes   int
	MaxStringBytes int
	unlimited      bool
}

type EncoderOptions struct {
	IndentSize   int
	Delimiter    Delimiter
	KeyFolding   KeyFoldingMode
	FlattenDepth int
	Limits       Limits
}

type DecoderOptions struct {
	IndentSize  int
	Mode        DecodeMode
	ExpandPaths ExpandPathsMode
	Limits      Limits
}

func DefaultLimits() Limits {
	return Limits{
		MaxInputBytes:  defaultMaxBytes,
		MaxOutputBytes: defaultMaxBytes,
		MaxDepth:       defaultMaxDepth,
		MaxArrayLen:    defaultMaxArrayLen,
		MaxObjectKeys:  defaultMaxObjectKeys,
		MaxValues:      defaultMaxValues,
		MaxLineBytes:   defaultMaxTextBytes,
		MaxStringBytes: defaultMaxTextBytes,
	}
}

func UnlimitedLimits() Limits { return Limits{unlimited: true} }

func DefaultEncoderOptions() EncoderOptions {
	return EncoderOptions{
		IndentSize:   2,
		Delimiter:    DelimiterComma,
		FlattenDepth: int(^uint(0) >> 1),
		Limits:       DefaultLimits(),
	}
}

func DefaultDecoderOptions() DecoderOptions {
	return DecoderOptions{IndentSize: 2, Mode: DecodeStrict, Limits: DefaultLimits()}
}

func normalizeEncoderOptions(opts EncoderOptions) EncoderOptions {
	if opts.IndentSize == 0 {
		opts.IndentSize = 2
	}
	if opts.Delimiter == 0 {
		opts.Delimiter = DelimiterComma
	}
	if opts.Limits.unlimited {
		opts.Limits = Limits{unlimited: true}
	} else if opts.Limits == (Limits{}) {
		opts.Limits = DefaultLimits()
	}
	return opts
}

func normalizeDecoderOptions(opts DecoderOptions) DecoderOptions {
	if opts.IndentSize == 0 {
		opts.IndentSize = 2
	}
	if opts.Limits.unlimited {
		opts.Limits = Limits{unlimited: true}
	} else if opts.Limits == (Limits{}) {
		opts.Limits = DefaultLimits()
	}
	return opts
}

func validateEncoderOptions(opts EncoderOptions) error {
	if opts.IndentSize <= 0 {
		return toonError(CodeInvalidOption, 0, 0, "indent size must be positive")
	}
	if opts.Delimiter != DelimiterComma && opts.Delimiter != DelimiterTab && opts.Delimiter != DelimiterPipe {
		return toonError(CodeInvalidOption, 0, 0, "delimiter must be comma, tab, or pipe")
	}
	if opts.KeyFolding != KeyFoldingOff && opts.KeyFolding != KeyFoldingSafe {
		return toonError(CodeInvalidOption, 0, 0, "unknown key folding mode")
	}
	if opts.FlattenDepth < 0 {
		return toonError(CodeInvalidOption, 0, 0, "flatten depth cannot be negative")
	}
	if opts.Limits.MaxLineBytes > 0 && opts.IndentSize > opts.Limits.MaxLineBytes {
		return toonError(CodeInvalidOption, 0, 0, "indent size exceeds the line limit")
	}
	if opts.Limits.MaxLineBytes > 0 && opts.Limits.MaxDepth == 0 {
		return toonError(CodeInvalidOption, 0, 0, "a line limit requires a finite depth limit")
	}
	if opts.Limits.MaxLineBytes > 0 && opts.Limits.MaxDepth > 0 &&
		opts.IndentSize > opts.Limits.MaxLineBytes/opts.Limits.MaxDepth {
		return toonError(CodeInvalidOption, 0, 0, "maximum indentation exceeds the line limit")
	}
	return validateLimits(opts.Limits)
}

func validateDecoderOptions(opts DecoderOptions) error {
	if opts.IndentSize <= 0 {
		return toonError(CodeInvalidOption, 0, 0, "indent size must be positive")
	}
	if opts.Mode != DecodeStrict && opts.Mode != DecodeLenient {
		return toonError(CodeInvalidOption, 0, 0, "unknown decode mode")
	}
	if opts.ExpandPaths != ExpandPathsOff && opts.ExpandPaths != ExpandPathsSafe {
		return toonError(CodeInvalidOption, 0, 0, "unknown path expansion mode")
	}
	return validateLimits(opts.Limits)
}

func validateLimits(limits Limits) error {
	values := []int{limits.MaxInputBytes, limits.MaxOutputBytes, limits.MaxDepth, limits.MaxArrayLen, limits.MaxObjectKeys, limits.MaxValues, limits.MaxLineBytes, limits.MaxStringBytes}
	for _, limit := range values {
		if limit < 0 {
			return toonError(CodeInvalidOption, 0, 0, "limits cannot be negative")
		}
	}
	return nil
}
