// Package usage sets the help layout of the CLI roots: cobra's default usage,
// with the example lines indented under their heading instead of flush left,
// and the headings and command names styled in a terminal.
package usage

import (
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/cyril-fl/tide/v2/core/services/style"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// Apply makes root's usage template indent its examples; every subcommand inherits it.
func Apply(root *cobra.Command) {
	cobra.AddTemplateFunc("indent", func(n int, s string) string {
		pad := strings.Repeat(" ", n)
		lines := strings.Split(s, "\n")
		for i, line := range lines {
			if line != "" {
				lines[i] = pad + line
			}
		}
		return strings.Join(lines, "\n")
	})
	styled := term.IsTerminal(int(os.Stdout.Fd())) && os.Getenv("NO_COLOR") == ""
	cobra.AddTemplateFunc("heading", paint(styled, style.Title().Foreground(style.ColorAccent())))
	cobra.AddTemplateFunc("name", paint(styled, style.Title()))
	root.SetUsageTemplate(usageTemplate)
}

// paint renders with s in a terminal, and leaves the text plain for a pipe or a file.
func paint(styled bool, s lipgloss.Style) func(string) string {
	if !styled {
		return func(text string) string { return text }
	}
	return func(text string) string { return s.Render(text) }
}

// usageTemplate is cobra v1.10's defaultUsageTemplate with the examples indented and the headings styled;
// keep it in step when cobra's default changes (command.go).
const usageTemplate = `{{heading "Usage:"}}{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

{{heading "Aliases:"}}
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

{{heading "Examples:"}}
{{.Example | indent 2}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

{{heading "Available Commands:"}}{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding | name}} {{.Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{heading .Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding | name}} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

{{heading "Additional Commands:"}}{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding | name}} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

{{heading "Flags:"}}
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

{{heading "Global Flags:"}}
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasHelpSubCommands}}

{{heading "Additional help topics:"}}{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{rpad .CommandPath .CommandPathPadding}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableSubCommands}}

Use "{{.CommandPath}} [command] --help" for more information about a command.{{end}}
`
