package module

import (
	"fmt"
	"net"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var envKey = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")

// Only the project root can delegate foreign code to a dependency.
type Capsule struct {
	ID      string
	Grants  []string
	Foreign bool
}

// Match the most specific source root, not a module name chosen by its author.
func (w *World) CapsuleFor(file string) *Capsule {
	if w.Capsule == nil || !filepath.IsAbs(file) {
		return nil
	}
	owner := w.Capsule
	best := 0
	if rel, err := filepath.Rel(w.Root, file); err == nil && filepath.IsLocal(rel) {
		best = len(w.Root)
	}
	for _, dep := range w.DependencyRoots {
		if len(dep.Root) <= best || dep.Capsule == nil && !dep.StdlibFallback {
			continue
		}
		if rel, err := filepath.Rel(dep.Root, file); err == nil && filepath.IsLocal(rel) {
			best, owner = len(dep.Root), dep.Capsule
		}
	}
	return owner
}

var hostLabel = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func canonicalEndpoint(value string) (string, bool) {
	host, port, err := net.SplitHostPort(value)
	if err != nil || len(host) > 253 {
		return "", false
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != port {
		return "", false
	}
	host = strings.ToLower(host)
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	} else {
		for _, label := range strings.Split(host, ".") {
			if !hostLabel.MatchString(label) {
				return "", false
			}
		}
	}
	return net.JoinHostPort(host, port), true
}

func ScopedPermission(name string) (string, error) {
	if name == "ffi.deny" {
		return name, nil
	}
	op, arg, ok := strings.Cut(name, "(")
	if !ok || !strings.HasSuffix(arg, ")") {
		return "", fmt.Errorf("unknown permission %q", name)
	}
	arg = strings.TrimSuffix(arg, ")")
	value, err := strconv.Unquote(arg)
	if err != nil || !strings.HasPrefix(arg, "\"") || value == "" ||
		strings.ContainsAny(value, "\\\x00\r\n") {
		return "", fmt.Errorf("%s expects one quoted scope", op)
	}
	switch op {
	case "env.read", "env.write":
		ok = envKey.MatchString(value)
	case "net.connect":
		value, ok = canonicalEndpoint(value)
	case "fs.read", "fs.write":
		rel := strings.TrimPrefix(value, "./")
		ok = strings.HasPrefix(value, "./") && rel != "." && rel != ".." &&
			!strings.HasPrefix(rel, "../") && !path.IsAbs(rel) && path.Clean(rel) == rel
	case "ffi.allow":
		id, prefix := strings.CutPrefix(value, "tetra://")
		ok = prefix && id != "" && path.Clean(id) == id && !path.IsAbs(id) &&
			!strings.ContainsAny(id, " \t*") && !strings.HasPrefix(id, ".")
	default:
		return "", fmt.Errorf("unknown permission %q", name)
	}
	if !ok {
		return "", fmt.Errorf("invalid scope for %s: %s", op, arg)
	}
	return op + "(" + strconv.Quote(value) + ")", nil
}

// Covers also applies to transitive edges. A denial requests no authority.
func Covers(grants []string, request string) bool {
	if strings.Contains(request, "(") {
		normalized, err := ScopedPermission(request)
		if err != nil {
			return false
		}
		request = normalized
	}
	if request == "ffi.deny" || slices.Contains(grants, request) {
		return true
	}
	op, arg, scoped := strings.Cut(request, "(")
	if !scoped || (op != "fs.read" && op != "fs.write") {
		return false
	}
	child, err := strconv.Unquote(strings.TrimSuffix(arg, ")"))
	if err != nil {
		return false
	}
	for _, grant := range grants {
		if grant == op {
			return true
		}
		if scope, ok := strings.CutPrefix(grant, op+"("); ok {
			parent, err := strconv.Unquote(strings.TrimSuffix(scope, ")"))
			if err == nil && strings.HasPrefix(child, parent+"/") {
				return true
			}
		}
	}
	return false
}
