package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"tetra_language/tools/internal/memoryclosurebaseline"
)

func main() {
	outDir := flag.String("out-dir", "", "output artifact directory")
	allocations := flag.Int("allocations", 20000, "small-heap allocations")
	allocationBytes := flag.Int("allocation-bytes", 4096, "bytes per allocation")
	touchStride := flag.Int("touch-stride", 64, "bytes between dynamic payload touches")
	innerSpin := flag.Int("inner-spin", 500, "spin iterations after each allocation")
	holdSpin := flag.Int("hold-spin", 100000000, "post-churn hold iterations")
	sampleInterval := flag.Duration("sample-interval", 500*time.Microsecond, "RSS interval")
	timeout := flag.Duration("timeout", 30*time.Second, "process timeout")
	flag.Parse()
	if strings.TrimSpace(*outDir) == "" {
		fmt.Fprintln(os.Stderr, "--out-dir is required")
		os.Exit(2)
	}
	command := []string{
		"go", "run", "-buildvcs=false",
		"./tools/cmd/memory-closure-runtime-baseline",
		"--out-dir", *outDir,
		"--allocations", strconv.Itoa(*allocations),
		"--allocation-bytes", strconv.Itoa(*allocationBytes),
		"--touch-stride", strconv.Itoa(*touchStride),
		"--inner-spin", strconv.Itoa(*innerSpin),
		"--hold-spin", strconv.Itoa(*holdSpin),
		"--sample-interval", sampleInterval.String(),
		"--timeout", timeout.String(),
	}
	gitHead, err := gitOutput("rev-parse", "HEAD")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	gitStatus, err := gitOutput("status", "--short")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	result, err := memoryclosurebaseline.Run(memoryclosurebaseline.Options{
		OutDir:          *outDir,
		Allocations:     *allocations,
		AllocationBytes: *allocationBytes,
		TouchStride:     *touchStride,
		InnerSpin:       *innerSpin,
		HoldSpin:        *holdSpin,
		SampleInterval:  *sampleInterval,
		Timeout:         *timeout,
		GitHead:         gitHead,
		GitStatusShort:  gitStatus,
		Command:         command,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(result.ManifestPath)
}

func gitOutput(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf(
			"git %s: %w: %s",
			strings.Join(args, " "),
			err,
			strings.TrimSpace(stderr.String()),
		)
	}
	return strings.TrimSpace(stdout.String()), nil
}
