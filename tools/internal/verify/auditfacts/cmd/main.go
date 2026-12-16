// The isolated test-all audit requires a pinned, single-purpose static executable.
// The repository command dispatcher includes unrelated tools and exceeds the size limit.
package main

import audit "tetra_language/tools/internal/repocmd/validate-ownership-audit"

func main() { audit.Main() }
