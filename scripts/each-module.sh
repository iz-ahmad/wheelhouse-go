#!/usr/bin/env bash
# Runs a command in every Go module of the repository.
#
# Usage: scripts/each-module.sh <command> [argument...]
set -euo pipefail

cd "$(dirname "$0")/.."
# ui/e2e/snapshots is a module only so that its images stay out of this one, and
# a go.mod under testdata belongs to a test's fixture.
mapfile -t modules < <(find . -name go.mod -not -path '*/node_modules/*' -not -path '*/testdata/*' -not -path './ui/e2e/snapshots/*' -printf '%h\n' | sort)
for module in "${modules[@]}"; do
  echo "== $module"
  (cd "$module" && "$@")
done
