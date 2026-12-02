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
			APIAddr: "127.0.0.1:8080", WebAddr: "/web", MCPAddr: "127.0.0.1:8081",
		},
		Running:  true,
		Postgres: readserverstatus.Postgres{Latency: 4 * time.Millisecond, Size: 412 << 20},
		Silo:     readserverstatus.Silo{Error: "connection refused"},
		Usage: readserverstatus.Usage{Accounts: 204, Disabled: 3, Online: 5, Active7d: 38, Files: 4, FilesSize: 1536 * 1024,
			TrashSize: 2048, TrashRetentionDays: 30},
	}
	settings := domain.ServerSettings{McpEnabled: true}

	var out bytes.Buffer
	printStatus(&out, status, settings, now)
	want := `Tide
  api       running · v1.2.3 · up 3h0m · 127.0.0.1:8080
  mcp       serving on 127.0.0.1:8081
  web       served by serve

Services
  postgres  healthy · 4 ms
  silo      unreachable (connection refused)

Usage
  accounts    204 · 3 disabled
  online now  5 (seen in the last 5 min)
  active 7d   38
  database    412 MB
  files       1.5 MB · 4 files
  trash       2.0 KB (purged after 30 d)
`
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}

	status.Running = false
	out.Reset()
	printStatus(&out, status, settings, now)
	if !strings.Contains(out.String(), "  api       stopped 4s ago\n") || strings.Contains(out.String(), "127.0.0.1:8080") {
		t.Errorf("stopped serve printed:\n%s", out.String())
	}

	status.Server.StoppedAt = now.Add(-7 * time.Second)
	out.Reset()
	printStatus(&out, status, settings, now)
	if !strings.Contains(out.String(), "  api       stopped 7s ago") {
		t.Errorf("cleanly stopped serve printed:\n%s", out.String())
	}

	out.Reset()
	printStatus(&out, readserverstatus.Status{Silo: readserverstatus.Silo{OK: true}}, domain.ServerSettings{}, now)
	for _, want := range []string{"  api       never started", "  mcp       off (setting)", "  silo      healthy"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no serve printed, lacks %q:\n%s", want, out.String())
		}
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
	if got.Server == nil || got.Server.Version != "v9.9.9" || !got.Running || got.Postgres.Version == "" || got.Silo.Bucket == "" {
		t.Errorf("status = %+v", got)
	}
}
