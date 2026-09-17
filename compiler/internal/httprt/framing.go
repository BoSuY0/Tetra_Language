package httprt

// requestFraming applies the same strict framing rules to both HTTP parsers.
// Duplicate framing fields are rejected, even when their values match.
type requestFraming struct {
	contentLength       int
	hasContentLength    bool
	hasTransferEncoding bool
}

func (f *requestFraming) add(name, value []byte, limits Limits) error {
	switch {
	case asciiEqualFoldBytesString(name, "Content-Length"):
		if f.hasContentLength || f.hasTransferEncoding {
			return ErrMalformedHeader
		}
		n, ok := parseNonNegativeIntBytes(value)
		if !ok {
			return ErrMalformedHeader
		}
		if n > limits.MaxBodyBytes {
			return ErrBodyTooLarge
		}
		f.hasContentLength = true
		f.contentLength = n
	case asciiEqualFoldBytesString(name, "Transfer-Encoding"):
		if f.hasTransferEncoding || f.hasContentLength {
			return ErrMalformedHeader
		}
		// Preserve the existing identity-only subset; chunked is unsupported.
		if !asciiEqualFoldBytesString(value, "identity") {
			return ErrUnsupportedTransferEncoding
		}
		f.hasTransferEncoding = true
	}
	return nil
}
