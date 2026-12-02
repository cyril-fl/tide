package cmdadmin

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/cyril-fl/tide/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/core/services/silo"
	"github.com/spf13/cobra"
)

// Status prints what the server is doing, in the groups of the admin's Status tab: Tide (api, mcp, web), Services
// (postgres, silo) and Usage. An unreachable Silo is printed, not an error; an unreachable base stops the command
// before this one.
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
	settings := readserversettings.Process(cobra.Context(), postgrey.GetDb(), nil)
	settings.Run()
	if settings.HasErr() {
		return settings.GetErr()
	}
	printStatus(os.Stdout, process.GetResult(), settings.GetResult(), time.Now())
	return nil
}

func printStatus(w io.Writer, status readserverstatus.Status, settings domain.ServerSettings, now time.Time) {
	for i, service := range servicesOf(status, settings, nil, now) {
		switch i {
		case 0:
			fmt.Fprintln(w, "Tide")
		case tideServices:
			fmt.Fprintln(w, "\nServices")
		}
		text := service.text
		switch {
		case i == svcAPI && status.Running && status.Server.APIAddr != "":
			text += " · " + status.Server.APIAddr
		case i == svcSilo && status.Silo.Error != "":
			text += " (" + status.Silo.Error + ")"
		}
		fmt.Fprintf(w, "  %-9s %s\n", service.name, text)
	}
	fmt.Fprintln(w, "\nUsage")
	for _, row := range usageRows(status) {
		fmt.Fprintf(w, "  %-11s %s\n", row.name, strings.TrimSpace(row.value+" "+row.note))
	}
}

func orNone(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

func size(bytes int64) string {
	value, units := float64(bytes), []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for ; value >= 1024 && i < len(units)-1; i++ {
		value /= 1024
	}
	switch {
	case i == 0:
		return fmt.Sprintf("%d B", bytes)
	case value >= 100:
		return fmt.Sprintf("%.0f %s", value, units[i])
	}
	return fmt.Sprintf("%.1f %s", value, units[i])
}
