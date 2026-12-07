package reportverify

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"tetra_language/internal/outputformat"
	"tetra_language/internal/strictjson"
)

//go:embed schemas/*.json
var schemas embed.FS

var compiled sync.Map

type contract struct {
	name  string
	check func([]byte, string) error
}

var contracts = []contract{
	{"formats", checkFormats},
	{"lsp-smoke", checkLSPSmoke},
	{"eco-materialization", checkEcoMaterialization},
}

// Validate applies the built-in contract to one JSON or TOON report.
func Validate(kind string, raw []byte, format string) error {
	for _, spec := range contracts {
		if spec.name != kind {
			continue
		}
		// Keep the established diagnostics and checks that compare records to each other.
		if err := spec.check(raw, format); err != nil {
			return err
		}
		schema, err := namedSchema(kind)
		if err != nil {
			return err
		}
		return validateInstance(schema, raw, format)
	}
	return fmt.Errorf("unknown report contract %q", kind)
}

func namedSchema(kind string) (*jsonschema.Schema, error) {
	if schema, found := compiled.Load(kind); found {
		return schema.(*jsonschema.Schema), nil
	}
	raw, err := schemas.ReadFile("schemas/" + kind + ".json")
	if err != nil {
		return nil, err
	}
	schema, err := compileSchema(raw)
	if err == nil {
		compiled.Store(kind, schema)
	}
	return schema, err
}

func compileSchema(raw []byte) (*jsonschema.Schema, error) {
	var doc any
	if err := strictjson.DecodeUseNumber(raw, &doc, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	const resource = "urn:tetra:reportverify:root"
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(jsonschema.SchemeURLLoader{})
	if err := c.AddResource(resource, doc); err != nil {
		return nil, err
	}
	return c.Compile(resource)
}

func validateInstance(schema *jsonschema.Schema, raw []byte, format string) error {
	var normalized json.RawMessage
	if err := outputformat.DecodeStructuredStrict(raw, format, &normalized); err != nil {
		return err
	}
	var document any
	err := strictjson.DecodeUseNumber(normalized, &document, strictjson.DefaultLimits())
	if err != nil {
		return err
	}
	return schema.Validate(document)
}

// Run is shared by tetra-verify and the compatibility commands.
// The compatibility commands still accept their original flags and exit status.
func Run(args []string, stderr io.Writer, kind, pathFlag string) int {
	name := "tetra-verify"
	if kind != "" {
		name = "validate-" + kind
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String(pathFlag, "", "path to the report")
	format := "auto"
	if kind != "formats" {
		fs.StringVar(&format, "format", "auto", "report format: auto, json, or toon")
	}
	custom := ""
	if kind == "" {
		fs.StringVar(&kind, "contract", "", "contract: formats, lsp-smoke, eco-materialization")
		fs.StringVar(&custom, "schema", "", "path to a standalone JSON Schema document")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *path == "" {
		fmt.Fprintf(stderr, "error: --%s is required\n", pathFlag)
		return 2
	}
	if (kind == "") == (custom == "") {
		fmt.Fprintln(stderr, "specify one --contract or --schema")
		return 2
	}
	raw, err := boundedFile(*path)
	if err == nil && kind != "" {
		err = Validate(kind, raw, format)
	} else if err == nil {
		var spec []byte
		spec, err = boundedFile(custom)
		if err == nil {
			var schema *jsonschema.Schema
			schema, err = compileSchema(spec)
			if err == nil {
				err = validateInstance(schema, raw, format)
			}
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func boundedFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	limit := strictjson.DefaultLimits().MaxInputBytes
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if len(raw) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes: %s", limit, path)
	}
	return raw, err
}
