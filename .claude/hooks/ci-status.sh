#!/usr/bin/env bash
# SessionStart: says when the last CI of develop failed, so the session fixes it before tagging anything.
run=$(gh run list -R cyril-fl/tide -w CI -b develop -L 1 --json databaseId,conclusion,displayTitle,url 2>/dev/null) || exit 0
[ "$(jq -r '.[0].conclusion' <<<"$run")" = failure ] || exit 0
id=$(jq -r '.[0].databaseId' <<<"$run")
failed=$(gh run view "$id" -R cyril-fl/tide --json jobs \
  -q '[.jobs[] | select(.conclusion=="failure") | .name + " (" + ([.steps[] | select(.conclusion=="failure") | .name] | join(", ")) + ")"] | join("; ")' 2>/dev/null)
echo "The last CI of develop is red: $(jq -r '.[0].displayTitle' <<<"$run")"
echo "Failed: ${failed:-?} — $(jq -r '.[0].url' <<<"$run")"
echo "Fix it before tagging (gh run view $id -R cyril-fl/tide --log-failed)."
