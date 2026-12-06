package style

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTableAlignsColumnsOnceUncolored(t *testing.T) {
	rows := [][]string{{"note", "Idées", "a"}, {"folder", "Go", "b"}}

	if got, want := ansi.Strip(Table(rows, 1, 1)), "  note    Idées  a\n› folder  Go     b\n"; got != want {
		t.Fatalf("Table() =\n%q\nwant\n%q", got, want)
	}
	if got, want := ansi.Strip(Table(rows, -1, 1)), "note    Idées  a\nfolder  Go     b\n"; got != want {
		t.Fatalf("Table(-1) =\n%q\nwant\n%q", got, want)
	}
}

func TestTableFillsTheWidthWithItsMainColumn(t *testing.T) {
	rows := [][]string{{"note", "Idées", "a"}, {"folder", "Go", "b"}}

	got := ansi.Strip(table(rows, -1, 1, 20))
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if w := ansi.StringWidth(line); w != 20 {
			t.Fatalf("line %q is %d wide, want 20 in\n%s", line, w, got)
		}
	}
}
