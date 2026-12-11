#!/usr/bin/env bash
# Builds dist/eqlytics(.exe) with the version stamped in. Build the web UI
# first (cd web && npm ci && npm run build) so it is embedded.
#
#   scripts/build.sh [version]
#
# On Windows the C++ runtime (DuckDB) is linked statically, so eqlytics.exe
# runs on a machine without MinGW. On Linux libstdc++ stays a shared library
# (every distribution has it).
set -euo pipefail
version=${1:-dev}
ldflags="-s -w -X github.com/PeterHenell/EqlyticsParser/internal/buildinfo.Version=$version"
goos=$(go env GOOS)
if [ "$goos" = windows ]; then
  ldflags="$ldflags -extldflags=-static"
fi
CGO_ENABLED=1 go build -trimpath -ldflags "$ldflags" -o dist/ ./cmd/eqlytics

# Fail if eqlytics.exe still needs a MinGW runtime DLL.
if [ "$goos" = windows ]; then
  deps=$(objdump -p dist/eqlytics.exe | grep -i 'DLL Name' | sort -u)
  echo "$deps"
  if echo "$deps" | grep -Eiq 'libstdc|libgcc|libwinpthread'; then
    echo "error: eqlytics.exe depends on a MinGW runtime DLL" >&2
    exit 1
  fi
fi
