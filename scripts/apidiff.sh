#!/usr/bin/env bash
# Fails when the module's exported API changes incompatibly since the merge base
# with <base-ref> and CHANGELOG.md doesn't say so.
#
# Usage: scripts/apidiff.sh <base-ref>
set -euo pipefail

version=v0.0.0-20261221221335-b60be12c2001

(($# == 1)) || {
  echo "usage: $0 <base-ref>" >&2
  exit 2
}

merge_base="$(git merge-base "$1" HEAD)"
if ! git cat-file -e "$merge_base:go.mod" 2>/dev/null; then
  echo "apidiff: the base has no go.mod, so there is no API to compare."
  exit 0
fi

temp="$(mktemp -d)"
cleanup() {
  git worktree remove --force "$temp/base" 2>/dev/null || true
  rm -rf "$temp"
}
trap cleanup EXIT

export GOWORK=off
GOBIN="$temp/bin" go install "golang.org/x/exp/cmd/apidiff@$version"
module="$(go list -m)"

git worktree add -q --detach "$temp/base" "$merge_base"
(cd "$temp/base" && "$temp/bin/apidiff" -m -w "$temp/old" "$module")
"$temp/bin/apidiff" -m -w "$temp/new" "$module"

changes="$("$temp/bin/apidiff" -m -incompatible "$temp/old" "$temp/new")"
if [[ -z $changes ]]; then
  echo "apidiff: no incompatible changes."
  exit 0
fi

echo "$changes"
if git diff --quiet "$merge_base" HEAD -- CHANGELOG.md; then
  echo "apidiff: the API changed incompatibly. Name the change in CHANGELOG.md, with what to write instead." >&2
  exit 1
fi
echo "apidiff: incompatible changes are named in CHANGELOG.md."
