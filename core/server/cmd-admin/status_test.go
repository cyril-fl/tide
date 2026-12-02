package cmdadmin

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/config"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/cyril-fl/tide/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/core/services/process/writeserverstatus"
	"github.com/spf13/cobra"
)

func TestPrintStatus(t *testing.T) {
	now := time.Now()
	status := readserverstatus.Status{
		Server: &domain.ServerStatus{
			Version: "v1.2.3", StartedAt: now.Add(-3 * time.Hour), HeartbeatAt: now.Add(-4 * time.Second),
			APIAddr: "127.0.0.1:8080", WebAddr: "/web",
		},
		Running: true, SiloError: "connection refused",
		Accounts: 2, Notes: 120, Folders: 9, Files: 4, FilesSize: 1536 * 1024, Trash: 5, Sessions: 6, APITokens: 1,
	}

	var out bytes.Buffer
	printStatus(&out, status, now)
	want := `serve: running, v1.2.3, up 3h0m0s, heartbeat 4s ago
api: 127.0.0.1:8080
web: /web
mcp: none
silo: unreachable (connection refused)
accounts: 2
notes: 120
folders: 9
files: 4 (1.5 MB)
trash: 5
sessions: 6
api tokens: 1
`
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}

	status.Running = false
	out.Reset()
	printStatus(&out, status, now)
	if first, _, _ := strings.Cut(out.String(), "\n"); first != "serve: stopped (last heartbeat 4s ago), v1.2.3" || strings.Contains(out.String(), "api:") {
		t.Errorf("stopped serve printed:\n%s", out.String())
	}

	status.Server.StoppedAt = now.Add(-7 * time.Second)
	out.Reset()
	printStatus(&out, status, now)
	if first, _, _ := strings.Cut(out.String(), "\n"); first != "serve: stopped 7s ago, v1.2.3" {
		t.Errorf("cleanly stopped serve printed:\n%s", out.String())
	}

	out.Reset()
	printStatus(&out, readserverstatus.Status{SiloOK: true}, now)
	if first, _, _ := strings.Cut(out.String(), "\n"); first != "serve: never started on this base" || !strings.Contains(out.String(), "silo: reachable") {
		t.Errorf("no serve printed:\n%s", out.String())
	}
}

func TestStatusJSON(t *testing.T) {
	ctx := setup(t)
	db := postgrey.GetDb()
	t.Cleanup(func() { db.NewDelete().Model((*domain.ServerStatus)(nil)).Where("id").Exec(ctx) })
	write := writeserverstatus.Process(ctx, db, domain.ServerStatus{Version: "v9.9.9", StartedAt: time.Now(), APIAddr: "127.0.0.1:8080"})
	write.Run()
	if write.HasErr() {
		t.Fatal(write.GetErr())
	}

	command := &cobra.Command{}
	plumcliutilsargs.Makeflags(command, config.Current.Commands.Server.Status.Flags) // the real flags: catches a rename
	if err := command.ParseFlags([]string{"--json"}); err != nil {
		t.Fatal(err)
	}
	command.SetContext(ctx)
	printed, err := run(t, ctx, func(_ *cobra.Command, args []string) error { return Status(command, args) }, "")
	if err != nil {
		t.Fatal(err)
	}

	var got readserverstatus.Status
	if err := json.Unmarshal([]byte(printed), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, printed)
	}
	if got.Server == nil || got.Server.Version != "v9.9.9" || !got.Running {
		t.Errorf("status = %+v", got)
	}
}
