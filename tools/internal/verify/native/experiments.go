package native

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"text/scanner"

	"tetra_language/tools/internal/verify/testreport"
)

type mutation struct {
	offset, line int
	from, to     string
}

// Only change tokens in production code. Leave literals, comments, test
// bodies, benchmark bodies, arrows and compound assignments alone.
func candidates(source []byte, limit int) ([]mutation, error) {
	var s scanner.Scanner
	s.Init(bytes.NewReader(source))
	s.Mode = scanner.GoTokens
	s.Error = func(*scanner.Scanner, string) {}
	var changes []mutation
	inTest := false
	previous := ""
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		value := s.TokenText()
		offset, line := s.Offset, s.Line
		if s.Column == 1 {
			inTest = value == "test" || value == "bench"
		}
		if inTest {
			continue
		}
		to := ""
		switch value {
		case "true":
			to = "false"
		case "false":
			to = "true"
		case "=", "!":
			if s.Peek() == '=' {
				s.Next()
				value += "="
				to = "!="
				if value == "!=" {
					to = "=="
				}
			}
		case "+", "-":
			if s.Peek() != '=' && s.Peek() != '>' {
				to = "-"
				if value == "-" {
					to = "+"
					switch previous {
					case "(", ",", "=", "return", "[", ":", "==", "!=":
						to = "0 + "
					}
				}
			}
		}
		previous = value
		if to != "" {
			changes = append(changes, mutation{offset, line, value, to})
			if len(changes) == limit {
				break
			}
		}
	}
	if s.ErrorCount != 0 {
		return nil, errors.New("unsupported source tokens for mutation")
	}
	if len(changes) == 0 {
		return nil, errors.New("no supported mutations in production code")
	}
	return changes, nil
}

func (v engine) mutate(dir, path string, source []byte, limit int) (bool, error) {
	changes, err := candidates(source, limit)
	if err != nil {
		return false, err
	}
	before, err := v.inventory(dir, roots)
	if err != nil {
		return false, err
	}
	baseline, _, err := v.test(dir, roots, before)
	if err != nil {
		return false, err
	}
	if baseline.Failed != 0 {
		return false, errors.New("mutation requires a passing baseline")
	}
	killed, survived, invalid := 0, 0, 0
	for _, m := range changes {
		data := append(bytes.Clone(source[:m.offset]), m.to...)
		data = append(data, source[m.offset+len(m.from):]...)
		if err := os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
			return false, err
		}
		fmt.Fprintf(v.out, "%s:%d %s -> %s ", path, m.line, m.from, m.to)
		next, err := v.inventory(dir, roots)
		if err != nil {
			var rejected *compileError
			if !errors.As(err, &rejected) {
				return false, err
			}
			fmt.Fprintln(v.out, "invalid")
			invalid++
			continue
		}
		paths, want := affected(before, next)
		if len(want) == 0 {
			fmt.Fprintln(v.out, "survived (no dependent test)")
			survived++
			continue
		}
		trial := v
		trial.diag = io.Discard
		report, _, err := trial.test(dir, paths, want)
		if err != nil {
			return false, err
		}
		if report.Failed > 0 {
			fmt.Fprintln(v.out, "killed")
			killed++
		} else {
			fmt.Fprintln(v.out, "survived")
			survived++
		}
	}
	fmt.Fprintf(v.out, "killed=%d survived=%d invalid=%d\n", killed, survived, invalid)
	return killed > 0 && survived == 0, nil
}

func samples(seed int64, count, bound int) []int {
	rng := rand.New(rand.NewSource(seed))
	values := []int{0, bound, -bound, 1, -1}
	for len(values) < count {
		values = append(values, rng.Intn(bound*2+1)-bound)
	}
	return values[:count]
}

// Keep an observed failure as the upper endpoint. This is a local shrink
// toward zero, not a claim of global minimality for non-monotone predicates.
func shrink(value int, fails func(int) (bool, error)) (int, error) {
	if value == 0 {
		return 0, nil
	}
	zero, err := fails(0)
	if err != nil || zero {
		return 0, err
	}
	low, high := 0, value
	for high-low > 1 || low-high > 1 {
		mid := low + (high-low)/2
		bad, err := fails(mid)
		if err != nil {
			return 0, err
		}
		if bad {
			high = mid
		} else {
			low = mid
		}
	}
	return high, nil
}

func propertySource(source []byte, values []int) []byte {
	var data bytes.Buffer
	data.Write(source)
	for i, x := range values {
		fmt.Fprintf(&data, "\n\ntest \"generated %d\":\n    expect invariant(%d)\n", i, x)
	}
	return data.Bytes()
}

func (v engine) property(dir string, source []byte, seed int64, count, bound int) (bool, error) {
	path := "examples/verify_property.t4"
	paths := []string{path}
	if _, err := os.Lstat(filepath.Join(dir, path)); !os.IsNotExist(err) {
		return false, errors.New("reserved property filename is occupied")
	}
	v.diag = io.Discard
	trial := func(values []int) (int, error) {
		data := propertySource(source, values)
		if err := os.WriteFile(filepath.Join(dir, path), data, 0600); err != nil {
			return -1, err
		}
		tests, err := v.inventory(dir, paths)
		if err != nil {
			return -1, err
		}
		if len(tests) != len(values) {
			return -1, errors.New("property source must contain no tests")
		}
		report, _, err := v.test(dir, paths, tests)
		if err != nil {
			return -1, err
		}
		return firstFailure(report)
	}
	cases := samples(seed, count, bound)
	index, err := trial(cases)
	if err != nil {
		return false, err
	}
	fmt.Fprintf(v.out, "seed=%d cases=%d bound=%d\n", seed, count, bound)
	if index < 0 {
		return true, nil
	}
	fails := func(x int) (bool, error) {
		i, err := trial([]int{x})
		return i == 0, err
	}
	value := cases[index]
	stable, err := fails(value)
	if err != nil {
		return false, err
	}
	if !stable {
		return false, errors.New("generated failure did not reproduce")
	}
	smallest, err := shrink(value, fails)
	if err != nil {
		return false, err
	}
	f, err := os.CreateTemp(v.home, "counterexample-*.t4")
	if err != nil {
		return false, err
	}
	_, err = f.Write(propertySource(source, []int{smallest}))
	closeErr := f.Close()
	if err != nil {
		return false, err
	}
	if closeErr != nil {
		return false, closeErr
	}
	fmt.Fprintf(v.out, "input=%d shrunk=%d replay=%s\n", value, smallest, f.Name())
	return false, nil
}

func firstFailure(report testreport.Envelope) (int, error) {
	first := -1
	for i, r := range report.Results {
		if !r.Passed {
			if *r.ExitCode != 1 {
				return -1, fmt.Errorf("property execution: %s", r.Error)
			}
			if first < 0 {
				first = i
			}
		}
	}
	return first, nil
}
