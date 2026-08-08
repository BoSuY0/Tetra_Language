package testallharness

func fakeGitScript() string {
	return `#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "rev-parse" && "${2:-}" == "HEAD" ]]; then
  echo "e2c19b8ee276158f8eb2c54cf61e11bd84952893"
  exit 0
fi
if [[ "${1:-}" == "diff" && "${2:-}" == "--check" ]]; then
  exit 0
fi
exit 0`
}
