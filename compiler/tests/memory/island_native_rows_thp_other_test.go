//go:build !linux

package memory_test

import "errors"

func islandNativeRowsDisableTHPV14() (string, error) {
	return "", errors.New("PR_SET_THP_DISABLE requires Linux")
}
