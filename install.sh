#!/bin/sh
# Builds every tool, links its binary into a bin folder on your PATH, and (if `claude` is there) installs the
# `tools` plugin: the tools:grove and tools:connectors skills. Safe to run again.
#   ./install.sh [--no-plugin] [--test]      BIN_DIR=~/.local/bin by default
set -eu

root=$(cd "$(dirname "$0")" && pwd)
bin=${BIN_DIR:-$HOME/.local/bin}
plugin=1
test=0
for a in "$@"; do
  case $a in
    --no-plugin) plugin=0 ;;
    --test) test=1 ;;
    -h|--help) sed -n '2,5p' "$0"; exit 0 ;;
    *) echo "install.sh: unknown flag $a" >&2; exit 2 ;;
  esac
done

command -v go >/dev/null || { echo "install.sh: Go is not installed (https://go.dev/dl)" >&2; exit 1; }
mkdir -p "$bin"

for tool in grove connectors; do
  echo "==> $tool"
  (
    cd "$root/$tool"
    [ "$test" = 1 ] && go test ./...
    go build -trimpath -buildvcs=false -o "bin/$tool" "./cmd/$tool"
  )
  ln -sfn "$root/$tool/bin/$tool" "$bin/$tool"
  echo "    $bin/$tool"
done

if [ "$plugin" = 1 ] && command -v claude >/dev/null; then
  echo "==> Claude Code plugin (tools@brya0x: tools:grove, tools:connectors)"
  claude plugin marketplace add "$root" >/dev/null 2>&1 || true # already added is fine
  claude plugin marketplace update brya0x >/dev/null 2>&1 || true
  if claude plugin install tools@brya0x >/dev/null 2>&1 || claude plugin update tools@brya0x >/dev/null 2>&1; then
    echo "    installed: run /reload-plugins in open sessions"
  else
    echo "    could not install it: run 'claude plugin marketplace add $root' and 'claude plugin install tools@brya0x'" >&2
  fi
fi

case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo "note: $bin is not on your PATH" ;;
esac
echo "note: after a rebuild, a connector's secret may ask the Keychain again: run 'connectors secret set <name> <header>' if so."
