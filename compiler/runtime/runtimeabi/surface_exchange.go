package runtimeabi

// SurfaceLinuxDispatchSymbol is the only C entry of the packaged Linux graph host.
const SurfaceLinuxDispatchSymbol = "tetra_surface_linux"

// SurfaceWebDispatchSymbol is the only packet import of the browser graph host.
const SurfaceWebDispatchSymbol = "tetra_surface_web"

const (
	SurfaceWebPollSymbol       = "tetra_surface_web_poll_frame"
	SurfaceWaitBuiltin         = "core.surface_wait_frame"
	SurfaceExchangeBuiltin     = "core.surface_exchange"
	SurfaceExchangeTextBuiltin = "core.surface_exchange_text"
)
