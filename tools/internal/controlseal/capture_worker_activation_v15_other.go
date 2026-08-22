//go:build !linux || !amd64

package controlseal

// ValidateCaptureWorkerActivationInputV15 fails closed off the only supported
// production host.
func ValidateCaptureWorkerActivationInputV15(
	CaptureWorkerActivationInputV15,
) error {
	return failure("CSE3005", "capture worker activation requires linux/amd64")
}

// RunCaptureWorkerActivationV15 fails closed off the only supported
// production host.
func RunCaptureWorkerActivationV15(
	CaptureWorkerActivationInputV15,
) (CaptureWorkerActivationResultV15, error) {
	return CaptureWorkerActivationResultV15{TimerFD: -1},
		failure("CSE3005", "capture worker activation requires linux/amd64")
}
