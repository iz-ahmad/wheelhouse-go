#!/usr/bin/env bash
# Tests apidiff.sh against a throwaway module.
set -euo pipefail

# A git hook exports GIT_DIR and friends, which would point every command below
# at the real repository.
# shellcheck disable=SC2046
unset $(git rev-parse --local-env-vars)

script="$(cd "$(dirname "$0")" && pwd)/apidiff.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com

cd "$work"
git init -q -b main .
printf 'changes\n' >CHANGELOG.md
git add -A && git commit -q -m empty

commit() { git add -A && git commit -q -m "$1" && git rev-parse HEAD; }
failures=0
check() { # name, base, expected status, expected output
  local out status=0
  out="$(bash "$script" "$2" 2>&1)" || status=$?
  if [[ $status != "$3" || $out != *"$4"* ]]; then
    echo "FAIL: $1: status $status, output: $out" >&2
    failures=$((failures + 1))
  fi
}

empty="$(git rev-parse HEAD)"
printf 'module example.com/lib\n\ngo 1.27\n' >go.mod
mkdir -p internal/x
printf 'package lib\n\nfunc A() {}\n' >lib.go
printf 'package x\n\nfunc Private() {}\n' >internal/x/x.go
first="$(commit first)"
check "a base without go.mod" "$empty" 0 "no go.mod"

printf 'func B() {}\n' >>lib.go
printf 'package x\n' >internal/x/x.go
second="$(commit compatible)"
check "an addition, and a change in internal" "$first" 0 ""

printf 'package lib\n\nfunc B() {}\n' >lib.go
third="$(commit removal)"
check "a removal without a changelog entry" "$second" 1 "A: removed"

printf 'A was removed; call B.\n' >>CHANGELOG.md
commit changelog >/dev/null
check "a removal named in the changelog" "$second" 0 "A: removed"

((failures == 0)) || exit 1
echo "ok: apidiff.sh (checked up to ${third:0:7})"
