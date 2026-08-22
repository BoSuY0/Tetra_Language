//go:build !linux || !amd64

package controlseal

func LaunchProtectedEndpointV1(int, string) (ProtectedEndpointV1, error) {
	return ProtectedEndpointV1{}, failure("CSE3001", "protected endpoint launch requires Linux x86-64")
}

func RunEndpointExecHelperV1(arguments []string) (bool, error) {
	if len(arguments) == 0 || arguments[0] != endpointExecHelperArgumentV1 {
		return false, nil
	}
	return true, failure("CSE3001", "protected endpoint exec requires Linux x86-64")
}
