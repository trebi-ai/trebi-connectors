#!/usr/bin/env bash
# Publish the catalog to the R2 bucket behind https://catalog.trebi.ai/v1/.
# Needs R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, and
# CATALOG_SIGNING_KEY. BIN_DIR holds the program archives from the build
# job as <name>/<bin>_<os>_<arch>.tar.gz. A snapshot key that exists is never
# written again: the same bytes are skipped, and other bytes fail the run.
# A program archive that exists wins over the new build, so a second run
# after a failed one keeps the bytes that the cache can hold. Extra
# arguments go to "catalogctl build".
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
bucket="${R2_BUCKET:-trebi-catalog}"
: "${R2_ACCOUNT_ID:?}" "${R2_ACCESS_KEY_ID:?}" "${R2_SECRET_ACCESS_KEY:?}" "${CATALOG_SIGNING_KEY:?}"
export AWS_ACCESS_KEY_ID="$R2_ACCESS_KEY_ID" AWS_SECRET_ACCESS_KEY="$R2_SECRET_ACCESS_KEY" AWS_DEFAULT_REGION=auto
export GOWORK=off
s3() { aws --endpoint-url "https://${R2_ACCOUNT_ID}.r2.cloudflarestorage.com" "$@"; }
exists() { s3 s3api head-object --bucket "$bucket" --key "$1" >/dev/null 2>&1; }
put() { # key content-type cache-control
  s3 s3api put-object --bucket "$bucket" --key "$1" --body "$1" \
    --content-type "$2" --cache-control "$3" >/dev/null
  echo "put  $1"
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
(cd "$root/tools/catalogctl" && go build -o "$work/catalogctl" .)

# Read the previous index from the bucket, not through the cache.
: >"$work/previous.json"
if exists v1/index.json; then
  s3 s3 cp --only-show-errors "s3://$bucket/v1/index.json" "$work/previous.json"
fi

# Read the previous template index the same way.
: >"$work/previous-templates.json"
if exists v1/templates/index.json; then
  s3 s3 cp --only-show-errors "s3://$bucket/v1/templates/index.json" "$work/previous-templates.json"
fi

bin_dir="${BIN_DIR:-$work/bin}"
# Use the published archive of a version that the index does not list yet.
"$work/catalogctl" pending --root "$root" --previous "$work/previous.json" \
  | jq -r '.[] | "\(.name)/\(.version)/\(.bin)_\(.os)_\(.arch).tar.gz"' \
  | while read -r rel; do
    if exists "v1/bin/$rel"; then
      name="${rel%%/*}"
      mkdir -p "$bin_dir/$name"
      s3 s3 cp --only-show-errors "s3://$bucket/v1/bin/$rel" "$bin_dir/$name/${rel##*/}"
      echo "keep v1/bin/$rel (published before)"
    fi
  done

"$work/catalogctl" build --root "$root" --previous "$work/previous.json" --bin "$bin_dir" --out "$work/out" "$@"

# Build the templates before the first put, so that a template fault
# publishes nothing.
"$work/catalogctl" template-build --root "$root" --previous "$work/previous-templates.json" --out "$work/out"

cd "$work/out"
if [ -d v1/snapshots ]; then
  find v1/snapshots -type f -name '*.tar.gz' | sort | while read -r key; do
    if exists "$key"; then
      s3 s3 cp --only-show-errors "s3://$bucket/$key" "$work/published.tar.gz"
      if cmp -s "$key" "$work/published.tar.gz"; then
        echo "skip $key (published with the same bytes)"
        continue
      fi
      echo "FAIL $key is published with other bytes; bump the version" >&2
      exit 1
    fi
    put "$key" application/gzip "public, max-age=31536000, immutable"
  done
fi
if [ -d v1/templates/snapshots ]; then
  find v1/templates/snapshots -type f -name '*.tar.gz' | sort | while read -r key; do
    if exists "$key"; then
      s3 s3 cp --only-show-errors "s3://$bucket/$key" "$work/published.tar.gz"
      if cmp -s "$key" "$work/published.tar.gz"; then
        echo "skip $key (published with the same bytes)"
        continue
      fi
      echo "FAIL $key is published with other bytes; bump the version" >&2
      exit 1
    fi
    put "$key" application/gzip "public, max-age=31536000, immutable"
  done
fi
if [ -d v1/bin ]; then
  find v1/bin -type f -name '*.tar.gz' | sort | while read -r key; do
    if exists "$key"; then
      echo "skip $key (published)"
      continue
    fi
    put "$key" application/gzip "public, max-age=31536000, immutable"
  done
fi
if [ -d v1/icons ]; then
  for f in v1/icons/*.svg; do
    put "$f" image/svg+xml "public, max-age=3600"
  done
fi
for f in v1/index.json v1/index.json.sig; do
  type=application/json
  [ "$f" = v1/index.json.sig ] && type=text/plain
  put "$f" "$type" "public, max-age=300"
done
for f in v1/templates/index.json v1/templates/index.json.sig; do
  type=application/json
  [ "$f" = v1/templates/index.json.sig ] && type=text/plain
  put "$f" "$type" "public, max-age=300"
done
