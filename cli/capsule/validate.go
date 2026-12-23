// Package capsule validates Capsule.t4 examples with the CLI's manifest parser.
package capsule

import "tetra_language/cli/internal/cmd/capsule"

// Validate checks the complete manifest without loading its project.
func Validate(path string, source []byte) error {
	_, err := capsule.Parse(path, source)
	return err
}
