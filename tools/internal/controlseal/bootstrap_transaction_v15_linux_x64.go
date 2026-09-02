//go:build linux && amd64

package controlseal

// RunBootstrapCapabilityTransactionV15 replays the active C17 static and
// resource authority. It sends worker COMMIT before candidate COMMIT so the
// candidate receipt proves that both controller sends completed.
func RunBootstrapCapabilityTransactionV15(
	input BootstrapCapabilityTransactionInputV15,
) (BootstrapCapabilityTransactionResultV15, error) {
	var result BootstrapCapabilityTransactionResultV15
	legacy := bootstrapCapabilityTransactionInputV14FromV15(input)
	transaction, resourceReceiptSHA256, err :=
		validateBootstrapTransactionInputV14WithAuthority(
			legacy,
			"C15",
			func() error {
				return ValidateCaptureRuntimeInputDigestsV15(
					input.Closure.Contract,
					input.Closure.Inputs,
				)
			},
		)
	if err != nil {
		return result, err
	}
	base, err := runBootstrapCapabilityTransactionV10(transaction, true)
	if err != nil {
		return result, err
	}
	result.BootstrapCapabilityTransactionResultV10 = base
	result.ResourceReceiptSHA256 = resourceReceiptSHA256
	return result, nil
}
