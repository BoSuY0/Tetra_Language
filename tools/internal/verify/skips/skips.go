// Package skips checks the exact test, reason, and independently observed condition for a skip.
package skips

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"runtime"
	"strings"

	"tetra_language/internal/strictjson"
)

// Entry permits one reason under one condition. Several entries may name the same test.
type Entry struct {
	Package      string    `json:"package"`
	Test         string    `json:"test"`
	Reason       string    `json:"reason,omitempty"`
	ReasonPrefix string    `json:"reason_prefix,omitempty"`
	When         Condition `json:"when"`
}

// Condition is a closed, independently evaluated skip rule.
type Condition struct {
	Kind     string   `json:"kind"`
	Names    []string `json:"names,omitempty"`
	Value    string   `json:"value,omitempty"`
	Decision string   `json:"decision,omitempty"`
	Ref      string   `json:"ref,omitempty"`
	OS       []string `json:"os,omitempty"`
	Arch     []string `json:"arch,omitempty"`
}

// Host describes the native test execution platform.
type Host struct{ OS, Arch string }

// CurrentHost returns the host used by the native verify process.
func CurrentHost() Host { return Host{OS: runtime.GOOS, Arch: runtime.GOARCH} }

var namePattern = regexp.MustCompile(`^(Test|Fuzz|Example)[A-Za-z0-9_]+(/[A-Za-z0-9_=-]+)*$`)
var packagePattern = regexp.MustCompile(`^\./[A-Za-z0-9_./-]+$`)
var envPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var knownOS = wordSet("aix android darwin dragonfly freebsd hurd illumos ios js linux " +
	"nacl netbsd openbsd plan9 solaris wasip1 windows zos")
var knownArch = wordSet("386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle " +
	"mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x " +
	"sparc sparc64 wasm")

func wordSet(s string) map[string]bool {
	result := map[string]bool{}
	for _, word := range strings.Fields(s) {
		result[word] = true
	}
	return result
}

// Load reads and validates approved skips from the shared inventory.
func Load(file string) ([]Entry, error) {
	var inventory struct {
		Entries []json.RawMessage `json:"approved_skips"`
	}
	limits := strictjson.UnlimitedLimits()
	if err := strictjson.DecodeExtensibleFile(file, &inventory, limits); err != nil {
		return nil, err
	}
	if inventory.Entries == nil {
		return nil, fmt.Errorf("approved_skips is missing")
	}
	entries := make([]Entry, 0, len(inventory.Entries))
	for _, raw := range inventory.Entries {
		var entry Entry
		if err := strictjson.Decode(raw, &entry, strictjson.UnlimitedLimits()); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, Validate(entries)
}

// Validate rejects malformed rules and duplicate alternatives.
func Validate(entries []Entry) error {
	seen := map[string]bool{}
	for _, entry := range entries {
		id := entry.Package + "/" + entry.Test
		clean := strings.TrimPrefix(entry.Package, "./")
		reason := entry.Reason + entry.ReasonPrefix
		if !packagePattern.MatchString(entry.Package) || path.Clean(clean) != clean ||
			!namePattern.MatchString(entry.Test) || (entry.Reason == "") == (entry.ReasonPrefix == "") ||
			strings.TrimSpace(reason) == "" || strings.ContainsAny(reason, "\r\n") {
			return fmt.Errorf("invalid approved skip %q", id)
		}
		if err := validateCondition(entry.When); err != nil {
			return fmt.Errorf("invalid approved skip %q: %w", id, err)
		}
		encoded, err := json.Marshal(entry)
		if err != nil || seen[string(encoded)] {
			return fmt.Errorf("duplicate approved skip %q", id)
		}
		seen[string(encoded)] = true
	}
	return nil
}

func validateCondition(w Condition) error {
	validNames := func(names []string, valid func(string) bool) bool {
		seen := map[string]bool{}
		for _, name := range names {
			if !valid(name) || seen[name] {
				return false
			}
			seen[name] = true
		}
		return len(names) > 0
	}
	noExtras := w.Decision == "" && w.Ref == "" && len(w.OS) == 0 && len(w.Arch) == 0
	switch w.Kind {
	case "env_unset", "env_not_value":
		if !noExtras || !validNames(w.Names, envPattern.MatchString) ||
			(w.Kind == "env_unset" && w.Value != "") ||
			(w.Kind == "env_not_value" && w.Value == "") || strings.ContainsAny(w.Value, "\r\n") {
			break
		}
		return nil
	case "no_wayland", "no_session_dbus":
		if noExtras && len(w.Names) == 0 && w.Value == "" {
			return nil
		}
	case "host_os_not", "host_arch_not":
		if w.Decision != "" || w.Ref != "" || len(w.Names) != 0 || w.Value != "" {
			break
		}
		if w.Kind == "host_os_not" && len(w.Arch) == 0 &&
			validNames(w.OS, func(v string) bool { return knownOS[v] }) {
			return nil
		}
		if w.Kind == "host_arch_not" && len(w.OS) == 0 &&
			validNames(w.Arch, func(v string) bool { return knownArch[v] }) {
			return nil
		}
	case "owner_decision":
		if len(w.Names) == 0 && w.Value == "" && len(w.OS) == 0 && len(w.Arch) == 0 &&
			strings.HasSuffix(w.Decision, ".") && strings.TrimSpace(w.Ref) != "" &&
			!strings.ContainsAny(w.Decision+w.Ref, "\r\n") {
			return nil
		}
	}
	return fmt.Errorf("invalid condition %q", w.Kind)
}

// Match returns only exact test names and exact reasons, or explicitly declared prefixes.
func Match(entries []Entry, pkg, test, message string) []Entry {
	var matched []Entry
	for _, entry := range entries {
		if entry.Package == pkg && entry.Test == test &&
			((entry.Reason != "" && entry.Reason == message) ||
				(entry.ReasonPrefix != "" && strings.HasPrefix(message, entry.ReasonPrefix))) {
			matched = append(matched, entry)
		}
	}
	return matched
}

// Approve describes a skip only when its exact rule and observed condition match.
func Approve(entries []Entry, pkg, test, message string, env []string, host Host) string {
	values := make(map[string]string, len(env))
	for _, item := range env {
		if name, value, ok := strings.Cut(item, "="); ok {
			values[name] = value
		}
	}
	for _, entry := range Match(entries, pkg, test, message) {
		if ok, fact := Evaluate(entry, values, host); ok {
			return fmt.Sprintf("%s (%s: %s)", message, entry.When.Kind, fact)
		}
	}
	return ""
}

// Evaluate returns a concise fact only when the condition is true.
func Evaluate(entry Entry, env map[string]string, host Host) (bool, string) {
	w := entry.When
	if validateCondition(w) != nil {
		return false, ""
	}
	switch w.Kind {
	case "env_unset", "env_not_value":
		facts := make([]string, 0, len(w.Names))
		for _, name := range w.Names {
			if w.Kind == "env_unset" {
				if env[name] != "" {
					return false, ""
				}
				facts = append(facts, name+" empty")
			} else {
				if env[name] == w.Value {
					return false, ""
				}
				facts = append(facts, name+" != "+w.Value)
			}
		}
		return true, strings.Join(facts, ", ")
	case "no_wayland":
		for _, name := range []string{"WAYLAND_DISPLAY", "XDG_RUNTIME_DIR"} {
			if env[name] == "" {
				return true, name + " empty"
			}
		}
	case "no_session_dbus":
		if env["DBUS_SESSION_BUS_ADDRESS"] == "" {
			return true, "DBUS_SESSION_BUS_ADDRESS empty"
		}
	case "host_os_not":
		if knownOS[host.OS] && !contains(w.OS, host.OS) {
			return true, "GOOS=" + host.OS
		}
	case "host_arch_not":
		if knownArch[host.Arch] && !contains(w.Arch, host.Arch) {
			return true, "GOARCH=" + host.Arch
		}
	case "owner_decision":
		return true, w.Decision + " " + w.Ref
	}
	return false, ""
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
