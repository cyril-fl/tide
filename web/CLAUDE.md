# web

Nuxt 4, Nuxt UI 4 (Tailwind 4), `@nuxtjs/i18n`, VueUse; client only, the Go API on `runtimeConfig.public.apiBase`.

## Commands

`bun run test` (unit tests in `test/*.test.ts`; not a bare `bun test`, which also picks the e2e specs), `bun run typecheck`, `bun run e2e` (Playwright in the installed Chrome, against `make up`), `bun run types` (API types from `../docs/swagger.yaml`), `bun run lint` (ESLint, `@nuxt/eslint`, then `jscpd`: copies over 0.1% of `app/` and `layers/` fail, see `.jscpd.json`), `bun run format` (Prettier, also run on staged files by the pre-commit hook).

## Rules

- API calls go through `useApi()`: cookies included, toast on errors, `/login` on a 401. Types come from `app/types/items.ts` (aliases of the generated `api.d.ts`), never written by hand.
- Every text is in `i18n/locales/fr.json` **and** `en.json`; French is the default.
- `layers/<feature>/` (Nuxt loads them alone, no `extends`): a feature's pages, components, composables and i18n keys (its own `i18n/locales/`), auto-imported under the same names. The graph lives in `layers/graph/` (#315), the smart folders in `layers/saved-searches/` (#319), the note history and the merge of copies in `layers/history/` (#320), the settings and account pages in `layers/settings/` (#331); the app keeps the places that cite them.
- `components/<domain>/`: `note`, `items`, `dialogs`, `sidebar`, `app` (the shell), `ui` (knows neither notes nor folders). A whole feature goes in `layers/`.
- Icons are named once in `composables/useIcons.ts`.
- Use Nuxt UI components and its tokens (`text-muted`, `bg-elevated`, `ring-primary`…), not raw colors: the themes change them.
- The account drives the app: `layouts/default.vue` loads `me` and applies locale, theme, mode and view. Settings: the `schema-column` skill.
- Themes: palettes in `app/assets/css/main.css` (`@theme static`, an accent and a `-gray` scale, the greys serving light at 50 and dark at 900), the list in `app/utils/themes.ts`, the ids repeated in `domain.Themes` (Go, a test in `core/domain/users_test.go` compares both), the names in i18n `settings.themes`, WCAG AA contrast checked by `test/themes.test.ts`. Check both modes with the `app-screenshot` skill.

## e2e

- `test/e2e/login.ts` gives each run an account of its own (a `throwaway()`, its name in `E2E_NAME`), logged in once into a session file of the run (`SESSION`, in the tmp dir), both deleted at the end; its output (the failures' files) goes to the tmp dir too: runs at once share nothing. The browser locale is `fr-FR`, so selectors read French.
- `sandbox()` of `helpers.ts` gives a test its own folder, deleted afterwards.
- `throwaway()` gives a test its own account (made in the `note-api` container, deleted with its data afterwards), for what would break the run's account: a purge, a password change.
- A test that changes the account (settings) sets it back in a `finally`: the next tests of the run share that account.
- Kept in step with `.claude/rules/e2e.md` (Claude Code's scoped rule; same three rules here for the other CLIs):
  - A new or changed test is done when it passes `bunx playwright test <spec> -g "<name>" --repeat-each 10`, not once. A CI failure is reproduced that way first (and `gh run list --workflow CI` tells if it recurs); no `retries`, they hide the real races (the ⌘Z one was a bug of the app).
  - A test waits for what the app shows of the state its next step needs (the url, a toast, `waitForResponse`), not for a change that comes first: a list redrawn is not the work finished. Never a fixed timeout.
  - In the app, what a later action reads (the undo stack, a created id) is written before the UI shows the change, or that action waits for it: not after `await refreshNuxtData()`, which the list beats.
