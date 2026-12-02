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

exit $fail
