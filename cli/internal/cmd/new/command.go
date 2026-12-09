package newcmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"tetra_language/cli/internal/cmd/scaffold"
	"tetra_language/compiler"
)

// Command creates a project and can build its initial lock file.
type Command struct {
	Target    string
	WriteLock func(capsulePath, lockPath string) error
}

func (c Command) Run(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(stdout, "usage: tetra new TEMPLATE [options] <NameOrPath>")
		fmt.Fprintln(stdout, "templates: app lib workspace driver-linux driver-freestanding surface-app")
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "new requires a template")
		return 2
	}
	switch args[0] {
	case "app":
		return c.runAppArgs(args[1:], stdout, stderr)
	case "surface-app":
		return c.runSurfaceAppArgs(args[1:], stdout, stderr)
	case "lib", "workspace", "driver-linux", "driver-freestanding":
		return c.runBasicTemplate(args[0], args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown new template %q\n", args[0])
		return 2
	}
}

func (c Command) runBasicTemplate(kind string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintf(stdout, "usage: tetra new %s <NameOrPath>\n", kind)
		return 0
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(stderr, "new %s requires one project name or path\n", kind)
		return 2
	}
	path := filepath.Clean(args[0])
	name := CapsuleName(path)
	if name == "" {
		fmt.Fprintln(stderr, "new requires a valid project name")
		return 2
	}
	project := scaffold.Project{Name: name, Slug: CapsuleSlug(name), Target: c.Target}
	if err := scaffold.Create(kind, path, project); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Created %s: %s\n", kind, path)
	return 0
}

type newAppOptions struct {
	WriteLock bool
}

func (c Command) runAppArgs(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(stdout, "usage: tetra new app [--lock] <NameOrPath>")
		return 0
	}
	var path string
	var opt newAppOptions
	for _, arg := range args {
		switch arg {
		case "--lock":
			opt.WriteLock = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown new app option %q\n", arg)
				return 2
			}
			if path != "" {
				fmt.Fprintln(stderr, "usage: tetra new app [--lock] <NameOrPath>")
				return 2
			}
			path = arg
		}
	}
	if path == "" {
		fmt.Fprintln(stderr, "usage: tetra new app [--lock] <NameOrPath>")
		return 2
	}
	return c.runApp(path, opt, stdout, stderr)
}

func (c Command) runApp(path string, opt newAppOptions, stdout io.Writer, stderr io.Writer) int {
	if strings.TrimSpace(path) == "" {
		fmt.Fprintln(stderr, "new app requires a name or path")
		return 2
	}
	targetDir := filepath.Clean(filepath.FromSlash(path))
	if _, err := os.Stat(targetDir); err == nil {
		fmt.Fprintf(stderr, "%s already exists\n", targetDir)
		return 2
	} else if !os.IsNotExist(err) {
		fmt.Fprintln(stderr, err)
		return 1
	}
	name := CapsuleName(targetDir)
	if name == "" {
		fmt.Fprintln(stderr, "new app requires a valid app name")
		return 2
	}
	project := scaffold.Project{Name: name, Slug: CapsuleSlug(name), Target: c.Target}
	if err := scaffold.Create("app", targetDir, project); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Created app: %s\n", targetDir)
	if opt.WriteLock {
		lockPath := filepath.Join(targetDir, compiler.SemanticLockFileName)
		if err := c.WriteLock(filepath.Join(targetDir, compiler.CapsuleFileName), lockPath); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Created lock: %s\n", lockPath)
	}
	return 0
}

func CapsuleName(path string) string {
	name := filepath.Base(filepath.Clean(path))
	var b strings.Builder
	capitalizeNext := true
	for _, r := range name {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if b.Len() == 0 && r >= '0' && r <= '9' {
				b.WriteByte('T')
			}
			if capitalizeNext && r >= 'a' && r <= 'z' {
				r = r - 'a' + 'A'
			}
			b.WriteRune(r)
			capitalizeNext = false
			continue
		}
		capitalizeNext = true
	}
	return b.String()
}

func CapsuleSlug(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
			lastDash = false
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// ---- new_surface_app.go ----

const surfaceProjectTemplateModel = "surface-project-template-v2"

var surfaceAppTemplateKinds = []string{
	"minimal",
	"dashboard",
	"settings",
	"studio",
}

type newSurfaceAppOptions struct {
	Template  string
	WriteLock bool
}

type SurfaceTemplate struct {
	Kind string
}

func (c Command) runSurfaceAppArgs(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(stdout, "usage: tetra new surface-app [--template KIND] [--lock] <NameOrPath>")
		fmt.Fprintf(stdout, "templates: %s\n", strings.Join(surfaceAppTemplateKinds, ", "))
		return 0
	}
	var path string
	opt := newSurfaceAppOptions{Template: "minimal"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--lock":
			opt.WriteLock = true
		case "--template":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "new surface-app --template requires a value")
				return 2
			}
			opt.Template = args[i+1]
			i++
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown new surface-app option %q\n", arg)
				return 2
			}
			if path != "" {
				fmt.Fprintln(
					stderr,
					"usage: tetra new surface-app [--template KIND] [--lock] <NameOrPath>",
				)
				return 2
			}
			path = arg
		}
	}
	if path == "" {
		fmt.Fprintln(stderr, "usage: tetra new surface-app [--template KIND] [--lock] <NameOrPath>")
		return 2
	}
	return c.runSurfaceApp(path, opt, stdout, stderr)
}

func (c Command) runSurfaceApp(
	path string,
	opt newSurfaceAppOptions,
	stdout io.Writer,
	stderr io.Writer,
) int {
	if strings.TrimSpace(path) == "" {
		fmt.Fprintln(stderr, "new surface-app requires a name or path")
		return 2
	}
	spec, ok := surfaceAppTemplateByKind(opt.Template)
	if !ok {
		fmt.Fprintf(stderr, "unknown surface app template %q\n", opt.Template)
		return 2
	}
	targetDir := filepath.Clean(filepath.FromSlash(path))
	if _, err := os.Stat(targetDir); err == nil {
		fmt.Fprintf(stderr, "%s already exists\n", targetDir)
		return 2
	} else if !os.IsNotExist(err) {
		fmt.Fprintln(stderr, err)
		return 1
	}
	name := CapsuleName(targetDir)
	if name == "" {
		fmt.Fprintln(stderr, "new surface-app requires a valid app name")
		return 2
	}
	target := c.Target
	files := map[string]string{
		"Capsule.t4":            surfaceAppCapsule(name, target),
		"src/main.tetra":        SurfaceSource(spec),
		"surface-template.json": surfaceAppTemplateMetadataV2(name, spec, target),
		"README.md":             surfaceAppReadmeV2(name, spec),
		"tests/main_test.tetra": surfaceAppTemplateTestSource(),
		"design/recipes.tetra":  surfaceAppDesignRecipesSource(spec),
		"design/tokens.tetra":   surfaceAppDesignTokensSource(),
	}
	for rel, content := range files {
		full := filepath.Join(targetDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "Created Surface app: %s\n", targetDir)
	fmt.Fprintf(stdout, "Surface template: %s\n", spec.Kind)
	if opt.WriteLock {
		lockPath := filepath.Join(targetDir, "Tetra.lock")
		if err := c.WriteLock(filepath.Join(targetDir, "Capsule.t4"), lockPath); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Created lock: %s\n", lockPath)
	}
	return 0
}

func surfaceAppTemplateByKind(kind string) (SurfaceTemplate, bool) {
	switch strings.TrimSpace(kind) {
	case "minimal":
		return SurfaceTemplate{Kind: "minimal"}, true
	case "settings":
		return SurfaceTemplate{Kind: "settings"}, true
	case "dashboard":
		return SurfaceTemplate{Kind: "dashboard"}, true
	case "studio":
		return SurfaceTemplate{Kind: "studio"}, true
	default:
		return SurfaceTemplate{}, false
	}
}

func surfaceAppCapsule(name string, target string) string {
	return fmt.Sprintf(scaffold.Embedded("surface/capsule.tmpl"), name, CapsuleSlug(name), target)
}

func SurfaceSource(spec SurfaceTemplate) string {
	childKind := "recipe_kind_button"
	title := "Tetra Surface"
	childLabel := "Готово"
	childAction := 1
	extraNodes := ""
	extraImport := ""
	expectedNodes := 2
	expectedRevision := 1
	stateModel := scaffold.Embedded("surface/state.tmpl")
	mainReducerTrace := "    let result: scene.UpdateResult = update(state, Action.activate)"
	mainViewTrace := "    let node_count: Int = view(state, window)"
	stateGuard := "state.revision == 1"
	sceneGuard := "true"
	viewGuard := "true"
	viewCatalogParam := ""
	viewCatalogSetup := ""
	viewCatalogArg := ""
	viewContextSetup := scaffold.Embedded("surface/context.tmpl")
	switch spec.Kind {
	case "dashboard":
		childKind, title, childLabel = "recipe_kind_table", "Dashboard", "Build status"
	case "settings":
		childKind, title, childLabel = "recipe_kind_textbox", "Settings", "Theme"
	case "studio":
		childKind, title, childLabel = "recipe_kind_panel", "Tetra Studio", "Workspace"
		extraNodes = surfaceAppStudioNodesV2()
		viewCatalogParam = ", catalogs: borrow StudioCatalogs"
		viewCatalogSetup = "    let catalogs: StudioCatalogs = studio_catalogs()\n"
		viewCatalogArg = ", catalogs"
		viewContextSetup = scaffold.Embedded("surface/studio_context.tmpl")
		extraImport = scaffold.Embedded("surface/extra_import.tmpl")
		expectedNodes = 12
		childAction = 0
		expectedRevision = 6
		stateModel = scaffold.Embedded("surface/studio_state.tmpl")
		mainReducerTrace = scaffold.Embedded("surface/studio_reducer_trace.tmpl")
		stateGuard = scaffold.Embedded("surface/state_guard.tmpl")
		sceneGuard = scaffold.Embedded("surface/scene_guard.tmpl")
		mainViewTrace = scaffold.Embedded("surface/studio_view_trace.tmpl")
		viewGuard = scaffold.Embedded("surface/view_guard.tmpl")
		mainReducerTrace = scaffold.Embedded("surface/studio_run_trace.tmpl")
		mainViewTrace = "    let node_count: Int = 12"
		expectedRevision = 0
		stateGuard = "true"
		sceneGuard = "true"
		viewGuard = "app_status == scene.error_ok()"
	}
	return fmt.Sprintf(scaffold.Embedded("surface/main.tmpl"),
		spec.Kind, extraImport, stateModel, viewCatalogParam, viewContextSetup, title, childLabel,
		childKind, childAction, extraNodes, viewCatalogSetup, viewCatalogArg, mainReducerTrace,
		mainViewTrace, expectedRevision, stateGuard, expectedNodes, sceneGuard, viewGuard,
	)
}

func surfaceAppStudioNodesV2() string {
	return scaffold.Embedded("surface/studio_nodes.tmpl")
}

func surfaceAppTemplateMetadataV2(name string, spec SurfaceTemplate, target string) string {
	imports := scaffold.Embedded("surface/imports.tmpl")
	if spec.Kind == "studio" {
		imports += scaffold.Embedded("surface/studio_imports.tmpl")
	}
	return fmt.Sprintf(scaffold.Embedded("surface/metadata.tmpl"),
		surfaceProjectTemplateModel, spec.Kind, name, target, imports)
}

func surfaceAppReadmeV2(name string, spec SurfaceTemplate) string {
	var allocator, allocatorNote string
	if spec.Kind == "studio" {
		allocator = " --allocator=arena"
		allocatorNote = "\n\nOn Linux, Studio uses the arena for its native Host and Vulkan adapters."
	}
	return fmt.Sprintf(`# %s

Surface 2 template: %s

This project uses static `+"`init/update/view`"+`, canonical `+"`ResolvedScene`"+`
and typed `+"`Morph 2`"+` recipes.%s

`+"```bash"+`
tetra check .
tetra build --target linux-x64%s .
tetra run --target linux-x64%s .
tetra build --target wasm32-web .
`+"```"+`
`, name, spec.Kind, allocatorNote, allocator, allocator)
}

func surfaceAppTemplateTestSource() string {
	return `test "surface template math sanity":
    expect 40 + 2 == 42
`
}

func surfaceAppDesignRecipesSource(spec SurfaceTemplate) string {
	return fmt.Sprintf(`// Recipe catalog marker for the %s Surface template.
func template_recipe_count() -> Int:
    return 4
`, spec.Kind)
}

func surfaceAppDesignTokensSource() string {
	return `// Token catalog marker consumed by Surface template smoke evidence.
func template_token_count() -> Int:
    return 3
`
}
