#!/usr/bin/env bash
# Extract one version section from CHANGELOG.md for a GitHub release body.
set -euo pipefail

version="${1:-}"
version="${version#v}"
if [ -z "$version" ]; then
	echo "usage: $0 <version>" >&2
	exit 2
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
awk -v version="$version" '
	$0 ~ "^##[[:space:]]+" version "([[:space:]]|$)" { show = 1; next }
	show && /^##[[:space:]]/ { exit }
	show { print }
' "$root/CHANGELOG.md"
