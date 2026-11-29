package entryledger

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// GlobDirectoryState records the result of the stat used by filepath.Glob.
// Other lookup errors are recorded but cannot yet be recreated in a replay.
func GlobDirectoryState(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "absent", nil
		}
		var errno syscall.Errno
		if errors.As(err, &errno) {
			return fmt.Sprintf("error:%d", errno), err
		}
		return "error:unknown", err
	}
	if info.IsDir() {
		return "directory", nil
	}
	if info.Mode().IsRegular() {
		return "regular", nil
	}
	return fmt.Sprintf("type:%x", uint32(info.Mode().Type())), nil
}

// recordGlobDirectory is called with build.mu held on both sides of the glob.
func (build *Build) recordGlobDirectory(pattern string) {
	dir := filepath.Dir(pattern)
	if strings.ContainsAny(dir, "*?[\\") {
		build.entry.Reason += "; directory lookup pattern is unsupported: " + pattern
		return
	}
	scope, name, err := build.statePath(dir)
	if err != nil {
		build.entry.Reason += "; directory lookup path cannot be captured: " + dir
		return
	}
	state, lookupErr := GlobDirectoryState(dir)
	file := InputFile{Class: "glob-directory", Scope: scope, Path: name, Lookup: state,
		Digest: Digest([]byte(state))}
	key := "glob-directory:" + scope + ":" + name
	if previous, ok := build.files[key]; ok && previous.Digest != file.Digest {
		build.entry.Reason += "; directory lookup changed during build: " + dir
	} else {
		build.files[key] = file
	}
	if lookupErr != nil {
		build.entry.Reason += "; directory lookup failed: " + dir
	}
	if state != "directory" && state != "regular" && state != "absent" {
		build.entry.Reason += "; directory lookup type cannot be replayed: " + dir
	}
	if state == "directory" {
		// Glob ignores directory-open and read errors. Do not turn one into an empty listing.
		if _, err := os.ReadDir(dir); err != nil {
			build.entry.Reason += "; directory listing cannot be read: " + dir
		}
	}
}
