//go:build linux && amd64

package main

import "testing"

func TestParseOptionsRequiresExactRowSevenDescriptorProfile(t *testing.T) {
	args := []string{
		"--publication-root-fd=10",
		"--qualification-fd=11",
		"--architecture-reviews-fd=12",
		"--production-reviews-fd=13",
		"--receipt-fd=14",
		"--staging-root-fd=15",
		"--candidate-fd=16",
		"--source-set-fd=17",
	}
	if _, err := parseOptions(args); err != nil {
		t.Fatal(err)
	}
	args[7] = "--source-set-fd=18"
	if _, err := parseOptions(args); err == nil {
		t.Fatal("publisher accepted a substituted descriptor")
	}
}

func TestClassifyPublicationFailureIsClosed(t *testing.T) {
	for _, value := range []struct {
		message string
		want    string
	}{
		{"A8_PRODUCT_LOCK_TIMEOUT", "A8_PRODUCT_LOCK_TIMEOUT"},
		{"unknown syscall failure", "A8_PRODUCT_PUBLICATION_IO_FAILED"},
	} {
		if got := classifyPublicationFailure(assertionError(value.message)); got != value.want {
			t.Fatalf("classify %q: got %q want %q", value.message, got, value.want)
		}
	}
}

type assertionError string

func (value assertionError) Error() string {
	return string(value)
}
