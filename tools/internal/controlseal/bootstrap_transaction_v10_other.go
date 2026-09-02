//go:build !linux || !amd64

package controlseal

func RunBootstrapCapabilityTransactionV10(
	BootstrapCapabilityTransactionInputV10,
) (BootstrapCapabilityTransactionResultV10, error) {
	return BootstrapCapabilityTransactionResultV10{},
		failure("CSE3002", "C10 bootstrap transaction requires Linux x86-64")
}
