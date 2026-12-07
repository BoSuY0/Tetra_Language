package scaffold

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed templates
var templates embed.FS

// Embedded returns an internal template. A missing template is a build-time packaging error.
func Embedded(name string) string {
	raw, err := templates.ReadFile("templates/" + name)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

type Project struct{ Name, Slug, Target string }

// Create renders a new directory. It never replaces an existing project.
func Create(kind, dest string, p Project) (err error) {
	switch kind {
	case "app", "lib", "workspace", "driver-linux", "driver-freestanding":
	default:
		return fmt.Errorf("unknown project template %q", kind)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dest, 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dest)
		}
	}()
	base := "templates/" + kind
	replace := strings.NewReplacer("{{name}}", p.Name, "{{slug}}", p.Slug, "{{target}}", p.Target)
	return fs.WalkDir(templates, base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel := strings.TrimSuffix(strings.TrimPrefix(path, base+"/"), ".tmpl")
		out := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		raw, err := templates.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(out, []byte(replace.Replace(string(raw))), 0o644)
	})
}
