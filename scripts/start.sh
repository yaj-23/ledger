#!/bin/bash
# Build the local application when source changes, then run its stable executable.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ "$(uname -s)" != Darwin ]; then
  echo "Ledger currently requires macOS for secure Keychain storage."
  exit 1
fi
# Support the existing development tools without requiring them in a fresh clone.
if [ -x .tools/node/bin/node ]; then export PATH="$PWD/.tools/node/bin:$PATH"; fi
if [ -x /usr/local/go/bin/go ]; then export PATH="/usr/local/go/bin:$PATH"; fi
for ledger_tool in node npm go clang; do
  if ! command -v "$ledger_tool" >/dev/null 2>&1; then
    echo "Missing $ledger_tool. Install Node.js 22.14+, Go 1.26.1+, and Apple command-line tools; see README.md."
    exit 1
  fi
done
node -e 'const [major,minor]=process.versions.node.split(".").map(Number);if(major<22||(major===22&&minor<14)){console.error("Node.js 22.14+ is required.");process.exit(1)}'
if ! xcode-select -p >/dev/null 2>&1; then
  echo "Run xcode-select --install, finish installation, then start Ledger again."
  exit 1
fi
if lsof -nP -iTCP:8787 -sTCP:LISTEN >/dev/null 2>&1; then
  echo "Port 8787 is already in use. If Ledger is running, stop it with Control-C in its terminal before updating."
  if [ "${LEDGER_NO_OPEN:-0}" != 1 ]; then open http://127.0.0.1:8787/; fi
  exit 0
fi

mkdir -p .tools
ledger_dependencies="$(shasum -a 256 package-lock.json package.json | shasum -a 256 | cut -d ' ' -f 1)"
if [ ! -x node_modules/.bin/vite ] || [ ! -f .tools/dependencies.sha ] || [ "$(<.tools/dependencies.sha)" != "$ledger_dependencies" ]; then
  npm ci --ignore-scripts
  printf '%s\n' "$ledger_dependencies" > .tools/dependencies.sha
fi
ledger_source="$(find cmd internal/app web/src web/index.html scripts/start.sh go.mod go.sum package.json package-lock.json vite.config.ts tsconfig.json tsconfig.app.json tailwind.config.js postcss.config.js -type f ! -path 'internal/app/dist/*' ! -name '*.tsbuildinfo' -exec shasum -a 256 {} + | LC_ALL=C sort | shasum -a 256 | cut -d ' ' -f 1)"
if [ ! -x ledger ] || [ ! -f .tools/build.sha ] || [ "$(<.tools/build.sha)" != "$ledger_source" ]; then
  echo "Building Ledger…"
  npm run build
  go build -o ledger ./cmd/ledger
  printf '%s\n' "$ledger_source" > .tools/build.sha
fi
echo "Opening Ledger at http://127.0.0.1:8787 — leave this terminal open; Control-C stops Ledger."
if [ "${LEDGER_NO_OPEN:-0}" != 1 ]; then open http://127.0.0.1:8787/; fi
exec ./ledger
