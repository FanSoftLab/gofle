#!/usr/bin/env bash
# Collect the full license texts of everything inside the GoFLE programs (the
# desktop app and the gofle CLI, on Linux, Windows and macOS) into one file,
# which the desktop app shows in Help → Licenses.
#
# Usage:
#   scripts/collect-licenses.sh           # after a change of go.mod or the assets
#   scripts/collect-licenses.sh --check   # exit 1 if the file is out of date
#
# Texts that do not come from Go modules are kept by hand in
# third_party/licenses/assets/.
set -euo pipefail

cd "$(dirname "$0")/.."

out="frontend/src/assets/third-party-licenses.txt"
assets="third_party/licenses/assets"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# add NAME FILE: one text; components with the same text share it.
add() {
  local sum
  sum="$(sha256sum <"$2" | cut -c1-64)"
  if [[ ! -f "$tmp/$sum.txt" ]]; then
    tr -d '\r' <"$2" >"$tmp/$sum.txt"
    echo "$sum" >>"$tmp/order"
  fi
  echo "$1" >>"$tmp/$sum.names"
}

goroot="$(go env GOROOT)"
add "GoFLE" LICENSE.md
add "Go standard library and runtime" "$goroot/LICENSE"
if [[ -f "$goroot/PATENTS" ]]; then
  add "Go standard library and runtime (PATENTS)" "$goroot/PATENTS"
fi
add "JetBrains Mono font" "$assets/fonts/JetBrainsMono-OFL.txt"
add "Fira Code font" "$assets/fonts/FiraCode-OFL.txt"
add "Cascadia Code font" "$assets/fonts/CascadiaCode-OFL.txt"
add "Medeo Mono font" "$assets/fonts/MedeoMono-OFL.txt"
add "Feather Icons" "$assets/icons/Feather-LICENSE.txt"
add "Font Awesome Free (warning icon)" "$assets/icons/FontAwesomeFree-LICENSE.txt"
add "GTK 3, GLib, WebKitGTK, libsoup, glibc (Linux, system libraries)" "$assets/linux-system-libraries.txt"

go mod download
for os in linux windows darwin; do
  GOOS=$os go list -tags desktop,production -deps \
    -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' . ./cmd/gofle
done | LC_ALL=C sort -u | grep . >"$tmp/modules"

while IFS='|' read -r path version dir; do
  # Subfolders too: some modules contain code of other projects.
  find "$dir" -type f \
    \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' -o -iname 'patents*' \) \
    ! -name '*.go' ! -path '*/testdata/*' | LC_ALL=C sort >"$tmp/files"

  if [[ ! -s "$tmp/files" ]]; then
    case "$path" in
      github.com/mattn/go-localereader)
        add "$path $version (README)" "$assets/go-localereader.txt"
        ;;
      *)
        echo "error: no license file found for $path; add a case for it in $0" >&2
        exit 1
        ;;
    esac
  fi

  while read -r f; do
    add "$path $version (${f#"$dir"/})" "$f"
  done <"$tmp/files"
done <"$tmp/modules"

line="================================================================================"
{
  echo "The license of GoFLE and the licenses of the components inside it, in full."
  while read -r sum; do
    printf '\n%s\n' "$line"
    cat "$tmp/$sum.names"
    printf '%s\n\n' "$line"
    cat "$tmp/$sum.txt"
  done <"$tmp/order"
} >"$tmp/result"

summary="$(wc -l <"$tmp/modules") modules, $(wc -l <"$tmp/order") texts"
if [[ "${1:-}" == "--check" ]]; then
  if ! cmp -s "$tmp/result" "$out"; then
    echo "$out is out of date; run scripts/collect-licenses.sh" >&2
    diff "$out" "$tmp/result" | head -20 >&2 || true
    exit 1
  fi
  echo "$out is up to date ($summary)."
  exit 0
fi

cat "$tmp/result" >"$out"
echo "$out: $summary"
