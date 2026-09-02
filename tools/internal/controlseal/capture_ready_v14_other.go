//go:build !linux || !amd64

package controlseal

func ReceiveAndAcceptCaptureReadyV14(
	CaptureReadyExpectationV14,
) (CaptureReadyAdmissionResultV14, error) {
	return CaptureReadyAdmissionResultV14{},
		failure("CSE3001", "C14 Ready admission requires Linux x86-64")
}
