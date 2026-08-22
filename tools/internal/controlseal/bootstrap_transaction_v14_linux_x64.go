//go:build linux && amd64

package controlseal

// RunBootstrapCapabilityTransactionV14 verifies the C14 resource closure
// before sending either PREPARE packet, then runs the unchanged exact wire
// transaction.
func RunBootstrapCapabilityTransactionV14(
	input BootstrapCapabilityTransactionInputV14,
) (BootstrapCapabilityTransactionResultV14, error) {
	var result BootstrapCapabilityTransactionResultV14
	transaction, resourceReceiptSHA256, err := validateBootstrapTransactionInputV14(input)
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
