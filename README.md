# Tide

**A self-hosted markdown notes app, a bit like Obsidian, that you open from your phone, your tablet or your terminal.**

Notes live in folders and connect through their `[[links]]` and `#tags`. A Go server on PostgreSQL holds them, encrypted, and serves a web app, a CLI and an MCP server for AI agents.

![A note in the Tide web app](https://raw.githubusercontent.com/wiki/cyril-fl/tide/images/app-note.png)

## Features

- **Writing**: a rich markdown editor with a source mode, Mermaid diagrams, LaTeX formulas and hidden comments (`%%…%%`, `<!--…-->`).
- **Organizing**: folders, favorites, pins, `#tags` written in the text, smart folders.
- **Linking**: `[[links]]`, backlinks, embedded notes (`![[Note]]`), a graph, broken links spotted.
- **Finding**: a ⌘K palette over titles and text, find and replace across every note.
- **History**: every note keeps its versions, to compare, restore or fork and merge back.
- **Images and files**: paste or drop them in a note.
- **Accounts**: several per server, by invitation, each with its notes encrypted in the database.
- **Your look**: themes, light and dark mode, snippets, settings that follow you across devices.
- **Your data**: import an Obsidian vault, export everything as markdown.
- **Live**: what an agent, the CLI or another device changes shows at once in the open web app.

## Documentation

The [wiki](https://github.com/cyril-fl/tide/wiki) is the manual, one page per subject:

| I want to | Read |
|---|---|
| Install it or host it | [Installation](https://github.com/cyril-fl/tide/wiki/Installation), [Administration](https://github.com/cyril-fl/tide/wiki/Administration) |
| Use the web app | [Web app](https://github.com/cyril-fl/tide/wiki/Web-app), [Editor](https://github.com/cyril-fl/tide/wiki/Editor), [History and merge](https://github.com/cyril-fl/tide/wiki/History-and-merge), [Plans](https://github.com/cyril-fl/tide/wiki/Plans) |
| Use the terminal | [CLI](https://github.com/cyril-fl/tide/wiki/CLI) |
| Connect an agent | [Agents](https://github.com/cyril-fl/tide/wiki/Agents), [MCP.md](./MCP.md) |
| Call the API | [API](https://github.com/cyril-fl/tide/wiki/API), [`docs/swagger.yaml`](./docs/swagger.yaml) |
| Work on the code | [Architecture](https://github.com/cyril-fl/tide/wiki/Architecture), [Contributing](https://github.com/cyril-fl/tide/wiki/Contributing) |

## Try it locally

You need [Go](https://go.dev/), [Bun](https://bun.sh/) and Docker ([Colima](https://github.com/abiosoft/colima) on macOS).

```sh
git clone https://github.com/cyril-fl/tide.git && cd tide
cp .env.example .env    # then fill in the passwords and TIDE_SECRET (openssl rand -base64 32)
make setup              # git hooks
make up                 # Postgres, Silo and the API in Docker, the web app on :3000
```

Open http://localhost:3000 (`localhost`, not `127.0.0.1`): on an empty database, it asks you to create the first account, which becomes admin. `make down` stops everything.

## Host it

Each `v*` tag publishes the `ghcr.io/cyril-fl/tide` image (amd64 and arm64), which serves the API and the web app. On the server, put [`compose.prod.yaml`](./compose.prod.yaml) next to a `.env` copied from [`.env.prod.example`](./.env.prod.example):

```sh
docker compose -f compose.prod.yaml up -d                                               # start
docker compose -f compose.prod.yaml pull && docker compose -f compose.prod.yaml up -d   # update
```

Tide listens on `127.0.0.1:8080`: put Tailscale or an HTTPS proxy in front, and set `WEB_ORIGIN` to the address the browser types. The proxy must not buffer `/api/events`, the live changes (a stream of server-sent events): Tailscale Serve and Caddy pass it as it is. New versions add their tables and columns at startup by themselves.

> ⚠️ **`TIDE_SECRET` encrypts the notes.** Keep a copy in a password manager, never in a backup: without it, the notes are unreadable.

New accounts come from invitation links that the admin makes in the app's settings. Accounts, the admin commands (`tide-server user add`, `list`, `disable`, `enable`, `revoke`, `sessions`, `plan`, `purge`, `delete`, `reset-password`, `rotate-secret`) and the encryption are detailed in the [reference](./docs/reference.md#accounts).

## Use it from the terminal

`tide` is the CLI, a client of the API that works against any Tide server:

```sh
go install github.com/cyril-fl/tide/v2/cmd/tide@latest
tide login https://notes.example.ts.net   # prints a code to allow in the web app
```

`tide` alone shows the account, its last changed notes and the commands to start with; `tide --help` lists them all.

A tour of what it does:

```sh
tide add note --content "# Ideas" --parent /Projects     # a missing value opens a form
cat ideas.md | tide edit note /Projects/Ideas --content -
tide edit note /Projects/Ideas --replace teh --with the   # or --title, --section <heading> --with
tide show note /Projects/Ideas --json                     # by path or by UUID; tags, dates and lock
tide show note /Projects/Ideas --history                  # its versions; --version <uuid> shows one, edit note --restore-version brings it back
tide show note /Inbox/A /Inbox/B --truncate 300 --json   # several notes in one request, only the start of each
tide show folder /Inbox --tags --length --preview 80 --limit 100 --json   # a page of a folder, the root without one
tide move /Projects/Ideas --parent /Archives
tide fork /Projects/Plan                      # a copy of the note's text that remembers its original; show note <fork> --json adds fork_of and base
tide merge /Projects/Plan@1 --keep               # merge the fork into its original line by line; conflicts are listed and nothing is written, --content - gives the merged text; --trash/--keep or the account's after_merge decide the fork's fate
tide rebase /Projects/Plan@1                    # bring the original's changes into the fork (same conflicts and --content -)
tide unmerge /Projects/Plan@1                # undo the fork's last merge: the original gets its text back (refused if it is locked, changed since or in the trash)
tide search recipe --limit 50 --offset 50 --json | jq -r '.[].id'
tide search --tag idea --tag-any cooking --text-not draft   # --folder, --folder-not, --untagged, --empty-sections, --max-length, --edited-before
tide show duplicates                                   # notes sharing a title, grouped (--same-path: sharing a path), --json
tide tag notes --folder /Archives --add old --remove todo --dry-run   # notes by path or the filters of search; --summary: counts and failures only
tide show tag --similar    # tags a typo, case, accent or plural apart, grouped with their note counts
tide show tag --prefix cui --min-notes 3          # some tags (also for --similar); show tag <tag> --limit --offset pages its notes
tide show links           # the broken links: [[links]] to no note, trashed notes, missing files
tide show links /Projects/Plan --json   # a note's links, backlinks and the notes sharing its tags
tide add file photo.jpg                  # prints the markdown that cites it; show file <uuid> --output copy.jpg gets it back
tide add snippet Recipe --content -      # snippets: show snippet, remove snippet
tide add skill recipes --description "Format my recipes" --content -   # agent skills of the account (Advanced): show skill, remove skill
tide add search Cooking --tag idea --folder /Recipes --folder-not /Recipes/Old   # saved searches (Pro): show search [<name>], edit search, remove search
tide edit tag draft wip --merge --dry-run --summary   # how many notes the merge rewrites, without their diff
tide remove tag inbox --dry-run --keep-empty   # the notes it changes; --keep-empty trashes none, --summary lists none
tide replace teh the --folder /Projects --folder-not /Projects/Old --dry-run   # every note's occurrences, then without --dry-run replaces them all (Advanced plan)

tide finder               # browse, open, edit in the terminal
tide graph                # walk between notes that share tags
tide recent --limit 10    # the last changed notes, 50 by default
tide pinned               # the pinned notes and folders

tide export ~/notes-md    # every note as markdown
tide import ~/Obsidian/vault

tide trash                  # ↳ restores a removal, ^D deletes it for good; 50 by default, --limit 0 for all
tide restore <uuid>         # the same restore for a script
tide trash empty [<uuid>]   # delete the trash for good, or one removal of it; asks first, --yes for a script
tide add note --content "# Idea" --json | jq -r .id   # every write takes --json too: what the API answered
tide add token "backup script" --expires 30d   # an API token for a script
```

`tide <command> --help` details each command. Titles, tags, links and import rules are in the [reference](./docs/reference.md#notes-titles-and-tags).

## Let an agent use it

```sh
tide mcp    # an MCP server on stdin/stdout, acting for your `tide login` session
```

It gives an agent (Claude Code, Codex…) 26 tools to read, write, tag, move and trash your notes, edit your snippets, your agent skills and your saved searches, and serves its skills by the Skills over MCP extension. An agent with a shell can script the CLI instead: every command that reads takes `--json`, and the CLI does all the MCP does, so a loop over hundreds of notes costs one script rather than hundreds of tool calls. For the Claude app on a phone or ChatGPT, the server can also serve them over HTTP with an OAuth sign-in. Setup and precautions: **[MCP.md](./MCP.md)** (in French).

## The API

Everything goes through a JSON API under `/api`, behind a session cookie or an `Authorization: Bearer` token. The contract is [`docs/swagger.yaml`](./docs/swagger.yaml); the routes, statuses and security rules are summed up in the [reference](./docs/reference.md#api).

## Configuration

The variables of `tide-server` (the CLI needs none, its session comes from `tide login`):

| Variable | Role | Default |
|---|---|---|
| `POSTGRES_USER`, `POSTGRES_PASSWORD` | Database credentials | |
| `POSTGRES_DB` | Database name | `tide` |
| `POSTGRES_HOST` | Host | `localhost` |
| `PORT` | PostgreSQL port | `5432` |
| `S3_ENDPOINT` | Address of Silo, without `http://` (`note-silo:9000` in `.env.docker`) | |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | Silo credentials, which also create it at the first `make up` | |
| `S3_BUCKET` | Bucket for images, created at first launch | |
| `S3_SECURE` | `true` to talk to Silo over HTTPS | no |
| `TIDE_SECRET` | Encryption key of the notes, 32 bytes in base64 | none: required to write |
| `TIDE_ADD_USER_MODE` | Initial value of the `add_user_mode` setting: `invitation` or `public` | `invitation` |
| `TIDE_CLI_TOKEN_LIFETIME` | Initial value of the `cli_token_lifetime` setting, how long the token of a `tide login` works: `7d`, `30d`, `90d`, `1y` or `never` | `90d` |
| `TIDE_HOST_NAME`, `TIDE_HOST_PASSWORD` | Create the first account at startup, then empty them | |
| `WEB_ORIGIN` | Origin of the web app | none |
| `CONFIG_FILE` | Replaces the embedded configuration | `config/config.yaml`, built into the binary |

Five settings live in the database, not in the variables, and change on a running server without a restart: `mcp_enabled` (the MCP over HTTP is served or not, on the address of `--mcp-addr`), `web_enabled` (the web app of `--web` is served or not; the API stays), `add_user_mode`, `cli_token_lifetime` and `inactive_accounts` (`never` by default, or `90d`, `180d`, `1y`, `2y`: the hourly cleanup deletes for good, with all its data, an account unused that long, no login, request, token use or recorded action; never an admin, and no notice before). The first start stores the flags of `serve` (the two variables above) as their initial values, then the database decides.

```sh
tide-server settings                        # mcp_enabled: true, web_enabled: true, add_user_mode: invitation, cli_token_lifetime: 90d, inactive_accounts: never
tide-server settings set mcp_enabled false  # a running server applies it at once
```

`tide-server status` (`--json` for scripts) shows what the server does, one row per part with the same columns, state, version, address and the time it took to answer: the running `serve` (`api`, `mcp`, `web`, from a row it refreshes every 30 seconds in the database, with the addresses it listens on and its last 20 errors; a clean stop is marked at once, a crash shows as a heartbeat older than 90 seconds), each of its parts asked over HTTP, then `postgres` and `silo`. A part that fails says why in a word (`refused`, `timeout`, `no host`, `auth failed`, `no bucket`…) and a sentence. Then the storage (database, files and those no note cites any more, trash) and the accounts (disabled, online now, active in the last 7 days). The figures are the admin's: no API route gives them. The online and active accounts are those with a session or an API token used in the last 5 minutes or 7 days; each use is noted at most once a minute. The trash size is the stored text of the trashed notes, not the files they cite.

Every action of the screen below has its command, for scripts and a plain shell:

```sh
tide-server restart api   # or mcp: the running serve restarts it in the same process
tide-server cleanup       # serve's hourly round now: index the notes, purge what expired
tide-server activity cyril --period 90d --kind delete   # the journal: who did what, when, from which client
```

`tide-server activity [<name>]` reads the journal of the accounts, the newest first (`--period` `1d`, `7d` by default, `30d`, `90d`, `180d` or `all`; `--kind`; `--limit`, 100 by default; `--json`): when, the account, the action (`create`, `edit`, `rename`, `move`, `delete`, `restore`, `empty_trash`, `import`, `replace`, `login`, `token_created`, `token_deleted`), the title of the item at that time, and the client: `app`, `cli`, `mcp` (`tide mcp` and the MCP over HTTP) or `api` (a script's token). Each entry is written in the transaction of its action. The saves of a note from one client, less than 30 minutes apart, are one `edit`; an import, a replace or an emptied trash is one entry with the number of notes. The titles are sealed with the key of the account, like the notes, so an item purged since stays readable here. Nothing is removed but with the account. No API route nor page of the app shows it: it is the admin's.

`tide-server admin` puts all of that in one screen, for an SSH session from a tablet (60 columns are enough): `make admin` on the dev stack, `make admin` on a server too (`podman compose exec notes /tide-server admin`; a terminal is needed, hence `-it` with docker). Five tabs, `←→` or `1` to `5` to move between them, `q` to quit; the shortcuts of the view are at the bottom, and a destructive action asks `y/n` first.

- **Status**: *Tide* (`api`, `mcp`, `web`: what `serve` runs) then *Services* (`postgres`, `silo`), one row each with a dot (green ok, gray off, red problem) and the same columns: state, version, address, ping. `api` turns red on an error of `serve` in the last 10 minutes. `↑↓` move over the five rows, `enter` opens the sheet of one: its state and since when this screen has seen it fail, why in a sentence, its details, and for `api` the last errors of `serve`; `r` checks everything again. From the sheets, after a `y`: restart the API (`serve` restarts its HTTP server in the same process, heard through Postgres), turn the MCP on or off (`mcp_enabled`) and restart it, turn the web app on or off (`web_enabled`). `postgres` and `silo` are other containers, and a stopped `serve` hears nothing: when one is red, its sheet gives the one command to run on the host, `make restart S=silo` (`notes`, `postgres`). Read again every 5 seconds; with the database down, it says so and still checks Silo.
- **Accounts**: every account with its plan, status, notes, creation and last activity, and above them how many are disabled, online now and active in 7 days; `/` filters by name (`esc` clears), `↑↓` and `pgup` `pgdn` move, `a` adds one, `enter` opens its sheet: change its plan (`tide-server user plan`), reset its password, disable or enable it, log it out of every device, or read its activity.
- **Storage**: the database, the files (and those no note cites any more, deleted in time by the cleanup), the trash and its retention; `enter` cleans up now (what `serve` does every hour), and the last run is shown, `serve`'s or this screen's.
- **Settings**: `↑↓` select, `enter` switches a setting to its next value (a running server applies it at once) or rotates the secret (the old one, then the word `rotate`).
- **Activity**: the journal of `tide-server activity`, the newest 500 entries of the period; `p` goes from the last day to the last 7 days, 30 days, 3 months, 6 months and all time, `/` filters by account, action, title or client, `esc` clears the filter, then goes from the account opened on its sheet back to every account. On a narrow terminal, the tabs keep the line and the name of the screen goes.

The addresses (`--addr`, `--mcp-addr`, `--published`, `--mcp-published`), `--origin`, `--web`, the secrets and `TIDE_HOST_*` stay in the flags and the compose file: they need a restart.

The commands, their help texts and their flags are defined in `config/config.yaml`, built in at compile time: rebuild after changing it, or point `CONFIG_FILE` to your file.

## Backup

```sh
make backup    # backups/tide-<date>.sql and the images in backups/tide-<date>.files/
```

To restore (this replaces the whole database; the images are added to those in Silo):

```sh
docker compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" "$POSTGRES_DB"' < backups/<file>.sql
docker compose cp backups/<file>.files silo:/tmp/restore
docker compose exec silo sh -c 'mcli alias set local http://127.0.0.1:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" && mcli mirror /tmp/restore local/notes'
```

`make purge` erases the notes, folders, tags, images, snippets and saved searches of every account, after a backup (type `purge` to confirm); accounts and settings stay.

## Development

Start with the wiki's [Architecture](https://github.com/cyril-fl/tide/wiki/Architecture) (how a request goes from the API to a process and the database) and [Contributing](https://github.com/cyril-fl/tide/wiki/Contributing) (run, test, add a command, a route, a setting or a theme).

Two binaries come out of this Go module: `tide`, the CLI and MCP, which only talks to the API; and `tide-server`, the only one on Postgres and Silo, which runs the API and the web app (`serve`) and holds the admin commands. The web app is in [`web/`](./web/README.md).

| Folder | Content |
|---|---|
| `cmd/` | The `tide` and `tide-server` binaries, the declaration of the Cobra commands |
| `config/` | Configuration and command texts |
| `cli/` | Each command of `tide`, its MCP (`cli/cmd-mcp/`) and the API client |
| `core/api/` | API routes, one per folder |
| `core/server/` | `tide-server serve`, the admin commands, the MCP over HTTP and its OAuth |
| `core/services/process/` | Business logic and queries, used by the API |
| `core/domain/` | Data models |
| `web/` | The web app (Nuxt) |
| `docs/` | The OpenAPI contract and the [reference](./docs/reference.md) |

| Target | Description |
|---|---|
| `make up` / `make down` | Starts / stops the stack and the web app (Colima stays running) |
| `make api` | Rebuilds and restarts the API container |
| `make test` | Go tests in the `<POSTGRES_DB>_test` database (`ARGS=./core/...` to target a folder) |
| `make e2e` | Browser tests (Playwright) against the stack |
| `make perf` | Measures the API and the pages on an account of 50,000 generated notes |
| `make openapi` | Regenerates `docs/swagger.yaml` (then `bun run types` in `web/`) |
| `make backup` / `make purge` | See *Backup* |
| `make pgsql` | Opens psql, or runs a query with `QUERY="..."` |
| `make connect` | Logs the CLI in to an API (`TO=local` or `TO=fedora`) |
| `make setup` | Installs the git hooks (lefthook) |

The stack of [`compose.yaml`](./compose.yaml): Postgres 18 on `127.0.0.1:5432`, Silo on `:9000` (console `:9001`), the API on `:8080` and its MCP on `:8081/mcp`, [LibreDB Studio](http://localhost:3001) to explore the database, and `note-app`, a Go container to run Go against the stack.

To use the CLI of the repo on that stack: `go build -o "$(go env GOPATH)/bin/tide" ./cmd/tide && make connect TO=local`.

Tests run each in a rolled-back transaction of their own database, which they create the schema in. The lefthook hooks run gofmt, Prettier and actionlint, and check the commit prefix (`feat:`, `fix:`…). The [CI](./.github/workflows/ci.yml) runs on every push and PR: Go format, vet and tests; lint, format, tests, typecheck and build of the app; `swagger.yaml` and `api.d.ts` up to date; the e2e on the Docker stack; the server image built.

## Built with

[Cobra](https://github.com/spf13/cobra), [Bun](https://bun.uptrace.dev/), [MinIO Go Client](https://github.com/minio/minio-go), the [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk), [Plum](https://github.com/cyril-fl/plum), [Nuxt](https://nuxt.com/) and [Nuxt UI](https://ui.nuxt.com/), [Tiptap](https://tiptap.dev/), [KaTeX](https://katex.org/) and [Mermaid](https://mermaid.js.org/), on [Silo](https://github.com/pgsty/silo) and LibreDB Studio.

## License

[MIT](./LICENSE)
