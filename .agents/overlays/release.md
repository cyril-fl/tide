Notes (tide).

- Repo `cyril-fl/tide`, branch `develop` (not the default: `Fixes #n` closes nothing, close by hand). Issues and comments in French; the subagent talks to the caller in English.
- Checks by kind (the stack up, `make up`):
  - patch: only the targeted tests, `make test ARGS="./<touched package>/..."`, `cd web && bun run test <file>` for a unit, `bunx playwright test <spec> -g "<name>"` for a behavior change; none for a cosmetic one. Never the whole suites.
  - minor or major (`0.x.0`, `x.0.0`): everything, `make test`, then `cd web && bun run test && bun run typecheck && bun run lint`, then the whole `make e2e`.
- Handoff: update the « Reprise » section of the plan file named in the roadmap memory (`~/.claude/projects/-Users-cyrilflambard-Devloppement-go-notes-develop/memory/roadmap-v0-12.md`), and that memory.
- A follow-up issue holds what is left, including a step on the user's side (an `ALTER` on the dev base or the server): it also goes in the closing comment.
- Never the wiki: the `tide-wiki` skill runs only when the user asks.
- Ignore `../deprecated/`.
