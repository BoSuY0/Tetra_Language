package wasm32_web

// surfaceHostV2BrowserBridgeSource is presentation and browser-input glue. The
// canonical CPU baseline remains in Tetra and writes BGRA pixels into the
// caller-owned framebuffer. A lazy WebGPU device may consume only its bounded,
// independently validated subset of the same canonical DisplayList.
import _ "embed"

//go:embed surface_host.js
var browserBridgeSource string

func surfaceHostV2BrowserBridgeSource() string { return browserBridgeSource }
