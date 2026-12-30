#!/usr/bin/env bash
# Builds dist/eqlytics(.exe) and dist/eqlytics-desktop(.exe) with the version
# stamped in. Build the web UI
# first (cd web && npm ci && npm run build) so it is embedded.
#
#   scripts/build.sh [version]
#
# On Windows the C++ runtime (DuckDB) is linked statically, so the programs run
# on a machine without MinGW. On Linux libstdc++ stays a shared library (every
# distribution has it), and the desktop program needs the development files of
# GTK 4 and WebKitGTK 6.0 (Debian/Ubuntu: libgtk-4-dev libwebkitgtk-6.0-dev).
set -euo pipefail
version=${1:-dev}
ldflags="-s -w -X github.com/PeterHenell/EqlyticsParser/internal/buildinfo.Version=$version"
goos=$(go env GOOS)
if [ "$goos" = windows ]; then
  ldflags="$ldflags -extldflags=-static"
fi
CGO_ENABLED=1 go build -trimpath -ldflags "$ldflags" -o dist/ ./cmd/eqlytics
if [ "$goos" = windows ]; then
  ldflags="$ldflags -H windowsgui" # no console window
fi
CGO_ENABLED=1 go build -trimpath -tags production -ldflags "$ldflags" -o dist/ ./cmd/eqlytics-desktop

# Fail if a program still needs a MinGW runtime DLL.
if [ "$goos" = windows ]; then
  for exe in eqlytics eqlytics-desktop; do
    deps=$(objdump -p dist/$exe.exe | grep -i 'DLL Name' | sort -u)
    echo "$exe.exe:"
    echo "$deps"
    if echo "$deps" | grep -Eiq 'libstdc|libgcc|libwinpthread'; then
      echo "error: $exe.exe depends on a MinGW runtime DLL" >&2
      exit 1
    fi
  done
fi
