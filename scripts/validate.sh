#!/usr/bin/env bash
# Validate the catalog. With no names, it checks every entry.
#
#   scripts/validate.sh [--skills] [--conformance] [--no-external-cli] [--check-assets] [--lint] [--template name]... [name...]
#
# A bare name is a connector name. --template <name> names a template entry
# in templates/. Each run validates every template entry, or only the named
# ones when --template is given.
#
# --lint builds the bundle of each template entry and runs "trebi template
# lint" on the bundle and on the folder. It needs a trebi on PATH that has
# the template lint command.
#
# --skills builds the program of each entry with install.catalog and runs
# "catalogctl skills" on it: the contract of "<bin> skills", the examples of
# the guide against the command tree, the usage of each command, and the
# Trebi surface in the guide. It needs no trebi on PATH. An entry with no
# program has no skills command, so the check skips it.
#
# --conformance runs "trebi connector conformance --manifest catalog/<name>"
# for each entry. When connectors/<bin> has the program of the entry, it
# builds the program first and puts it on PATH. It needs a trebi on PATH
# that has the conformance command. For a program in connectors/, it adds
# --strict, so a warn row also fails. The fakes in scripts/fakes (for example
# psql) go on PATH first, so an entry that wraps a system program needs no
# server.
#
# --no-external-cli skips the actions.cli suite for an entry whose CLI the
# catalog does not build. CI uses it, because the runner does not have those
# CLIs. Run the full check on your machine with the CLI installed.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
conformance=0
skills=0
lint=0
external_cli=1
flags=()
names=()
templates=()
while [ $# -gt 0 ]; do
  case "$1" in
    --conformance) conformance=1 ;;
    --skills) skills=1 ;;
    --lint) lint=1 ;;
    --no-external-cli) external_cli=0 ;;
    --check-assets) flags+=(--check-assets) ;;
    --template)
      [ $# -ge 2 ] || { echo "FAIL --template needs a name" >&2; exit 1; }
      templates+=("$2")
      shift
      ;;
    *) names+=("$1") ;;
  esac
  shift
done

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
(cd "$root/tools/catalogctl" && GOWORK=off go build -o "$tmp/catalogctl" .)
"$tmp/catalogctl" validate --root "$root" ${flags[@]+"${flags[@]}"} ${names[@]+"${names[@]}"}

# The schema is vendored from trebi. Compare it when a sibling checkout exists.
upstream="$root/../trebi/internal/connectors/manifest/schema.json"
if [ -f "$upstream" ] && ! cmp -s "$upstream" "$root/schema/trebi-connector.schema.json"; then
  echo "FAIL schema/trebi-connector.schema.json differs from $upstream" >&2
  exit 1
fi

# The template schema and the contract fixtures are vendored from trebi too.
upstream="$root/../trebi/internal/templates"
if [ -d "$upstream" ]; then
  if [ -f "$upstream/trebi-template.schema.json" ] && ! cmp -s "$upstream/trebi-template.schema.json" "$root/schema/trebi-template.schema.json"; then
    echo "FAIL schema/trebi-template.schema.json differs from $upstream/trebi-template.schema.json" >&2
    exit 1
  fi
  if [ -d "$upstream/testdata/contract" ] && ! diff -r "$upstream/testdata/contract" "$root/tools/catalogctl/testdata/contract" >/dev/null; then
    echo "FAIL tools/catalogctl/testdata/contract differs from $upstream/testdata/contract" >&2
    exit 1
  fi
fi
"$tmp/catalogctl" template-validate --root "$root" ${templates[@]+"${templates[@]}"}

if [ "$lint" = 1 ]; then
  if ! command -v trebi >/dev/null || ! trebi template lint --help >/dev/null 2>&1; then
    echo "FAIL trebi on PATH has no \"template lint\" command; install a newer trebi release" >&2
    exit 1
  fi
  "$tmp/catalogctl" template-bundle --root "$root" --out "$tmp/bundles" ${templates[@]+"${templates[@]}"} >/dev/null
  lint_failed=()
  while IFS=$'\t' read -r name version _; do
    [ -n "$name" ] || continue
    ok=1
    for target in "$tmp/bundles/$name-$version.trebi-template" "$root/templates/$name"; do
      if ! result="$(trebi template lint "$target" 2>&1)"; then
        echo "$result" >&2
        ok=0
        break
      fi
    done
    if [ "$ok" = 1 ]; then echo "ok   $name lint"; else lint_failed+=("$name"); fi
  done < <("$tmp/catalogctl" template-entries --root "$root" ${templates[@]+"${templates[@]}"})
  if [ ${#lint_failed[@]} -gt 0 ]; then
    echo "FAIL template lint: ${lint_failed[*]}" >&2
    exit 1
  fi
fi

bin="$tmp/bin"
mkdir "$bin"
entries="$("$tmp/catalogctl" entries --root "$root" ${names[@]+"${names[@]}"})"

# build_programs builds the program of each entry whose source is in
# connectors/, once, into $bin.
build_programs() {
  local name version cli
  while IFS=$'\t' read -r name version cli; do
    if [ -n "$cli" ] && [ -d "$root/connectors/$cli" ] && [ ! -x "$bin/$cli" ]; then
      "$root/connectors/$cli/scripts/build.sh" "$version" "$bin/$cli" >/dev/null
    fi
  done <<<"$entries"
}

if [ "$skills" = 1 ]; then
  build_programs
  "$tmp/catalogctl" skills --root "$root" --bin "$bin" ${names[@]+"${names[@]}"}
fi

[ "$conformance" = 1 ] || exit 0
if ! command -v trebi >/dev/null || ! trebi connector conformance --help >/dev/null 2>&1; then
  echo "FAIL trebi on PATH has no \"connector conformance\" command; install a newer trebi release" >&2
  exit 1
fi
if [[ "$(trebi connector conformance --help 2>&1)" != *--strict* ]]; then
  echo "FAIL trebi on PATH has no --strict; install a newer trebi release" >&2
  exit 1
fi

build_programs
cp "$root"/scripts/fakes/* "$bin"/
export PATH="$bin:$PATH"
failed=()
while IFS=$'\t' read -r name version cli; do
  [ -n "$name" ] || continue
  suites=()
  if [ -n "$cli" ] && [ -d "$root/connectors/$cli" ]; then suites+=(--strict); fi
  if [ -z "$cli" ] && [ "$external_cli" = 0 ]; then
    echo "note $name: the catalog builds no CLI, so the actions.cli suite is skipped"
    for s in manifest install inputs actions.mcp events.lines protocol folder; do suites+=(--suite "$s"); done
  fi
  if trebi connector conformance --manifest "$root/catalog/$name" ${suites[@]+"${suites[@]}"}; then
    echo "ok   $name conformance"
  else
    echo "FAIL $name conformance" >&2
    failed+=("$name")
  fi
done <<<"$entries"
if [ ${#failed[@]} -gt 0 ]; then
  echo "FAIL conformance: ${failed[*]}" >&2
  exit 1
fi
