//go:build !unix

package actornet

import "os"

func openBrokerExecutableFile(string) (*os.File, uint64, error) {
	return nil, 0, ErrBrokerControlInvalidV1
}

func verifyBrokerMemfdV1(*os.File, uint64) error {
	return ErrBrokerControlInvalidV1
}
