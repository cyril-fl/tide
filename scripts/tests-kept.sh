#!/bin/sh
# A commit must not weaken the tests silently (fewer tests, fewer assertions, a new skip) to make them pass.
# When it has to, its message says why in a "Test-removed: <why>" line, for the review and git log.
# Usage: scripts/tests-kept.sh <commit message file>  (lefthook commit-msg: the staged diff)
#        scripts/tests-kept.sh --rev <commit>         (CI: that commit)
cd "$(git rev-parse --show-toplevel)" || exit 1
set -- "$@" -- '*_test.go' '*.spec.ts' '*.test.ts'
if [ "$1" = --rev ]; then
	msg=$(git log -1 --format=%B "$2")
	diff=$(git show --format= -U0 "$2" "$3" "$4" "$5" "$6")
	where="commit $(git log -1 --format='%h %s' "$2")"
else
	msg=$(cat "$1")
	diff=$(git diff --cached -U0 "$2" "$3" "$4" "$5")
	where="this commit"
fi
printf '%s\n' "$msg" | grep -qE '^Test-removed: .+' && exit 0

lines=$(printf '%s\n' "$diff" | grep -vE '^(\+\+\+|---) ')
# count <+|-> <regex>: the added or removed lines that match.
count() { printf '%s\n' "$lines" | grep -E "^\\$1" | grep -cE "$2"; }
tests='^.[[:space:]]*(func Test|(test|it)(\.describe)?\(|describe\()'
asserts='t\.(Error|Errorf|Fatal|Fatalf|Fail|FailNow)\(|require\.|assert\.|expect(\.poll)?\('
skips='t\.Skip(f|Now)?\(|\.(skip|fixme|todo)\('

fail=0
gone=$(($(count - "$tests") - $(count + "$tests")))
[ "$gone" -gt 0 ] && echo "$where removes $gone test(s)." && fail=1
gone=$(($(count - "$asserts") - $(count + "$asserts")))
[ "$gone" -gt 0 ] && echo "$where removes $gone assertion(s)." && fail=1
added=$(count + "$skips")
[ "$added" -gt 0 ] && echo "$where adds $added skip(s)." && fail=1
[ $fail -eq 0 ] && exit 0
echo 'A test is fixed by fixing the code, not by weakening the test. If it has to go, say why in the message: "Test-removed: <why>".'
exit 1
