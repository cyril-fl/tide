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
rule '^core/api/.*\.go$' 'respond\.Error\(w, r, process\.GetErr\(\)\)' \
	'A handler runs its process with respond.Run(w, r, process), which answers the error itself: no process.Run then HasErr then respond.Error.' "$@"
rule '^cli/.*\.go$' 'JSON20[0-9] == nil' \
	'The CLI reads an answer with apiclient.Decode[T](client.<Route>(...)) (Paged for a page), which turns a non-2xx into the API error: no <Route>WithResponse then JSON200 == nil then Fail.' "$@"
# SQL lives in the processes (core/services/process/): a route that queries the base itself ties the API to bun and
# Postgres, which a storage behind an interface would have to undo. The files below predate the rule.
hits=$({ if [ $# -gt 0 ]; then printf '%s\n' "$@"; else git ls-files; fi; } | grep -E '^core/api/.*\.go$' |
	grep -vE '_test\.go$|^core/api/(users/route|login/route|services/throttle/throttle|services/plan/plan)\.go$' |
	xargs -r grep -HsnE '\.New(Select|Insert|Update|Delete|Raw)\(|\.(Exec|Query|QueryRow)Context\(')
[ -n "$hits" ] && { printf '%s\n%s\n\n' 'A route never queries the base: put the query in a process of core/services/process/ and run it with respond.Run.' "$hits"; fail=1; }
# Skips and removed tests or assertions: scripts/tests-kept.sh, on each commit's diff.

# The 8 px grid: spacings and sizes in steps of 8 px (Tailwind's even units), 4 px (-1) inside a component. A line
# that must stay off it (text drawn small, an alignment with Nuxt UI) follows an "off-grid: <why>" comment, which
# covers it up to the end of its tag or declaration, or sits between "off-grid:begin" and "off-grid:end".
hits=$({ if [ $# -gt 0 ]; then printf '%s\n' "$@"; else git ls-files; fi; } | grep -E '^web/(app|layers)/.*\.(vue|ts|css)$' | grep -v '\.d\.ts$' |
	xargs -r awk '
		FNR == 1 { region = 0; skip = 0 }
		/off-grid:begin/ { region = 1 }
		/off-grid:end/ { region = 0; next }
		/off-grid:/ && !region { skip = 1; next }
		!region && !skip && /(^|[ "'\''`:])-?(p[xytbserl]?|m[xytbserl]?|gap(-[xy])?|space-[xy]|top|left|right|bottom|inset(-[xy])?|start|end|w|h|size|min-[wh]|max-h)-([0-9]+\.5|3|5|7|9|11)([^0-9.\/a-z-]|$)/ { print FILENAME ":" FNR ": " $0 }
		skip && /(>|;)[[:space:]]*$/ { skip = 0 }
	')
[ -n "$hits" ] && { printf '%s\n%s\n\n' 'Spacings and sizes follow the 8 px grid: Tailwind units 2, 4, 6, 8… (8, 16, 24, 32 px), 1 (4 px) inside a component; never x.5, 3, 5, 7, 9, 11. A line that must stay off it follows an "off-grid: <why>" comment.' "$hits"; fail=1; }

# Paths, not lines: the layout of the app's components, checked on the whole tree.
hits=$(git ls-files web/app/components | grep -vE '^web/app/components/(note|items|dialogs|sidebar|app|ui)/[^/]+\.vue$')
[ -n "$hits" ] && { printf '%s\n%s\n\n' 'A component goes in components/<note|items|dialogs|sidebar|app|ui>/, one level: no file at the root, no nested folder.' "$hits"; fail=1; }
hits=$(git ls-files web/app/components | sed 's#.*/##' | sort | uniq -d)
[ -n "$hits" ] && { printf '%s\n%s\n\n' 'Component names are unique (pathPrefix: false): of two files of one name, Nuxt keeps only one.' "$hits"; fail=1; }

exit $fail
