package memory_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Observe only the native image after exec. wait4's historical peak can
// include the helper's Go heap before exec and obscure a small native loop.
func islandNativeFreshRSSV10(t *testing.T, binary string) int64 {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestIslandNativeFreshRSSHelperV10$", "-test.v")
	command.Env = append(os.Environ(), "TETRA_ISLAND_NATIVE_RSS_V10="+binary)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("fresh native RSS helper: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`native post-exec peak RSS: (\d+) KiB`).FindSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("fresh native helper did not report RSS:\n%s", output)
	}
	rss, err := strconv.ParseInt(string(match[1]), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("native post-exec peak RSS: %d KiB", rss)
	return rss
}

func TestIslandNativeFreshRSSHelperV10(t *testing.T) {
	binary := os.Getenv("TETRA_ISLAND_NATIVE_RSS_V10")
	if binary == "" {
		t.Skip("fresh-process helper only")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("native helper requires an absolute executable path")
	}
	command := exec.Command("prlimit", "--as=1638400000", "--", binary)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- command.Wait() }()
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	peak, samples := int64(0), 0
	process := fmt.Sprintf("/proc/%d/", command.Process.Pid)
	for {
		select {
		case err := <-finished:
			if err != nil || stdout.Len() != 0 || stderr.Len() != 0 {
				t.Fatalf("native loop exit=%v stdout=%q stderr=%q", err, stdout.Bytes(), stderr.Bytes())
			}
			if samples < 2 || peak <= 0 {
				t.Fatalf("native image had insufficient RSS samples: %d, peak=%d", samples, peak)
			}
			t.Logf("native post-exec peak RSS: %d KiB (%d samples)", peak, samples)
			return
		case <-timer.C:
			_ = command.Process.Kill()
			<-finished
			t.Fatal("native loop exceeded the unchanged 30-second limit")
		case <-ticker.C:
			executable, err := os.Readlink(process + "exe")
			if err != nil || executable != binary {
				continue
			}
			status, err := os.ReadFile(process + "status")
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(status), "\n") {
				fields := strings.Fields(line)
				if len(fields) == 3 && fields[0] == "VmRSS:" && fields[2] == "kB" {
					rss, err := strconv.ParseInt(fields[1], 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					if rss > peak {
						peak = rss
					}
					samples++
				}
			}
		}
	}
}
