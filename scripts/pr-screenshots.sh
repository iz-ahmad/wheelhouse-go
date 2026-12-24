#!/usr/bin/env bash
# Publishes a pull request's screenshots on the orphan branch pr-screenshots and
# prints the Markdown table for the PR body. Images never go on master, because
# everything there is downloaded by every app that installs the module.
#
# Usage: scripts/pr-screenshots.sh <pr-number> <directory>
#
# The directory holds files named <flow>-<case>-<viewport>-<theme>.png, with
# underscores inside each part, such as sign_in-wrong_password-mobile-dark.png.
set -euo pipefail

repository=iz-ahmad/wheelhouse-go
branch="pr-screenshots"

die() {
  echo "pr-screenshots: $*" >&2
  exit 1
}

(($# == 2)) || die "usage: $0 <pr-number> <directory>"
pr=$1
[[ $pr =~ ^[1-9][0-9]*$ ]] || die "'$pr' isn't a pull request number"
[[ -d $2 ]] || die "'$2' isn't a directory"
dir="$(cd "$2" && pwd)"

shopt -s nullglob
files=("$dir"/*.png)
((${#files[@]} > 0)) || die "no .png files in $dir"
for file in "${files[@]}"; do
  [[ ${file##*/} =~ ^[a-z0-9_]+-[a-z0-9_]+-[a-z0-9_]+-[a-z0-9_]+\.png$ ]] ||
    die "${file##*/} isn't named <flow>-<case>-<viewport>-<theme>.png (lowercase, underscores inside a part)"
done

temp="$(mktemp -d)"
tree="$temp/tree"
local_branch="$branch-$$"
cleanup() {
  git worktree remove --force "$tree" 2>/dev/null || true
  git branch -q -D "$local_branch" 2>/dev/null || true
  rm -rf "$temp"
}
trap cleanup EXIT

if git ls-remote --exit-code origin "refs/heads/$branch" >/dev/null; then
  git fetch -q origin "refs/heads/$branch"
  git worktree add -q --detach "$tree" FETCH_HEAD
else
  git worktree add -q --orphan -b "$local_branch" "$tree"
fi

mkdir -p "$tree/pr-$pr"
cp "${files[@]}" "$tree/pr-$pr/"
git -C "$tree" add --force "pr-$pr" # even if *.png is ignored here
if ! git -C "$tree" diff --cached --quiet; then
  git -C "$tree" commit -q -m "chore: add screenshots for PR $pr"
  git -C "$tree" push -q origin "HEAD:refs/heads/$branch"
fi
sha="$(git -C "$tree" rev-parse HEAD)"

echo "| Flow | Case | Viewport / theme | Image |"
echo "| --- | --- | --- | --- |"
for file in "${files[@]}"; do
  name=${file##*/}
  IFS=- read -r flow case viewport theme <<<"${name%.png}"
  flow=${flow//_/ }
  case=${case//_/ }
  echo "| $flow | $case | $viewport / $theme | ![$flow, $case](https://raw.githubusercontent.com/$repository/$sha/pr-$pr/$name) |"
done
