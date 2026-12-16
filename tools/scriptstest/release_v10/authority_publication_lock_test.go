package release_v10

import (
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

func ensureTestAuthorityPublicationLock(t *testing.T, root string) {
	t.Helper()
	releasefixture.EnsureLock(t, root)
}
