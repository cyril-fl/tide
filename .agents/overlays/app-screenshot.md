Notes (tide): use the project's script, not the DevTools MCP.


```sh
cd web
node scripts/screenshot.mjs <out.png> [page path] [settings JSON for PATCH /api/me]
node scripts/screenshot.mjs "$SCRATCH/nord-dark.png" /settings '{"theme":"nord","color_mode":"dark"}'
```

Then read the PNG with the Read tool. Write the PNGs to the session scratchpad, never into the repo.

- `E2E_WIDTH=390` shoots at phone width (1100 by default).
- Needs the stack (`make up` at the root: API on :8080, app on :3000) and the `e2e` account (`E2E_NAME`/`E2E_PASSWORD`, default `e2e`/`e2e-password`; `tide-server user add e2e` if the script says 401). The e2e runs do not use it: each makes its own.
- The browser's color scheme does not matter: the account's `color_mode` wins. Pass `color_mode` to see light and dark.
- The script puts back only the keys it changed.
- Several themes or modes: loop in the shell, one PNG each, then compare.
- For an interaction (a click, a menu open), write a throwaway Playwright test or extend the script locally; keep `storageState` and the restore in `finally`.
