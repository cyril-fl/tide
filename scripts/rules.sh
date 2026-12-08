#!/bin/sh
# House rules a grep can check, so neither an agent nor a human has to remember them.
# Usage: scripts/rules.sh [files...] (default: every tracked file). Run by lefthook and CI.
cd "$(git rev-parse --show-toplevel)" || exit 1
fail=0

# rule <files regex> <line regex> <message>
rule() {
	files=$1 line=$2 msg=$3
	shift 3
	hits=$({ if [ $# -gt 0 ]; then printf '%s\n' "$@"; else git ls-files; fi; } | grep -E "$files" | xargs -r grep -HsnE "$line")
	[ -z "$hits" ] && return
	printf '%s\n%s\n\n' "$msg" "$hits"
	fail=1
}

rule '\.go$' '(RETURNING|returning) \*|Returning\("\*"\)' \
	'RETURNING lists the columns ("?Columns"), never *: an old column left in a base must not break a scan.' "$@"
rule '\.(go|ts|vue|js|mjs|css)$' '(//|#|/\*|<!--) *shortcut:' \
	'Known limits are "TODO: <the limit>, <when to fix it>" comments, not "shortcut:".' "$@"
rule '\.go$' 'GetErr\(\)( *[!=]= *nil|; *[A-Za-z_]+ *[!=]= *nil)' \
	'A plum Process is checked with HasErr(), then GetErr() reads the error: never GetErr() != nil nor err := p.GetErr(); err != nil.' "$@"
rule '^web/test/e2e/.*\.ts$' 'waitForTimeout\(' \
	'An e2e waits for what the app shows (the url, a toast, waitForResponse, a request event), never a fixed timeout: it hides races and flakes on a slow runner.' "$@"
rule '^web/playwright\.config\.ts$' '^\s*retries\s*:' \
	'No Playwright retries: they hide the real races (the ⌘Z one was a bug of the app). Reproduce a flake with --repeat-each 10 instead.' "$@"
rule '^web/test/.*\.ts$' '\b(test|it|describe)(\.describe)?\.only\(' \
	'No .only in a test: it silently skips every other test of the file, in CI too.' "$@"
# Skips and removed tests or assertions: scripts/tests-kept.sh, on each commit's diff.

# Paths, not lines: the layout of the app's components, checked on the whole tree.
hits=$(git ls-files web/app/components | grep -vE '^web/app/components/(note|items|dialogs|sidebar|app|ui)/[^/]+\.vue$')
[ -n "$hits" ] && { printf '%s\n%s\n\n' 'A component goes in components/<note|items|dialogs|sidebar|app|ui>/, one level: no file at the root, no nested folder.' "$hits"; fail=1; }
hits=$(git ls-files web/app/components | sed 's#.*/##' | sort | uniq -d)
[ -n "$hits" ] && { printf '%s\n%s\n\n' 'Component names are unique (pathPrefix: false): of two files of one name, Nuxt keeps only one.' "$hits"; fail=1; }

exit $fail
