#!/usr/bin/env bash
# Collect the license texts of every Go module compiled into GoFLE (desktop/web
# app and the gofle CLI, on Linux, Windows and macOS) into
# third_party/licenses/go/, plus the Go toolchain's own LICENSE.
#
# Usage:
#   scripts/collect-licenses.sh           # regenerate third_party/licenses/go
#   scripts/collect-licenses.sh --check   # exit 1 if it is out of date
#
# Font and icon licenses live in third_party/licenses/assets/ and are kept by
# hand (they do not come from Go modules).
set -euo pipefail

cd "$(dirname "$0")/.."

mode="${1:-write}"
dest="third_party/licenses/go"

out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT

modules="$(
  for os in linux windows darwin; do
    GOOS=$os go list -tags desktop,production -deps \
      -f '{{with .Module}}{{if not .Main}}{{.Path}}{{end}}{{end}}' . ./cmd/gofle
  done | sort -u
)"

missing=()
for mod in $modules; do
  dir="$(go list -m -f '{{.Dir}}' "$mod")"
  if [[ -z "$dir" || ! -d "$dir" ]]; then
    go mod download "$mod"
    dir="$(go list -m -f '{{.Dir}}' "$mod")"
  fi

  target="$out/$mod"
  mkdir -p "$target"
  found=0
  while IFS= read -r -d '' f; do
    cp "$f" "$target/$(basename "$f")"
    found=1
  done < <(find "$dir" -maxdepth 1 -type f \
    \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' -o -iname 'PATENTS*' \) \
    -print0)

  if [[ "$found" -eq 0 ]]; then
    missing+=("$mod")
  fi
done

# Go toolchain (standard library and runtime are compiled into both programs).
goroot="$(go env GOROOT)"
mkdir -p "$out/go.dev"
cp "$goroot/LICENSE" "$out/go.dev/LICENSE"
[[ -f "$goroot/PATENTS" ]] && cp "$goroot/PATENTS" "$out/go.dev/PATENTS"

# Modules without a license file: the license is stated in their README.
for mod in "${missing[@]}"; do
  case "$mod" in
    github.com/mattn/go-localereader)
      cat > "$out/$mod/LICENSE" <<'EOF'
github.com/mattn/go-localereader ships no LICENSE file. Its README states:

    ## License

    MIT

    ## Author

    Yasuhiro Matsumoto (a.k.a. mattn)

Below is the standard MIT License text with the author named in the README.

MIT License

Copyright (c) Yasuhiro Matsumoto

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
EOF
      ;;
    *)
      echo "error: no license file found for $mod; add a case for it in $0" >&2
      exit 1
      ;;
  esac
done

if [[ "$mode" == "--check" ]]; then
  if ! diff -r -q "$dest" "$out" >/dev/null 2>&1; then
    echo "third_party/licenses/go is out of date; run scripts/collect-licenses.sh" >&2
    diff -r -q "$dest" "$out" >&2 || true
    exit 1
  fi
  echo "third_party/licenses/go is up to date ($(echo "$modules" | wc -l) modules)."
  exit 0
fi

rm -rf "$dest"
mkdir -p "$(dirname "$dest")"
cp -r "$out" "$dest"
chmod -R u+rw,go+r "$dest"
find "$dest" -type d -exec chmod 755 {} +
find "$dest" -type f -exec chmod 644 {} +
echo "Wrote license texts for $(echo "$modules" | wc -l) modules + Go toolchain to $dest"
