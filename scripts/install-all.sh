#!/usr/bin/env sh
# Install the Go CLI using locally cached dependencies; this script never downloads tools.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
"$ROOT/scripts/install.sh"
cat <<'EOF'
The desktop client is Windows-only. Build its Windows package with `make package`.
Java 17+ and Maven are needed only to execute/build the Java parser; Graphviz is optional.
EOF
