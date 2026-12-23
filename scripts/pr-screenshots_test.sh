#!/usr/bin/env bash
# Tests pr-screenshots.sh against a throwaway repository; nothing leaves the
# machine.
set -euo pipefail

# A git hook exports GIT_DIR and friends, which would point every command below
# at the real repository.
# shellcheck disable=SC2046
unset $(git rev-parse --local-env-vars)

script="$(cd "$(dirname "$0")" && pwd)/pr-screenshots.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com

git init -q --bare "$work/origin.git"
git clone -q "$work/origin.git" "$work/repo" 2>/dev/null
cd "$work/repo"
git commit -q --allow-empty -m first
git push -q origin HEAD:main
mkdir "$work/good" "$work/bad" "$work/empty"
printf 'png' >"$work/good/sign_in-wrong_password-mobile-dark.png"
printf 'png' >"$work/bad/sign-in-wrong-password-mobile-dark.png"

failures=0
fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}
refused() { # name, expected message, arguments...
  local name=$1 want=$2 out
  shift 2
  if out="$(bash "$script" "$@" 2>&1)"; then
    fail "$name: it was accepted"
  elif [[ $out != *"$want"* ]]; then
    fail "$name: got '$out', want '$want'"
  fi
}

refused "a PR that isn't a number" "isn't a pull request number" '1;id' "$work/good"
refused "a badly named file" "isn't named <flow>-<case>-<viewport>-<theme>.png" 7 "$work/bad"
refused "a folder without images" "no .png files" 7 "$work/empty"
if [[ -n "$(git ls-remote origin refs/heads/pr-screenshots)" ]]; then
  fail "a refused run still pushed"
fi

check() { # pr
  local out sha
  out="$(bash "$script" "$1" "$work/good")" || {
    fail "PR $1: the script failed"
    return
  }
  sha="$(git ls-remote origin refs/heads/pr-screenshots | cut -f1)"
  [[ $out == *"| sign in | wrong password | mobile / dark |"* ]] || fail "PR $1: table row, got '$out'"
  [[ $out == *"https://raw.githubusercontent.com/iz-ahmad/wheelhouse-go/$sha/pr-$1/sign_in-wrong_password-mobile-dark.png"* ]] ||
    fail "PR $1: image URL, got '$out'"
}
check 7 # creates the branch
check 8 # adds to it
git fetch -q origin pr-screenshots
[[ "$(git ls-tree -r --name-only FETCH_HEAD | tr '\n' ' ')" == "pr-7/sign_in-wrong_password-mobile-dark.png pr-8/sign_in-wrong_password-mobile-dark.png " ]] ||
  fail "the branch holds more than the screenshots: $(git ls-tree -r --name-only FETCH_HEAD)"
[[ "$(git worktree list | wc -l)" == 1 ]] || fail "a worktree was left behind"
check 8 # running again with the same images succeeds

echo '*.png' >>.git/info/exclude
check 9 # images the developer's git ignores are still published
git fetch -q origin pr-screenshots
git ls-tree -r --name-only FETCH_HEAD | grep -q '^pr-9/' || fail "PR 9: the table links to images that weren't pushed"

((failures == 0)) || exit 1
echo "ok: pr-screenshots.sh"
