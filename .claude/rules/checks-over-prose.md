# Checks over prose

A rule a machine can check is a check, not a line in a `CLAUDE.md`: it binds agents and humans alike, every commit, and costs no context.

- A new rule, or one broken once: a grep in `scripts/rules.sh` (lefthook and CI) or a test (`TestMigrationsAppendOnly` pins the shipped migrations), with the why in its failure message. Then drop or shorten its prose.
- Prose keeps what needs judgment: tone, scope, design, when to ask.
- Worth a check only when the rule was already broken or its breakage is silent and costly; not a full `go/analysis` analyzer when a grep catches the real cases.
- Candidate left: `GetErr() != nil` or `err := ….GetErr(); err != nil` instead of `HasErr()` then `GetErr()` (broken once by an agent), a grep in `scripts/rules.sh`.
