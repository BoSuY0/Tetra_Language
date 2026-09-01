//go:build !linux

package controlseal

func LoadRuntimeInputClosureV6(
	int,
	RuntimeInputFDsV6,
) (RuntimeInputClosureV6, error) {
	return RuntimeInputClosureV6{}, failure("CSE3001", "C6 runtime inputs require Linux")
}

func LoadRuntimeInputClosureV7(
	int,
	RuntimeInputFDsV7,
) (RuntimeInputClosureV7, error) {
	return RuntimeInputClosureV7{}, failure("CSE3001", "C7 runtime inputs require Linux")
}

func LoadCaptureRuntimeInputClosureV8(
	int,
	RuntimeInputFDsV8,
) (RuntimeInputClosureV8, error) {
	return RuntimeInputClosureV8{}, failure("CSE3001", "C8 runtime inputs require Linux")
}

func LoadValidatorRuntimeInputClosureV8(
	int,
	RuntimeInputFDsV8,
) (RuntimeInputClosureV8, error) {
	return RuntimeInputClosureV8{}, failure("CSE3001", "C8 runtime inputs require Linux")
}

func LoadCaptureRuntimeInputClosureV9(
	int,
	RuntimeInputFDsV9,
) (RuntimeInputClosureV9, error) {
	return RuntimeInputClosureV9{},
		failure("CSE3001", "C9 runtime input closure requires Linux")
}

func LoadValidatorRuntimeInputClosureV9(
	int,
	RuntimeInputFDsV9,
) (RuntimeInputClosureV9, error) {
	return RuntimeInputClosureV9{},
		failure("CSE3001", "C9 runtime input closure requires Linux")
}

func LoadCaptureRuntimeInputClosureV10(
	int,
	RuntimeInputFDsV10,
) (RuntimeInputClosureV10, error) {
	return RuntimeInputClosureV10{},
		failure("CSE3001", "C10 runtime input closure requires Linux")
}

func LoadValidatorRuntimeInputClosureV10(
	int,
	RuntimeInputFDsV10,
) (RuntimeInputClosureV10, error) {
	return RuntimeInputClosureV10{},
		failure("CSE3001", "C10 runtime input closure requires Linux")
}

func LoadCaptureRuntimeInputClosureV11(
	int,
	RuntimeInputFDsV11,
) (RuntimeInputClosureV11, error) {
	return RuntimeInputClosureV11{},
		failure("CSE3001", "C11 runtime input closure requires Linux")
}

func LoadValidatorRuntimeInputClosureV11(
	int,
	RuntimeInputFDsV11,
) (RuntimeInputClosureV11, error) {
	return RuntimeInputClosureV11{},
		failure("CSE3001", "C11 runtime input closure requires Linux")
}

func LoadCaptureRuntimeInputClosureV13(
	int,
	RuntimeInputFDsV13,
) (RuntimeInputClosureV13, error) {
	return RuntimeInputClosureV13{},
		failure("CSE3001", "C13 runtime input closure requires Linux")
}

func LoadValidatorRuntimeInputClosureV13(
	int,
	RuntimeInputFDsV13,
) (RuntimeInputClosureV13, error) {
	return RuntimeInputClosureV13{},
		failure("CSE3001", "C13 runtime input closure requires Linux")
}

func LoadCaptureRuntimeInputClosureV14(
	int,
	RuntimeInputFDsV14,
) (RuntimeInputClosureV14, error) {
	return RuntimeInputClosureV14{},
		failure("CSE3001", "C14 runtime input closure requires Linux")
}

func LoadValidatorRuntimeInputClosureV14(
	int,
	RuntimeInputFDsV14,
) (RuntimeInputClosureV14, error) {
	return RuntimeInputClosureV14{},
		failure("CSE3001", "C14 runtime input closure requires Linux")
}

func LoadCaptureRuntimeInputClosureV15(
	int,
	RuntimeInputFDsV15,
) (RuntimeInputClosureV15, error) {
	return RuntimeInputClosureV15{},
		failure("CSE3001", "C15 runtime input closure requires Linux")
}

func LoadValidatorRuntimeInputClosureV15(
	int,
	RuntimeInputFDsV15,
) (RuntimeInputClosureV15, error) {
	return RuntimeInputClosureV15{},
		failure("CSE3001", "C15 runtime input closure requires Linux")
}

func WriteNewOutputFDV6(int, []byte, int64) error {
	return failure("CSE3001", "C6 runtime output requires Linux")
}
