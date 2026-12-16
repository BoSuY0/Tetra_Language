//go:build !linux

package localbenchmarktier1

import (
	"fmt"
	"time"

	"tetra_language/tools/internal/rsstelemetry"
)

func runCommandWithRSS(
	timeout time.Duration, argv, env []string, program string,
) ([]byte, []byte, int, time.Duration, rsstelemetry.Sample, error) {
	return nil, nil, -1, 0, rsstelemetry.Sample{}, fmt.Errorf("exit RSS requires Linux")
}
