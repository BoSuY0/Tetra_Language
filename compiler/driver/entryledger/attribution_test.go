package entryledger

import (
	"os"
	"testing"
)

func TestAttributionGoroutine(t *testing.T) {
	if os.Getenv("TETRA_TEST_ENTRY_TEST") != "" {
		t.Skip("test identity is explicitly supplied")
	}
	if got := testName(); got != t.Name() {
		t.Fatalf("direct attribution = %q", got)
	}
	result := make(chan string, 1)
	go func() { result <- testName() }()
	if got := <-result; got != "unknown" {
		t.Fatalf("goroutine attribution = %q, want unknown", got)
	}
}

func TestAttributionParallel(t *testing.T) {
	if os.Getenv("TETRA_TEST_ENTRY_TEST") != "" {
		t.Skip("test identity is explicitly supplied")
	}
	t.Parallel()
	if got := testName(); got != t.Name() {
		t.Fatalf("parallel test attribution = %q", got)
	}
	t.Run("child", func(t *testing.T) {
		t.Parallel()
		if got := testName(); got != "unknown" {
			t.Fatalf("parallel subtest attribution = %q, want unknown", got)
		}
	})
}
