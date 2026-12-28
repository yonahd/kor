#!/usr/bin/env bash
# Shows which resource types each kor detector reads from the API, so you can see
# what it counts as usage. Pass a type (e.g. Secrets) to see only its readers.
set -euo pipefail
cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"

filter="${1:-}"
for file in pkg/kor/resources/*.go pkg/kor/crds/*.go; do
  case "$file" in *_test.go | */collect.go | */delete.go) continue ;; esac
  reads=$(grep -oE '(\)\.[A-Z][A-Za-z]+\([^()]*\)|\.Resource\([^()]*\)(\.Namespace\([^()]*\))?)\.(List|Get)\(' "$file" |
    sed -E 's/^\)?\.//; s/^Resource\(([^()]*)\).*/\1 (dynamic)/; s/\(.*\)\.(List|Get)\($//' | sort -u | paste -sd, - | sed 's/,/, /g') || true
  if [ -z "$filter" ] || grep -qiw -- "$filter" <<<"$reads"; then
    printf '%-50s %s\n' "$file" "${reads:-none}"
  fi
done
