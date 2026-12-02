#!/usr/bin/env bash
# Render the Homebrew formula for a TinaCloud CLI release.
#
# Usage: render-homebrew-formula.sh --version vX.Y.Z --checksums <path|->
#
# Reads checksums.txt (sha256sum format, bare filenames), fills in
# tinacloud.rb.tmpl next to this script, and writes the formula to stdout.
# The script writes nothing to stdout if a check fails.
set -euo pipefail

die() {
  printf 'render-homebrew-formula: %s\n' "$1" >&2
  exit 1
}

usage() {
  printf 'Usage: %s --version vX.Y.Z --checksums <path|->\n' "$(basename "$0")" >&2
}

version=""
checksums=""
while (( $# > 0 )); do
  case "$1" in
    --version)
      (( $# >= 2 )) || die "missing value for --version"
      version="$2"
      shift 2
      ;;
    --checksums)
      (( $# >= 2 )) || die "missing value for --checksums"
      checksums="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      usage
      die "unknown argument: $1"
      ;;
  esac
done

[[ -n "$version" ]] || die "missing required --version flag"
[[ -n "$checksums" ]] || die "missing required --checksums flag"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "invalid release version \"$version\" (expected vX.Y.Z)"

template="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/tinacloud.rb.tmpl"
[[ -f "$template" && -r "$template" ]] || die "template not found or unreadable: $template"

checksums_source="/dev/stdin"
if [[ "$checksums" != "-" ]]; then
  [[ -f "$checksums" && -r "$checksums" ]] || die "checksums file not found or unreadable: $checksums"
  checksums_source="$checksums"
fi

darwin_aarch64=""
darwin_x86_64=""
linux_aarch64=""
linux_x86_64=""
# Newline-delimited list of every filename seen, to reject duplicates.
seen=$'\n'
line_num=0

while IFS= read -r line || [[ -n "$line" ]]; do
  line_num=$((line_num + 1))
  [[ "$line" =~ ^[[:space:]]*$ ]] && continue

  if [[ ! "$line" =~ ^[[:space:]]*([^[:space:]]+)[[:space:]]+([^[:space:]]+)[[:space:]]*$ ]]; then
    die "invalid checksums manifest: line $line_num must have two fields"
  fi
  digest="${BASH_REMATCH[1]}"
  name="${BASH_REMATCH[2]}"
  [[ "$digest" =~ ^[0-9a-fA-F]{64}$ ]] || die "invalid checksums manifest: line $line_num has invalid sha256 \"$digest\""
  case "$name" in
    .|..|\**|*/*|*\\*)
      die "invalid checksums manifest: line $line_num has non-bare filename \"$name\""
      ;;
  esac
  case "$seen" in
    *$'\n'"$name"$'\n'*)
      die "invalid checksums manifest: line $line_num has duplicate entry for \"$name\""
      ;;
  esac
  seen="$seen$name"$'\n'

  digest="$(printf '%s' "$digest" | tr 'A-F' 'a-f')"
  case "$name" in
    tinacloud-darwin-aarch64.tar.gz) darwin_aarch64="$digest" ;;
    tinacloud-darwin-x86_64.tar.gz) darwin_x86_64="$digest" ;;
    tinacloud-linux-aarch64.tar.gz) linux_aarch64="$digest" ;;
    tinacloud-linux-x86_64.tar.gz) linux_x86_64="$digest" ;;
  esac
done <"$checksums_source"

missing=""
[[ -n "$darwin_aarch64" ]] || missing="$missing tinacloud-darwin-aarch64.tar.gz"
[[ -n "$darwin_x86_64" ]] || missing="$missing tinacloud-darwin-x86_64.tar.gz"
[[ -n "$linux_aarch64" ]] || missing="$missing tinacloud-linux-aarch64.tar.gz"
[[ -n "$linux_x86_64" ]] || missing="$missing tinacloud-linux-x86_64.tar.gz"
[[ -z "$missing" ]] || die "missing required archive checksum:$missing"

# Every value is validated above as digits, dots, "v", or hex, so none can
# contain a sed metacharacter.
formula="$(sed \
  -e "s/{{VERSION}}/${version#v}/g" \
  -e "s/{{TAG}}/$version/g" \
  -e "s/{{DARWIN_AARCH64_SHA256}}/$darwin_aarch64/g" \
  -e "s/{{DARWIN_X86_64_SHA256}}/$darwin_x86_64/g" \
  -e "s/{{LINUX_AARCH64_SHA256}}/$linux_aarch64/g" \
  -e "s/{{LINUX_X86_64_SHA256}}/$linux_x86_64/g" \
  "$template")"

case "$formula" in
  *'{{'*) die "template has an unknown placeholder: $template" ;;
esac

printf '%s\n' "$formula"
