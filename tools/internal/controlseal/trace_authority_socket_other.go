//go:build !linux || !amd64

package controlseal

// ExchangeTraceAuthorityV1 has no compatibility fallback outside Linux x86-64.
func ExchangeTraceAuthorityV1(
	TraceAuthorityExchangeInputV1,
) (TraceAuthorityTranscriptV1, error) {
	return TraceAuthorityTranscriptV1{},
		failure("CSE3001", "C6 trace-authority exchange requires Linux x86-64")
}

func ExchangeTraceAuthorityV8(
	TraceAuthorityExchangeInputV8,
) (TraceAuthorityTranscriptV1, error) {
	return TraceAuthorityTranscriptV1{},
		failure("CSE3001", "C8 trace-authority exchange requires Linux x86-64")
}

func ExchangeTraceAuthorityV9(
	TraceAuthorityExchangeInputV9,
) (TraceAuthorityTranscriptV1, error) {
	return TraceAuthorityTranscriptV1{},
		failure("CSE3001", "C9 trace-authority exchange requires Linux x86-64")
}

func ExchangeTraceAuthorityV10(
	TraceAuthorityExchangeInputV10,
) (TraceAuthorityTranscriptV1, error) {
	return TraceAuthorityTranscriptV1{},
		failure("CSE3001", "C10 trace-authority exchange requires Linux x86-64")
}

func ExchangeTraceAuthorityV11(
	TraceAuthorityExchangeInputV11,
) (TraceAuthorityTranscriptV1, error) {
	return TraceAuthorityTranscriptV1{},
		failure("CSE3001", "C11 trace-authority exchange requires Linux x86-64")
}

func ExchangeTraceAuthorityV14(
	TraceAuthorityExchangeInputV14,
) (TraceAuthorityTranscriptV1, error) {
	return TraceAuthorityTranscriptV1{},
		failure("CSE3001", "C14 trace-authority exchange requires Linux x86-64")
}

func ExchangeTraceAuthorityV15(
	TraceAuthorityExchangeInputV15,
) (TraceAuthorityTranscriptV1, error) {
	return TraceAuthorityTranscriptV1{},
		failure("CSE3001", "C15 trace-authority exchange requires Linux x86-64")
}
