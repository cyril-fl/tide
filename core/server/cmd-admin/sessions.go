package cmdadmin

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	plumprimitive "github.com/cyril-fl/plum/primitive"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/listsessions"
	"github.com/cyril-fl/tide/v2/core/services/process/revokesession"
	"github.com/cyril-fl/tide/v2/core/services/style"
	"github.com/spf13/cobra"
	"github.com/uptrace/bun"
)

// Sessions prints the sessions and tokens of the account args[0] that did not expire, the newest first, or as JSON
// with --json.
func Sessions(cobra *cobra.Command, args []string) error {
	var asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"json": &asJSON}); err != nil {
		return err
	}
	rows, err := readSessions(cobra.Context(), postgrey.GetDb(), args[0])
	if err != nil {
		return err
	}
	if asJSON {
		plumdebug.Json(rows)
		return nil
	}
	if len(rows) == 0 {
		fmt.Println("No session or token")
		return nil
	}
	fmt.Print(style.Table(sessionCells(rows), -1, 0))
	return nil
}

// readSessions lists the sessions and tokens of the account named.
func readSessions(ctx context.Context, db bun.IDB, name string) ([]listsessions.Row, error) {
	id, _, err := findAccount(ctx, db, name)
	if err != nil {
		return nil, err
	}
	process := listsessions.Process(domain.WithUser(ctx, id), db)
	process.Run()
	return process.GetResult(), errOf(process)
}

// sessionCells are the rows under a header: what the command and the screen show.
func sessionCells(rows []listsessions.Row) [][]string {
	at := func(t time.Time, none string) string {
		if t.IsZero() {
			return none
		}
		return t.Local().Format("2006-01-02 15:04")
	}
	cells := [][]string{{"KIND", "CLIENT", "CREATED", "LAST USED", "EXPIRES"}}
	for _, row := range rows {
		cells = append(cells, []string{row.Kind, row.Client, at(row.CreatedAt, "-"), at(row.LastUsedAt, "never"), at(row.ExpiresAt, "never")})
	}
	return cells
}

func (m *model) sessionKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j", "pgup", "pgdown":
		m.step(&m.sessionCursor, len(m.sessions), key)
	case "esc":
		m.view = viewSheet
	case "enter":
		if m.sessionCursor < len(m.sessions) {
			row := m.sessions[m.sessionCursor]
			return m.ask(fmt.Sprintf("Revoke the %s %q of %s?", row.Kind, row.Client, m.sheet), func() tea.Cmd { return m.revokeOne(m.sheet, row) })
		}
	}
	return nil
}

// revokeOne deletes the session or the token of the row, whose account is name.
func (m *model) revokeOne(name string, row listsessions.Row) tea.Cmd {
	return m.run(func() (string, error) {
		id, _, err := findAccount(m.ctx, m.db, name)
		if err != nil {
			return "", err
		}
		ctx := domain.WithUser(m.ctx, id)
		var revoke plumprimitive.Processable = revokesession.Process(ctx, m.db, row.ID)
		if row.Kind == listsessions.KindToken {
			revoke = deleteapitoken.Process(ctx, m.db, row.ID)
		}
		revoke.Run()
		if revoke.HasErr() {
			return "", revoke.GetErr()
		}
		return fmt.Sprintf("Revoked the %s %q of %s", row.Kind, row.Client, name), nil
	})
}

func (m *model) sessionsView() string {
	line := style.Subtle().Render(fmt.Sprintf("%s · sessions and tokens: %d", m.sheet, len(m.sessions)))
	return m.scrolled(line, scroll{total: len(m.sessions), shown: len(m.sessions), cursor: m.sessionCursor, flex: 1, empty: "No session or token"},
		func(first, last int) [][]string {
			cells := sessionCells(m.sessions[first:last])
			m.fit(cells, 1)
			return cells
		})
}
