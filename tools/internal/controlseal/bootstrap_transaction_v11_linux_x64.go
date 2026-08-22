//go:build linux && amd64

package controlseal

// RunBootstrapCapabilityTransactionV11 verifies the C11 resource closure
// before sending either PREPARE packet, then runs the unchanged exact wire
// transaction.
func RunBootstrapCapabilityTransactionV11(
	input BootstrapCapabilityTransactionInputV11,
) (BootstrapCapabilityTransactionResultV11, error) {
	var result BootstrapCapabilityTransactionResultV11
	transaction, resourceReceiptSHA256, err := validateBootstrapTransactionInputV11(input)
	if err != nil {
		return result, err
	}
	base, err := RunBootstrapCapabilityTransactionV10(transaction)
	if err != nil {
		return result, err
	}
	result.BootstrapCapabilityTransactionResultV10 = base
	result.ResourceReceiptSHA256 = resourceReceiptSHA256
	return result, nil
}
