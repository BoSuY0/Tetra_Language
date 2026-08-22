//go:build !linux || !amd64

package controlseal

func ReceiveAndAcceptCaptureReadyV15(
	CaptureReadyExpectationV15,
) (CaptureReadyAdmissionResultV15, error) {
	return CaptureReadyAdmissionResultV15{},
		failure("CSE3001", "C15 Ready admission requires Linux x86-64")
}
