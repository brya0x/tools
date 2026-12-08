#!/bin/sh
# Builds every tool, links its binary into a bin folder on your PATH, and links the connectors skill into
# ~/.claude/skills. Safe to run again.
#   ./install.sh [--no-skill] [--test]      BIN_DIR=~/.local/bin by default
set -eu

root=$(cd "$(dirname "$0")" && pwd)
bin=${BIN_DIR:-$HOME/.local/bin}
skill=1
test=0
for a in "$@"; do
  case $a in
    --no-skill) skill=0 ;;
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

if [ "$skill" = 1 ]; then
  echo "==> Claude Code skill (connectors)"
  mkdir -p "$HOME/.claude/skills"
  ln -sfn "$root/connectors/skill" "$HOME/.claude/skills/connectors"
  echo "    $HOME/.claude/skills/connectors"
fi

case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo "note: $bin is not on your PATH" ;;
esac
echo "note: after a rebuild, a connector's secret may ask the Keychain again: run 'connectors secret set <name> <header>' if so."
