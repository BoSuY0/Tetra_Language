package testrun

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"tetra_language/internal/evidencestop"
)

type Execution struct {
	Stdout, Stderr []byte
	Code           int
	Err            error
	Duration       time.Duration
}

// Run dispatches isolated invocations of one runner and returns results in test order.
func Run(count, jobs int, fn func(int) Execution) []Execution {
	results := make([]Execution, count)
	pending := make(chan int)
	var workers sync.WaitGroup
	for i := 0; i < jobs && i < count; i++ {
		workers.Go(func() {
			for index := range pending {
				results[index] = fn(index)
			}
		})
	}
	for i := range results {
		pending <- i
	}
	close(pending)
	workers.Wait()
	return results
}

func Invoke(
	path, dir string, timeout time.Duration, selector, iterations int, selectorInput bool,
	legacy func(string, io.Writer, io.Writer) int,
) Execution {
	var stdout, stderr limitedOutput
	start := time.Now()
	result := Execution{}
	if legacy != nil {
		result.Code = legacy(path, &stdout, &stderr)
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		err := evidencestop.RunRetryLaunch(func() *exec.Cmd {
			cmd := exec.CommandContext(ctx, path)
			cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &stdout, &stderr
			// Do not wait indefinitely for descendants that inherited an output pipe.
			cmd.WaitDelay = 200 * time.Millisecond
			if selectorInput {
				var input [8]byte
				binary.LittleEndian.PutUint32(input[:4], uint32(selector))
				binary.LittleEndian.PutUint32(input[4:], uint32(iterations))
				cmd.Stdin = bytes.NewReader(input[:])
			}
			return cmd
		})
		if ctx.Err() != nil {
			result.Code, result.Err = 124, fmt.Errorf("timed out after %s", timeout)
		} else if exit, ok := err.(*exec.ExitError); ok {
			result.Code = exit.ExitCode()
			if result.Code < 0 {
				result.Code, result.Err = 1, err
			}
		} else if err != nil {
			result.Code, result.Err = 1, err
		}
	}
	result.Duration = time.Since(start)
	result.Stdout, result.Stderr = stdout.captured(), stderr.captured()
	return result
}

type limitedOutput struct {
	b         bytes.Buffer
	truncated bool
}

func (out *limitedOutput) Write(p []byte) (int, error) {
	const max = 1 << 20
	if len(p) > max-out.b.Len() {
		out.truncated = true
		_, _ = out.b.Write(p[:max-out.b.Len()])
	} else {
		_, _ = out.b.Write(p)
	}
	return len(p), nil
}

func (out *limitedOutput) captured() []byte {
	if out.truncated {
		out.b.WriteString("\n(output truncated at 1 MiB)\n")
	}
	return out.b.Bytes()
}
