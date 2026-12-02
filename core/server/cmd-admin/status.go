package cmdadmin

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/cyril-fl/tide/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/core/services/silo"
	"github.com/spf13/cobra"
)

// Status prints what the server is doing: the state serve published, the counts of the base and whether Silo answers.
// An unreachable Silo is printed, not an error; an unreachable base stops the command before this one.
func Status(cobra *cobra.Command, args []string) error {
	var asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"json": &asJSON}); err != nil {
		return err
	}

	process := readserverstatus.Process(cobra.Context(), postgrey.GetDb(), silo.New)
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	if asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(process.GetResult())
	}
	printStatus(os.Stdout, process.GetResult(), time.Now())
	return nil
}

func printStatus(w io.Writer, status readserverstatus.Status, now time.Time) {
	switch server := status.Server; {
	case server == nil:
		fmt.Fprintln(w, "serve: never started on this base")
	case status.Running:
		fmt.Fprintf(w, "serve: running, %s, up %s, heartbeat %s ago\n", server.Version, ago(now, server.StartedAt), ago(now, server.HeartbeatAt))
	case !server.StoppedAt.IsZero():
		fmt.Fprintf(w, "serve: stopped %s ago, %s\n", ago(now, server.StoppedAt), server.Version)
	default:
		fmt.Fprintf(w, "serve: stopped (last heartbeat %s ago), %s\n", ago(now, server.HeartbeatAt), server.Version)
	}
	if server := status.Server; server != nil && status.Running {
		fmt.Fprintf(w, "api: %s\nweb: %s\nmcp: %s\n", server.APIAddr, orNone(server.WebAddr), orNone(server.MCPAddr))
	}
	if status.SiloOK {
		fmt.Fprintln(w, "silo: reachable")
	} else {
		fmt.Fprintf(w, "silo: unreachable (%s)\n", status.SiloError)
	}
	fmt.Fprintf(w, "accounts: %d\nnotes: %d\nfolders: %d\nfiles: %d (%s)\ntrash: %d\nsessions: %d\napi tokens: %d\n",
		status.Accounts, status.Notes, status.Folders, status.Files, size(status.FilesSize), status.Trash, status.Sessions, status.APITokens)
}

func orNone(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

func ago(now, then time.Time) time.Duration {
	return now.Sub(then).Round(time.Second)
}

func size(bytes int64) string {
	value, units := float64(bytes), []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for ; value >= 1024 && i < len(units)-1; i++ {
		value /= 1024
	}
	if i == 0 {
		return fmt.Sprintf("%d B", bytes)
	}
	return fmt.Sprintf("%.1f %s", value, units[i])
}
