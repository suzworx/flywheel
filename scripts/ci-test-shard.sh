#!/usr/bin/env bash
# ci-test-shard.sh SHARD TOTAL [--dry-run]: run shard SHARD (1-based) of TOTAL
# of the Go test suite. internal/flywheel, the long pole, is split by top-level
# test name (round-robin over the sorted `go test -list` names); every other
# package runs in shard 1. --dry-run prints the shard's packages and test names
# instead of running them, so the shards can be checked to cover every test.
set -euo pipefail
if [ $# -lt 2 ]; then
  echo "usage: scripts/ci-test-shard.sh SHARD TOTAL [--dry-run]" >&2
  exit 2
fi
shard=$1
total=$2
dry=${3:-}
mod=$(go list -m)
long="$mod/internal/flywheel"
names=$(go test -list '.*' "$long" | grep -E '^(Test|Example|Fuzz)[A-Za-z0-9_]*$' | LC_ALL=C sort)
pick=$(printf '%s\n' "$names" | awk -v s="$shard" -v n="$total" '(NR - 1) % n == s - 1')
others=""
if [ "$shard" = 1 ]; then
  others=$(go list ./... | grep -vx "$long" || true)
fi
if [ "$dry" = --dry-run ]; then
  printf '%s\n' $others $pick
  exit 0
fi
echo "ci-test-shard: shard $shard/$total runs $(printf '%s\n' "$pick" | grep -c .) of $(printf '%s\n' "$names" | grep -c .) internal/flywheel tests (first $(printf '%s\n' "$pick" | head -1), last $(printf '%s\n' "$pick" | tail -1))"
regex="^($(printf '%s\n' "$pick" | paste -sd'|' -))\$"
# A Windows command line holds at most 32767 characters.
if [ ${#regex} -gt 30000 ]; then
  echo "ci-test-shard: shard $shard/$total's -run pattern is ${#regex} characters; raise the shard count in .github/workflows/ci.yml" >&2
  exit 1
fi
if [ -n "$others" ]; then
  # shellcheck disable=SC2086
  go test -timeout 20m $others
fi
go test -timeout 20m -run "$regex" "$long"
