// Package econet binds a portable module to its public interface and capability envelope.
package econet

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"tetra_language/cli/internal/cmd/capsule"
	"tetra_language/compiler/driver"
	f "tetra_language/compiler/frontend/syntax"
)

type Contract struct {
	ID      string
	API     map[string]string
	Allow   []string
	Effects map[string][]string
}

func Describe(m capsule.Manifest, file *f.FileAST) Contract {
	c := Contract{ID: m.ID, API: map[string]string{}, Allow: slices.Clone(m.Permissions),
		Effects: map[string][]string{"capsule": slices.Clone(m.Effects)}}
	for _, st := range file.Structs {
		if st.Public {
			c.API["struct "+st.Name] = driver.RecordContract(st)
		}
	}
	for _, fn := range file.Funcs {
		if !fn.Public {
			continue
		}
		key := file.Module + "." + fn.Name
		sig := *fn
		sig.Uses = nil
		c.API[key] = fn.Service + ":" + driver.MethodContract(&sig)
		c.Effects[key] = slices.Sorted(slices.Values(fn.Uses))
	}
	return c
}

func Hash(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (c Contract) Pin() string {
	raw, _ := json.Marshal(c)
	return "sha256:" + Hash(raw)
}

// Diff is directional: removing a grant is safe, widening it needs review.
// An added method cannot silently require a new effect.
func Diff(a, b Contract) ([]string, bool) {
	var lines []string
	unsafe := false
	if a.ID != b.ID {
		lines = append(lines, "breaking: capsule identity")
		unsafe = true
	}
	for name, old := range a.API {
		if b.API[name] != old {
			lines = append(lines, "breaking: "+name)
			unsafe = true
		}
	}
	for name := range b.API {
		if _, ok := a.API[name]; !ok {
			lines = append(lines, "extension: "+name)
		}
	}
	for _, grant := range b.Allow {
		if grant != "ffi.deny" && !capsule.Covers(a.Allow, grant) {
			lines = append(lines, "allow escalation: "+grant)
			unsafe = true
		}
	}
	if slices.Contains(a.Allow, "ffi.deny") && !slices.Contains(b.Allow, "ffi.deny") {
		lines = append(lines, "allow escalation: removed ffi.deny")
		unsafe = true
	}
	for name, effects := range b.Effects {
		for _, effect := range effects {
			if !slices.Contains(a.Effects[name], effect) {
				lines = append(lines, "effect escalation: "+name+" "+effect)
				unsafe = true
			}
		}
	}
	if len(lines) == 0 {
		if maps.Equal(a.API, b.API) && a.Pin() != b.Pin() {
			lines = append(lines, "narrowed effects or permissions")
		} else {
			lines = append(lines, "internal")
		}
	}
	slices.Sort(lines)
	return lines, unsafe
}

func (c Contract) Check(pin string) error {
	if pin != c.Pin() {
		return fmt.Errorf("%s: incompatible wire schema, effects or allow: got %s",
			strings.TrimPrefix(c.ID, "tetra://"), c.Pin())
	}
	return nil
}
