package cmdwelcome

import (
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
)

// Logged in, the screen lists the recent notes, their folder and the commands to start with; logged out, only login;
// a server down says so and still shows login.
func TestScreen(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# A title far longer than the forty runes the screen keeps"})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}

	screen := Screen(ctx, apiclient.Read())
	for _, want := range []string{"Recent notes", "A title far longer than the forty runes…", "tide search <text>", "tide --help"} {
		if !strings.Contains(screen, want) {
			t.Errorf("logged in screen lacks %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "Not logged in") || strings.Contains(screen, "login <url>") {
		t.Errorf("logged in screen asks to log in:\n%s", screen)
	}

	screen = Screen(ctx, apiclient.Session{})
	if !strings.Contains(screen, "Not logged in") || !strings.Contains(screen, "tide login <url>") || strings.Contains(screen, "Recent notes") {
		t.Errorf("logged out screen = \n%s", screen)
	}

	screen = Screen(ctx, apiclient.Session{URL: "http://127.0.0.1:1", Token: "x"})
	if !strings.Contains(screen, "connection refused") || !strings.Contains(screen, "tide login <url>") {
		t.Errorf("server down screen = \n%s", screen)
	}
}
