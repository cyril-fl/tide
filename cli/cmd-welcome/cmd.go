// Package cmdwelcome is what tide alone shows in a terminal: the account, its last changed notes and the commands to
// start with; tide --help keeps the full list.
package cmdwelcome

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/services/style"
	"github.com/spf13/cobra"
)

// recentCount is how many of the last changed notes the screen lists, titleWidth where a long title is cut.
const (
	recentCount = 5
	titleWidth  = 40
)

// Welcome prints the screen; it never fails, so a server down still shows the commands.
func Welcome(cobra *cobra.Command, args []string) error {
	lipgloss.Print(Screen(cobra.Context(), apiclient.Read()))
	return nil
}

// Screen renders the welcome of session: who and where, the recent notes, then the commands. Without a session it
// shows only login; an unreachable server or an expired session is said on its own line.
func Screen(ctx context.Context, session apiclient.Session) string {
	c := config.Current
	var out strings.Builder
	fmt.Fprintf(&out, "\n  %s  %s\n", style.Title().Foreground(style.ColorAccent()).Render(c.Name), style.Subtle().Render(config.Version()))

	commands := [][]string{{c.Name + " login <url>", c.Commands.CLI.Login.Short}}
	client, err := session.Client()
	if err == nil {
		var name string
		var notes []apiclient.ListrecentRecent
		name, notes, err = load(ctx, client)
		if err == nil {
			fmt.Fprintf(&out, "  %s%s\n", name, style.Muted().Render(" · "+session.URL))
			out.WriteString(section("Recent notes", recentRows(notes)))
			commands = [][]string{
				{c.Name + " search <text>", c.Commands.CLI.Search.Short},
				{c.Name + " add note", c.Commands.CLI.CreateNote.Short},
				{c.Name + " finder", c.Commands.CLI.ShowFinder.Short},
				{c.Name + " recent", c.Commands.CLI.Recent.Short},
			}
		}
	}
	switch {
	case session.URL == "" || session.Token == "":
		fmt.Fprintf(&out, "  %s\n", style.Muted().Render("Not logged in"))
	case err != nil:
		fmt.Fprintf(&out, "  %s\n", style.Error().Render(session.URL+": "+err.Error()))
	}
	commands = append(commands, []string{c.Name + " --help", "See every command"})
	return out.String() + section("Commands", commands) + "\n"
}

// Helpers

// load asks for the account's name and its last changed notes.
func load(ctx context.Context, client *apiclient.ClientWithResponses) (string, []apiclient.ListrecentRecent, error) {
	me, err := client.GetApiMeWithResponse(ctx)
	if err != nil {
		return "", nil, err
	}
	if me.JSON200 == nil {
		return "", nil, apiclient.Fail(me.HTTPResponse, me.Body)
	}
	recent, err := client.GetApiRecentWithResponse(ctx, nil)
	if err != nil {
		return "", nil, err
	}
	if recent.JSON200 == nil {
		return "", nil, apiclient.Fail(recent.HTTPResponse, recent.Body)
	}
	notes := *recent.JSON200
	return me.JSON200.Name, notes[:min(len(notes), recentCount)], nil
}

// recentRows gives each note its title, cut at titleWidth, its folder (the title already ends the path) and its day.
func recentRows(notes []apiclient.ListrecentRecent) [][]string {
	var rows [][]string
	for _, note := range notes {
		title := note.Title
		if title == "" {
			title = "untitled"
		}
		if runes := []rune(title); len(runes) > titleWidth {
			title = string(runes[:titleWidth-1]) + "…"
		}
		day := ""
		if updated, err := time.Parse(time.RFC3339Nano, note.UpdatedAt); err == nil {
			day = updated.Format("2 Jan 2006")
		}
		rows = append(rows, []string{title, path.Dir(note.Path), day})
	}
	return rows
}

// section renders a bold heading and its rows as an indented table, or "No note yet" without rows.
func section(title string, rows [][]string) string {
	body := "    " + style.Empty().Render("No note yet") + "\n"
	if len(rows) > 0 {
		lines := strings.Split(strings.TrimSuffix(style.Compact(rows, -1, 0), "\n"), "\n")
		body = "    " + strings.Join(lines, "\n    ") + "\n"
	}
	return fmt.Sprintf("\n  %s\n%s", style.Title().Render(title), body)
}
