#!/bin/sh
# A commit must not bend the tests to make them pass: fewer tests, fewer assertions or a new skip need a
# "Test-removed: <why>" line in its message, an assertion changed by a refactor a "Test-changed: <why>" one.
# Usage: scripts/tests-kept.sh <commit message file>  (lefthook commit-msg: the staged diff)
#        scripts/tests-kept.sh --rev <commit>         (CI: that commit)
cd "$(git rev-parse --show-toplevel)" || exit 1
paths="'*_test.go' '*.spec.ts' '*.test.ts'"
if [ "$1" = --rev ]; then
	msg=$(git log -1 --format=%B "$2")
	diff=$(eval git show --format= -U0 "$2" -- "$paths")
	where="commit $(git log -1 --format='%h %s' "$2")"
else
	msg=$(cat "$1")
	diff=$(eval git diff --cached -U0 -- "$paths")
	where="this commit"
fi
says() { printf '%s\n' "$msg" | grep -qE "^$1: .+"; }

lines=$(printf '%s\n' "$diff" | grep -vE '^(\+\+\+|---) ')
# count <+|-> <regex>: the added or removed lines that match.
count() { printf '%s\n' "$lines" | grep -E "^\\$1" | grep -cE "$2"; }
tests='^.[[:space:]]*(func Test|(test|it)(\.describe)?\(|describe\()'
asserts='t\.(Error|Errorf|Fatal|Fatalf|Fail|FailNow)\(|require\.|assert\.|expect(\.poll)?\('
skips='t\.Skip(f|Now)?\(|\.(skip|fixme|todo)\('

fail=0
if ! says Test-removed; then
	gone=$(($(count - "$tests") - $(count + "$tests")))
	[ "$gone" -gt 0 ] && echo "$where removes $gone test(s)." && fail=1
	gone=$(($(count - "$asserts") - $(count + "$asserts")))
	[ "$gone" -gt 0 ] && echo "$where removes $gone assertion(s)." && fail=1
	added=$(count + "$skips")
	[ "$added" -gt 0 ] && echo "$where adds $added skip(s)." && fail=1
	[ $fail -eq 1 ] && echo 'A test is fixed by fixing the code, not by weakening the test. If it has to go, say why in the message: "Test-removed: <why>".'
fi
# A refactor keeps the behavior: every assertion it removes comes back word for word (a test moved), none is rewritten.
if printf '%s\n' "$msg" | head -1 | grep -qE '^refactor(\(.+\))?!?:' && ! says Test-changed; then
	gone=$(mktemp) && back=$(mktemp) && trap 'rm -f "$gone" "$back"' EXIT
	norm() { printf '%s\n' "$lines" | grep -E "^\\$1" | grep -E "$asserts" | sed 's/^.[[:space:]]*//' | sort; }
	norm - >"$gone" && norm + >"$back"
	changed=$(comm -23 "$gone" "$back" | grep -c .)
	[ "$changed" -gt 0 ] && fail=1 &&
		echo "$where is a refactor that changes or removes $changed assertion(s): a refactor keeps the behavior. If the test was wrong, say why: \"Test-changed: <why>\"."
fi
exit $fail
