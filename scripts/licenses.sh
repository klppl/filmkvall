#!/bin/sh
# Regenerates web/static/licenses.txt: full license texts for the Go
# toolchain and every module linked into the filmkvall binary.
set -eu
cd "$(dirname "$0")/.."
out=web/static/licenses.txt
tmp=$(mktemp)
bin=$(mktemp)
go build -o "$bin" ./cmd/filmkvall
{
  echo "Filmkväll – licenser för tredjepartsprogramvara"
  echo "Genererad av scripts/licenses.sh. Redigera inte för hand."
  echo
  echo "================================================================"
  echo "Go (standardbiblioteket och runtime), $(go env GOVERSION)"
  echo "================================================================"
  root=$(go env GOROOT)
  # Some packaged Go installs (e.g. Homebrew) keep LICENSE one level up.
  for f in "$root/LICENSE" "$root/../LICENSE"; do
    if [ -f "$f" ]; then cat "$f"; break; fi
  done
  echo
  go version -m "$bin" | awk '$1 == "dep" { print $2, $3 }' | while read -r mod ver; do
    dir=$(go list -m -f '{{.Dir}}' "$mod")
    for f in "$dir"/LICENSE* "$dir"/COPYING*; do
      [ -f "$f" ] || continue
      echo "================================================================"
      echo "$mod $ver ($(basename "$f"))"
      echo "================================================================"
      cat "$f"
      echo
    done
  done
} > "$tmp"
rm -f "$bin"
mv "$tmp" "$out"
echo "wrote $out ($(wc -l < "$out") lines)"
