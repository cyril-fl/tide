// Package huhform gives every CLI form the same keys and SCNe-like help line.
package huhform

import (
	"io"
	"os"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	plumtypes "github.com/cyril-fl/plum/types"
	"github.com/cyril-fl/tide/v2/core/services/style"
	"golang.org/x/term"
)

// Input stands for the terminal in tests: the keys typed, as bytes ("name\rpassword\r"). Nil, bubbletea reads
// the terminal, /dev/tty when stdin is piped.
var Input io.Reader

// New builds a one-group form with the shared key map and theme, as tall as the terminal.
// The help line always shows so the form keeps its height when an error replaces it; withCancel draws it.
func New(fields ...huh.Field) *huh.Form {
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		return build(fields)
	}
	return fit(fields, width, height)
}

// fit grows the last text field to fill the height, or pads the form when there is none.
// A group sizes itself when built, hence the probe form to measure the other fields.
func fit(fields []huh.Field, width, height int) *huh.Form {
	text := lastText(fields)
	if text != nil {
		text.Lines(1)
	}

	probe := build(fields).WithWidth(width)
	probe.Init()
	extra := height - lipgloss.Height(probe.View())
	if extra <= 0 {
		return build(fields)
	}
	if text != nil {
		text.Lines(extra) // not 1+extra: measured, the 1-line probe already counts one extra row
		return build(fields)
	}
	// WithHeight sizes the group, withCancel's blank line and help line come on top of it.
	return build(fields).WithHeight(height - 2)
}

func build(fields []huh.Field) *huh.Form {
	keys := keyMap()
	form := huh.NewForm(huh.NewGroup(fields...)).WithKeyMap(keys).WithTheme(huh.ThemeFunc(theme)).WithShowHelp(false)
	form = form.WithLayout(cancelLayout{huh.LayoutDefault, keys})
	// The form is as tall as the terminal: inline, coming back from the editor (^E) redraws it under the old one.
	form = form.WithViewHook(func(v tea.View) tea.View { v.AltScreen = true; return v })
	if Input != nil {
		form = form.WithInput(Input).WithOutput(io.Discard)
	}
	return form
}

// cancelLayout renders the form after every key: huh's view hook runs before the content is set, it cannot add to it.
type cancelLayout struct {
	huh.Layout
	keys *huh.KeyMap
}

func (l cancelLayout) View(form *huh.Form) string {
	return withCancel(form, l.keys, l.Layout.View(form))
}

// withCancel makes esc leave the form unless the field uses it (a list closing its filter), and draws the help
// line when no error replaces it, cancel included: huh lists only the field's keys, in its own order.
func withCancel(form *huh.Form, keys *huh.KeyMap, view string) string {
	keys.Quit = cancel(escTaken(form.KeyBinds()))
	if len(form.Errors()) > 0 {
		return view
	}
	return view + "\n\n" + form.Help().ShortHelpView(ordered(append(form.KeyBinds(), keys.Quit)))
}

// ordered puts the keys shared with the screens first, like their footer: back, editor, then submit or next.
func ordered(binds []key.Binding) []key.Binding {
	rank := func(bind key.Binding) int {
		switch bind.Help().Desc {
		case "Back":
			return 0
		case "Editor":
			return 1
		case "Submit", "Save", "Next":
			return 2
		}
		return 3
	}
	slices.SortStableFunc(binds, func(a, b key.Binding) int { return rank(a) - rank(b) })
	return binds
}

// escTaken tells whether one of the field's keys is esc.
func escTaken(binds []key.Binding) bool {
	for _, bind := range binds {
		if bind.Enabled() && slices.Contains(bind.Keys(), string(plumtypes.KEY_ESC)) {
			return true
		}
	}
	return false
}

// cancel is the key leaving the form without saving: esc, or ctrl+c alone when the field takes esc.
func cancel(escTaken bool) key.Binding {
	if escTaken {
		return shortcut("Back", plumtypes.SHORT_CTRL_C)
	}
	return shortcut("Back", plumtypes.KEY_ESC, plumtypes.SHORT_CTRL_C)
}

func lastText(fields []huh.Field) *huh.Text {
	for i := len(fields) - 1; i >= 0; i-- {
		if text, ok := fields[i].(*huh.Text); ok {
			return text
		}
	}
	return nil
}

// keyMap makes the content field behave like an editor: enter adds a line, ctrl+s saves, as everywhere.
// ctrl+enter and tab still move on (ctrl+enter is lost by terminals that cannot tell it from enter). withCancel sets the quit key.
func keyMap() *huh.KeyMap {
	keys := huh.NewDefaultKeyMap()
	keys.Input.Prev = shortcut("Previous", plumtypes.KEY_SHIFT_TAB)
	keys.Input.Next = shortcut("Next", plumtypes.KEY_ENTER, plumtypes.KEY_TAB)
	keys.Input.Submit = shortcut("Submit", plumtypes.KEY_ENTER)
	keys.Text.Prev = shortcut("Previous", plumtypes.KEY_SHIFT_TAB)
	keys.Text.NewLine = shortcut("New line", plumtypes.KEY_ENTER)
	keys.Text.Editor = shortcut("Editor", plumtypes.SHORT_CTRL_E)
	keys.Text.Next = shortcut("Next", plumtypes.CMD_CTRL_S, plumtypes.CMD_CTRL_ENTER, plumtypes.KEY_TAB)
	keys.Text.Submit = shortcut("Save", plumtypes.CMD_CTRL_S, plumtypes.CMD_CTRL_ENTER, plumtypes.KEY_TAB)
	return keys
}

// shortcut binds the keys and shows the first one as a glyph in the help line ("^↳ Submit").
func shortcut(label string, keys ...plumtypes.Key) key.Binding {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = string(k)
	}
	return key.NewBinding(key.WithKeys(names...), key.WithHelp(keys[0].Symbol(), label))
}

// theme renders the help line like the SCNe footer: bold key, muted label, " · " between.
func theme(isDark bool) *huh.Styles {
	t := huh.ThemeCharm(isDark)
	t.Help.ShortKey = style.Key()
	t.Help.ShortDesc = style.Muted()
	t.Help.ShortSeparator = style.Subtle().Transform(func(string) string { return " · " })
	t.Focused.Title = t.Focused.Title.Foreground(style.ColorAccent())
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(style.ColorAccent())
	t.Focused.Base = t.Focused.Base.BorderForeground(style.ColorAccent())
	return t
}
