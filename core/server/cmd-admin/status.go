package cmdadmin

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/spf13/cobra"
)

// Status prints what the server is doing, in the groups of the admin's tabs: Tide (api, mcp, web) and Services
// (postgres, silo), then Storage and Accounts. An unreachable Silo is printed, not an error; an unreachable base stops the command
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
	services := servicesOf(status, settings, nil, now)
	cells := [][]string{{"NAME", "STATE", "VERSION", "ADDRESS", "PING"}}
	for _, service := range services {
		cells = append(cells, []string{service.name, service.state, service.version, service.address, service.ping})
	}
	columns := lineUp(cells, 0)
	fmt.Fprintln(w, "  "+strings.Join(columns(cells[0]), ""))
	for i, service := range services {
		switch i {
		case 0:
			fmt.Fprintln(w, "Tide")
		case tideServices:
			fmt.Fprintln(w, "\nServices")
		}
		fmt.Fprintln(w, "  "+strings.Join(columns(cells[i+1]), ""))
		if text := why(service.state); service.level != levelOK && text != "" {
			fmt.Fprintln(w, "    "+text)
		}
	}
	fmt.Fprintln(w, "\nStorage")
	cells = storageCells(status)
	columns = lineUp(cells, 0)
	for _, row := range cells {
		fmt.Fprintln(w, strings.TrimRight("  "+strings.Join(columns(row), ""), " "))
	}
	usage := status.Usage
	fmt.Fprintln(w, "\nAccounts\n  "+accountsLine(usage.Accounts, usage.Disabled, usage.Online, usage.Active7d))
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
