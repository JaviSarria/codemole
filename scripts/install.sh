#!/usr/bin/env sh
# Install the Go CLI from locally cached dependencies; this script never downloads tools.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
command -v go >/dev/null 2>&1 || { echo "Go 1.26.0 or newer is required." >&2; exit 1; }
VERSION=$(go version | sed -E 's/^.* go([0-9.]+).*/\1/')
printf '%s\n' "$VERSION" | awk -F. '{ if ($1 < 1 || ($1 == 1 && $2 < 26)) exit 1 }' || {
  echo "Go 1.26.0 or newer is required; found $VERSION." >&2; exit 1;
}
cd "$ROOT"
GOPROXY=off go install ./cmd/codemole
echo "Installed codemole using cached Go modules only."
