#!/bin/sh
# Builds fancyindex/tailwind.css (Tailwind CSS v4) from fancyindex/tailwind.input.css, like the Dockerfile "css"
# stage. For CI and local tests: the output is a build product and is not committed.
#   sh tailwind-build.sh [output file]      (needs node + npm; tailwindcss is installed in a temp folder)
set -e
TAILWIND_VERSION="${TAILWIND_VERSION:-$(sed -n 's/^ARG TAILWIND_VERSION=//p' "$(dirname "$0")/Dockerfile")}"
ROOT="$(cd "$(dirname "$0")" && pwd)"
OUT="${1:-$ROOT/fancyindex/tailwind.css}"
TW="${TW_DIR:-${TMPDIR:-/tmp}/odp-tailwind-$TAILWIND_VERSION}"
if [ ! -x "$TW/node_modules/.bin/tailwindcss" ]; then
  mkdir -p "$TW" && (cd "$TW" && npm init -y >/dev/null \
    && npm install --no-audit --no-fund --loglevel=error tailwindcss@"$TAILWIND_VERSION" @tailwindcss/cli@"$TAILWIND_VERSION")
fi
NODE_PATH="$TW/node_modules" "$TW/node_modules/.bin/tailwindcss" -i "$ROOT/fancyindex/tailwind.input.css" -o "$OUT" --minify
test -s "$OUT"
