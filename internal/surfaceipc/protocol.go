// Package surfaceipc defines the wire limits shared by the Surface host and client.
package surfaceipc

const (
	// MaxFrameBytes applies to the payload in either direction. It allows 4K RGBA frames.
	MaxFrameBytes = 64 * 1024 * 1024
	// RecordBytes keeps each payload record below the Unix socket send buffer limit.
	RecordBytes = 64 * 1024
)
