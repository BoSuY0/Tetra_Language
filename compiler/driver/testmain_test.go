package driver

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// The driver tests share compiler/testdata with the other compiler suites.
	if err := os.Chdir(".."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
