//go:build !linux || !amd64

package controlseal

func RunCandidateReceiptReadbackBarrierV1(
	CandidateReceiptReadbackBarrierInputV1,
) (CandidateReceiptReadbackBarrierResultV1, error) {
	return CandidateReceiptReadbackBarrierResultV1{}, failure(
		"CSE3004",
		"candidate receipt barrier is available only on linux-x64",
	)
}
