Notes (tide).

- Repo `cyril-fl/tide`, branch `develop` (not the default: `Fixes #n` closes nothing, close by hand). Issues and comments in French; the subagent talks to the caller in English.
- Checks by kind (the stack up, `make up`). Never the whole `make e2e` locally: the CI runs every spec, and the image of a tag is built only once its commit's CI is green (`image.yml`).
  - patch: only the targeted tests, `make test ARGS="./<touched package>/..."`, `cd web && bun run test <file>` for a unit, `bunx playwright test <spec> -g "<name>"` for a behavior change; none for a cosmetic one. Never the whole suites.
  - minor or major (`0.x.0`, `x.0.0`): `make test`, then `cd web && bun run test && bun run typecheck && bun run lint`, plus the targeted e2e of a patch.
- Before the tag, the last CI of `develop` (`gh run list -R cyril-fl/tide -w CI -b develop -L 1`): red, fix it first, unless this release is that fix. Still running: tag anyway, `image.yml` waits for it.
- Handoff: the tag message and the issues are the handoff (versions in `git tag`, open work in `gh issue list`): no log in a memory or a plan file.
- A follow-up issue holds what is left, including a step on the user's side (an `ALTER` on the dev base or the server): it also goes in the closing comment.
- Never the wiki: the `tide-wiki` skill runs only when the user asks.
- Ignore `../deprecated/`.
- A new major `vN.0.0` (N ≥ 2): the module path in `go.mod` ends in `/vN` first, imports and install commands with it, or `go install …@latest` ignores the tag (v2.0.0, fixed in v2.0.1).
