package createschema

import "github.com/uptrace/bun"

// One-time queries for what createschema cannot do (a renamed or retyped column, a changed default, data to
// rewrite), run once per base and recorded in the migrations table.
// Append only, never edit nor reorder one that has shipped: its id is how a base knows it ran.
var migrations = []migration{
	migrationV1_17_3,
	migrationV1_49_0,
	migrationV2_6_0,
}

type migration struct {
	id    string
	query string
}

// v1.17.3: the sort of a folder is neutral by default, "title" before.
var migrationV1_17_3 = migration{"v1.17.3-sort-neutral", `
	ALTER TABLE users ALTER COLUMN sort SET DEFAULT '';
	UPDATE users SET sort = '' WHERE sort = 'title'`}

// runMigrations runs, in the schema's transaction, the migrations this base has not run yet. The INSERT claims one
// first: a server and a CLI starting together wait on its row, and the second skips it.
func (p *run) runMigrations() {
	p.cache.steps = append(p.cache.steps, func(tx bun.Tx) {
		if p.HasErr() {
			return
		}
		_, err := tx.ExecContext(p.ctx, `CREATE TABLE IF NOT EXISTS migrations (id text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`)
		p.SetErr(err)
		for _, m := range migrations {
			if p.HasErr() {
				return
			}
			result, err := tx.ExecContext(p.ctx, `INSERT INTO migrations (id) VALUES (?) ON CONFLICT DO NOTHING`, m.id)
			if err != nil {
				p.SetErr(err)
				return
			}
			if claimed, _ := result.RowsAffected(); claimed == 1 {
				_, err = tx.ExecContext(p.ctx, m.query)
				p.SetErr(err)
			}
		}
	})
}

// v1.49.0: sessions gained last_seen_at, default now by createschema: an existing one is given its last use as the old
// listusers read it (expiry less the 30 days lifetime, createsession.Lifetime), else every account would look active now.
var migrationV1_49_0 = migration{"v1.49.0-session-last-seen", `
	UPDATE sessions SET last_seen_at = expires_at - interval '30 days'`}

// v2.6.0: forks keep their original's title and are told apart by a number (metadata_notes.fork_number), unique in
// their family (the root original and every fork under it), given to those made before by order of creation, the
// trashed ones counted: a number is never reused.
var migrationV2_6_0 = migration{"v2.6.0-fork-number", `
	WITH RECURSIVE family AS (
		SELECT item_id, item_id AS root FROM metadata_notes
		WHERE fork_of IS NULL OR fork_of NOT IN (SELECT item_id FROM metadata_notes)
		UNION SELECT mn.item_id, family.root FROM metadata_notes AS mn JOIN family ON mn.fork_of = family.item_id
	)
	UPDATE metadata_notes AS mn SET fork_number = n.number
	FROM (
		SELECT f.item_id, row_number() OVER (PARTITION BY f.root ORDER BY i.created_at, i.id) AS number
		FROM family AS f JOIN items AS i ON i.id = f.item_id
		WHERE f.item_id <> f.root
	) AS n
	WHERE mn.item_id = n.item_id`}
