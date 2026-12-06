#!/bin/sh
# A fix proves itself: the Go tests it adds or changes fail without it. Each fix: commit touching a _test.go
# runs them on its parent's code; if they pass there, they test nothing, or their expected value was bent to the bug.
# A fix that only corrects a wrong test says why in its message: "Test-changed: <why>".
# Usage: scripts/fix-red.sh <commit>, with the env of the Go tests (CI, or `set -a && . ./.env && set +a`).
c=$1
cd "$(git rev-parse --show-toplevel)" || exit 1
git log -1 --format=%s "$c" | grep -qE '^fix(\(.+\))?!?:' || exit 0
git log -1 --format=%B "$c" | grep -qE '^Test-changed: .+' && exit 0
files=$(git diff-tree --no-commit-id -r --diff-filter=AM --name-only "$c" -- '*_test.go')
[ -z "$files" ] && exit 0

wt=$(mktemp -d)
trap 'git worktree remove --force "$wt"; rm -f "$wt.log"' EXIT
git worktree add -q --detach "$wt" "$c^" || exit 1
for f in $files; do
	mkdir -p "$wt/$(dirname "$f")" && git show "$c:$f" >"$wt/$f"
done
pkgs=$(printf '%s\n' "$files" | xargs -n1 dirname | sort -u | sed 's|^|./|')
# shellcheck disable=SC2086 # one argument per package
run() { (cd "$wt" && CONFIG_FILE=$wt/config/config.yaml go test -count=1 -p 1 $pkgs) >"$wt.log" 2>&1; }
where="commit $(git log -1 --format='%h %s' "$c")"
if run; then
	echo "$where: its tests pass without the fix ($pkgs)."
	echo 'A fix test must fail before the fix, or it proves nothing. If the commit only corrects a wrong test: "Test-changed: <why>".'
	exit 1
fi
# Red without the fix proves something only if green with it: else the base or the env failed, not the bug.
git -C "$wt" checkout -q -f --detach "$c" || exit 1
if ! run; then
	echo "$where: its tests fail with the fix too ($pkgs), so the check proves nothing:"
	tail -20 "$wt.log"
	exit 1
fi
