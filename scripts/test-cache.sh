#!/bin/sh
# Test-result cache for phase development (docs/SEAMS.md).
# Key: git tree hash of the working copy (staged+unstaged
# tracked changes via `git stash create` fallback to HEAD)
# plus Go version plus package list. Unchanged code reuses
# the recorded result; any change misses. Phase close
# still runs the full suite uncached: --full does that.
set -eu
cd "$(dirname "$0")/.."
export PATH="$HOME/go-toolchain/bin:$PATH"
# /tmp is a 512M tmpfs on this VM; the linker needs more.
export TMPDIR="${TMPDIR:-$PWD/.tmp}"
mkdir -p "$TMPDIR" .testcache

if [ "${1:-}" = "--full" ]; then
    exec go test ./... -p 1 -count=1 -v
fi
pkgs="${*:-./internal/content/smallbatch/}"

# HEAD plus the tracked working-tree diff (stash-create
# hashes embed timestamps, so they never repeat).
tree=$( { git rev-parse HEAD; git diff HEAD; } | sha256sum | cut -d' ' -f1)
# Untracked Go files are not in the stash tree; fold their
# names+hashes in so new files also bust the cache.
untracked=$(git ls-files --others --exclude-standard -- '*.go' \
    | while read -r f; do sha256sum "$f"; done | sha256sum | cut -d' ' -f1)
key=$(printf '%s %s %s %s' "$tree" "$untracked" \
    "$(go version)" "$pkgs" | sha256sum | cut -d' ' -f1)
cache=".testcache/$key"

if [ -f "$cache" ]; then
    echo "cached (key $key):"
    cat "$cache"
    exit "$(sed -n 's/^exit=//p' "$cache")"
fi

set +e
out=$(go test $pkgs -count=1 2>&1)
code=$?
set -e
printf 'exit=%s\npkgs=%s\n%s\n' "$code" "$pkgs" "$out" > "$cache"
printf '%s\n' "$out"
exit "$code"
