//go:build !linux || !amd64

package controlseal

func ReceiveAndAcceptCaptureReadyV11(
	CaptureReadyExpectationV11,
) (CaptureReadyAdmissionResultV11, error) {
	return CaptureReadyAdmissionResultV11{},
		failure("CSE3001", "C11 Ready admission requires Linux x86-64")
}
