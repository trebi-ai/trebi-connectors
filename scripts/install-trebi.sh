#!/usr/bin/env bash
# install-trebi.sh <dir>: download the newest trebi release for linux/amd64
# into <dir>, check it against SHA256SUMS, and print the folder of the program.
set -euo pipefail

dir="$1"
repo=https://github.com/trebi-ai/trebi
mkdir -p "$dir"
tag="$(curl -fsSLI --retry 3 -o /dev/null -w '%{url_effective}' "$repo/releases/latest")"
tag="${tag##*/}"
asset="trebi_${tag#v}_linux_amd64.tar.gz"
for f in "$asset" SHA256SUMS; do
  curl -fsSL --retry 3 -o "$dir/$f" "$repo/releases/download/$tag/$f"
done
(cd "$dir" && grep -E "[[:space:]]\*?${asset}\$" SHA256SUMS | sha256sum -c - >&2)
tar -xzf "$dir/$asset" -C "$dir"
[ -x "$dir/trebi" ] || { echo "::error::$asset has no trebi program" >&2; exit 1; }
echo "trebi $tag" >&2
echo "$dir"
