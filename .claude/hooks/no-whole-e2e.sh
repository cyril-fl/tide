#!/usr/bin/env bash
# PreToolUse on Bash: refuses the whole e2e suite. Locally only targeted tests; the CI runs every spec (ci.yml, 3 shards).
# Quoted text is dropped (a commit message may say "make e2e"), and only a command at the start of a segment counts.
cmd=$(jq -r '.tool_input.command // ""' | sed -E "s/'[^']*'//g; s/\"[^\"]*\"//g")
seg='(^|[;&|(][[:space:]]*)'
whole=0
if grep -qE "${seg}make[[:space:]]+e2e([[:space:]]|[;&|)]|\$)" <<<"$cmd"; then
  whole=1
elif grep -qE "${seg}((bunx|npx)[[:space:]]+)?playwright[[:space:]]+test|${seg}bun[[:space:]]+(--bun[[:space:]]+)?run[[:space:]]+e2e" <<<"$cmd" &&
  ! grep -qE '\.spec\.ts|[[:space:]](-g|--grep|--list)([[:space:]=]|$)' <<<"$cmd"; then
  whole=1
fi
[ "$whole" = 1 ] || exit 0
echo 'The whole e2e suite never runs locally: run only the targeted tests (bunx playwright test <spec> -g "<name>"), the CI runs every spec. If the user asked for the whole suite, tell them to run `! make e2e` themselves.' >&2
exit 2
