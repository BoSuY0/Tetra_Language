package main

import (
	"bufio"
	"io"
	"strings"
)

// sealedWriteHint keeps the diagnostic line, including any path it names.
func sealedWriteHint(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(strings.ToLower(line), "read-only file system") ||
			strings.Contains(line, "EROFS") {
			return strings.TrimSpace(line) + "; the test wrote into the sealed tree; " +
				"declare an ignored output directory in scripts/ci/verify-slot-manifest.json " +
				"scratch, without tracked inputs"
		}
	}
	return ""
}

func testEventID(event testEvent) string {
	pkg := strings.TrimPrefix(event.Package, "tetra_language/")
	if pkg == "tetra_language" {
		pkg = "."
	} else if !strings.HasPrefix(pkg, "./") {
		pkg = "./" + pkg
	}
	if event.Test != "" {
		return pkg + "/" + event.Test
	}
	return pkg
}

func noteSealedWrite(found map[string]string, event testEvent) {
	if event.Action != "output" {
		return
	}
	if hint := sealedWriteHint(event.Output); hint != "" {
		found[testEventID(event)] = hint
	}
}

func sealedWriteFor(found map[string]string, id string) string {
	if hint := found[id]; hint != "" {
		return hint
	}
	for candidate, hint := range found {
		if strings.HasPrefix(candidate, id+"/") {
			return hint
		}
	}
	return ""
}

func readSealedWrites(r io.Reader) map[string]string {
	found := make(map[string]string)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	for scanner.Scan() {
		var event testEvent
		if decodeJSON(scanner.Bytes(), &event) == nil {
			noteSealedWrite(found, event)
		}
	}
	return found
}
