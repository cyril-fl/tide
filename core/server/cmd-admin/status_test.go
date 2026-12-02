package cmdadmin

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/v2/core/services/process/writeserverstatus"
	"github.com/spf13/cobra"
)

func TestPrintStatus(t *testing.T) {
	t.Setenv("POSTGRES_HOST", "")
	now := time.Now()
	status := readserverstatus.Status{
		Server: &domain.ServerStatus{
			Version: "v1.2.3", StartedAt: now.Add(-3 * time.Hour), HeartbeatAt: now.Add(-4 * time.Second),
			APIAddr: "127.0.0.1:8080", WebAddr: "/web", MCPAddr: "127.0.0.1:8081", MCPListen: ":8081", WebOn: true,
		},
		Running:  true,
		API:      readserverstatus.Probe{Tried: true, OK: true, Latency: time.Millisecond},
		MCP:      readserverstatus.Probe{Tried: true, OK: true, Latency: time.Millisecond},
		Web:      readserverstatus.Probe{Tried: true, OK: true, Latency: time.Millisecond},
		Postgres: readserverstatus.Postgres{Latency: 4 * time.Millisecond, Size: 412 << 20},
		Silo:     readserverstatus.Silo{Error: "dial tcp: connection refused"},
		Usage: readserverstatus.Usage{Accounts: 204, Disabled: 3, Online: 5, Active7d: 38, Files: 4, FilesSize: 1536 * 1024,
			TrashSize: 2048, TrashRetentionDays: 30},
	}
	settings := domain.ServerSettings{McpEnabled: true, WebEnabled: true}

	var out bytes.Buffer
	printStatus(&out, status, settings, now)
	want := `  NAME      STATE    VERSION  ADDRESS         PING
Tide
  api       running  v1.2.3   127.0.0.1:8080  1 ms
  mcp       running  v1.2.3   127.0.0.1:8081  1 ms
  web       running  v1.2.3   127.0.0.1:8080  1 ms

Services
  postgres  running  -        -               4 ms
  silo      refused  -        -               -
    Nothing listens there: its container is likely down.

Storage
  WHAT      SIZE    COUNT    NOTE
  database  412 MB  -
  files     1.5 MB  4 files
  trash     2.0 KB  0 items  purged after 30 d

Accounts
  204 accounts · 3 disabled · 5 online · 38 active 7d
`
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}

	status.Running = false
	out.Reset()
	printStatus(&out, status, settings, now)
	if !strings.Contains(out.String(), "  api       stopped") || !strings.Contains(out.String(), "serve is not running.") {
		t.Errorf("stopped serve printed:\n%s", out.String())
	}

	out.Reset()
	printStatus(&out, readserverstatus.Status{Silo: readserverstatus.Silo{OK: true}}, domain.ServerSettings{}, now)
	for _, want := range []string{"  api       never run", "  mcp       off", "  web       off", "  silo      running"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no serve printed, lacks %q:\n%s", want, out.String())
		}
	}
}

func TestStatusJSON(t *testing.T) {
	ctx := setup(t)
	t.Setenv("S3_BUCKET", "tide-test") // the CI's go job has no Silo: the bucket is read from the env all the same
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
