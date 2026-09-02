//go:build !linux || !amd64

package controlseal

func ReceiveAndAcceptCaptureReadyV10(
	CaptureReadyExpectationV10,
) (CaptureReadyAdmissionResultV10, error) {
	return CaptureReadyAdmissionResultV10{},
		failure("CSE3001", "C10 Ready admission requires Linux x86-64")
}
