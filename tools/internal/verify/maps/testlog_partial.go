package maps

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// captureFreeRunTestLog retains Go file accesses that may have happened while
// a thread had no syscall stops. A log entry has no result or timestamp, so an
// otherwise unobserved mutable input cannot be safely reconstructed later.
func captureFreeRunTestLog(items map[string]string, root string, env map[string]string,
	observation Observation) error {
	scratchPaths := make(map[string]bool, len(observation.ScratchPaths))
	for _, path := range observation.ScratchPaths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
			return fmt.Errorf("invalid created scratch path %q", path)
		}
		scratchPaths[path] = true
	}
	excluded := append([]string(nil), observation.ExcludedRoots...)
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOROOT"} {
		excluded = append(excluded, env[name])
	}
	seen := make(map[string]ObservedInput)
	for _, input := range observation.ObservedInputs {
		seen[input.Operation+"\x00"+input.Path] = input
	}
	workDir := filepath.Join(observation.RecordedRoot, observation.WorkDir)
	scanner := bufio.NewScanner(strings.NewReader(string(observation.TestLog)))
	scanner.Buffer(make([]byte, 4096), 4*1024*1024)
	if !scanner.Scan() || scanner.Text() != "# test log" {
		return fmt.Errorf("invalid test log")
	}
	for scanner.Scan() {
		op, name, ok := strings.Cut(scanner.Text(), " ")
		if !ok || name == "" {
			return fmt.Errorf("invalid test log record")
		}
		if op == "getenv" {
			continue
		}
		if op != "open" && op != "stat" && op != "chdir" {
			return fmt.Errorf("unknown test log operation %q", op)
		}
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(workDir, path)
		}
		path = filepath.Clean(path)
		operation := "lookup"
		if op == "open" {
			operation = "open"
		}
		if op == "chdir" {
			known, observed := seen[operation+"\x00"+path]
			if (!observed || known.Errno != 0) && !createdScratchPath(path, scratchPaths) {
				return fmt.Errorf("free-run test log cannot establish chdir result: %s", path)
			}
			workDir = path
		}
		if createdScratchPath(path, scratchPaths) || ExcludedPath("", path, nil) {
			continue
		}
		if (path == filepath.Clean(env["TMPDIR"]) || path == filepath.Clean(env["GOTMPDIR"])) &&
			filepath.IsAbs(path) {
			continue
		}
		if ExcludedPath(observation.RecordedRoot, path, excluded) {
			if op == "open" {
				return fmt.Errorf("detached child may have written an input in excluded scratch")
			}
			continue
		}
		rel, err := filepath.Rel(observation.RecordedRoot, path)
		inImage := err == nil && (rel == "." || safeRelative(rel))
		actual := path
		if inImage {
			actual = filepath.Join(root, rel)
		}
		known, observed := seen[operation+"\x00"+path]
		if !observed && op == "open" {
			known, observed = seen["execute\x00"+path]
		}
		if !observed && op == "open" {
			link, linkObserved := seen["lookup\x00"+path]
			resolved, resolveErr := filepath.EvalSymlinks(path)
			if linkObserved && link.Errno == 0 && link.Snapshot != "" && resolveErr == nil {
				known, observed = seen["execute\x00"+resolved]
			}
		}
		if observed {
			if op != "open" || known.Errno != 0 {
				continue
			}
			info, statErr := os.Stat(actual)
			if statErr != nil || !info.IsDir() {
				continue
			}
			// An open in the Go log may lead to a directory listing during
			// free run, even if an earlier open was observed by ptrace.
			if !inImage {
				known.Operation = "listing"
				if err := CheckMutableInputs(root, []ObservedInput{known}, excluded...); err != nil {
					return err
				}
				value, err := observedValue(path, "listing")
				if err != nil {
					return err
				}
				items["testlog:listing:external:"+path] = hash([]byte(value))
				continue
			}
		}
		if !inImage {
			return fmt.Errorf("free-run test log has an unobserved mutable input: %s", path)
		}
		resolved, links, state, err := resolveObservedPath(root, actual, excluded)
		if err != nil {
			return err
		}
		if state == "excluded" && op == "open" {
			return fmt.Errorf("detached child may have written an input in excluded scratch")
		}
		value := state
		if state == "present" {
			inside, err := filepath.Rel(root, resolved)
			if err != nil || (inside != "." && !safeRelative(inside)) {
				return fmt.Errorf("free-run test log resolves to a mutable input: %s", path)
			}
			if op == "open" {
				info, err := os.Stat(resolved)
				if err != nil {
					return err
				}
				if info.IsDir() {
					operation = "listing"
				}
			}
			value, err = observedValue(resolved, operation)
			if err != nil {
				return err
			}
		}
		items["testlog:"+op+":image:"+rel] = hash([]byte(links + "\n" + value))
	}
	return scanner.Err()
}

func createdScratchPath(path string, created map[string]bool) bool {
	for filepath.IsAbs(path) {
		if created[path] {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	return false
}
