// Package providers supplies the Tetra implementations used by Surface applications.
package providers

import (
	"embed"
	"io/fs"
)

//go:embed tetra-surface/lib/engine tetra-surface/lib/platform tetra-ui/lib/ui tetra-ui/lib/support
var files embed.FS

// Sources returns a read-only provider root. Consumers cannot override it
// with a search path, an environment variable or a file in the working tree.
func Sources() fs.FS { return files }
