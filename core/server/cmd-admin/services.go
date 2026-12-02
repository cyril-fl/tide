package cmdadmin

import (
	"fmt"
	"time"

	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/process/readserverstatus"
)

// The services of the Status tab, in the order of its rows: what tide-server runs (api, mcp, web), then the third
// parties it relies on (postgres, silo).
const (
	svcAPI = iota
	svcMCP
	svcWeb
	svcPostgres
	svcSilo
	serviceRows
)

// tideServices is how many of the rows belong to the first group, Tide; the rest are Services.
const tideServices = svcPostgres

type level int

const (
	levelOK level = iota
	levelOff
	levelBad
)

// service is one row: how it is, in a word and its details.
type service struct {
	name  string
	level level
	text  string // what follows the name: the state, then " · " and its details
	// since: the screen adds how long it has been failing (a problem the row's own text does not date).
	since bool
}

// servicesOf says how each part is. With a base that does not answer (baseErr), nothing is known of serve and what it
// serves: those rows are unknown.
func servicesOf(status readserverstatus.Status, settings domain.ServerSettings, baseErr error, now time.Time) []service {
	postgres := service{"postgres", levelOK, "healthy · " + latency(status.Postgres.Latency), false}
	silo := service{"silo", levelOK, "healthy · " + latency(status.Silo.Latency), false}
	if !status.Silo.OK {
		silo = service{"silo", levelBad, "unreachable", true}
	}
	if baseErr != nil {
		unknown := func(name string) service { return service{name, levelOff, "unknown", false} }
		return []service{unknown("api"), unknown("mcp"), unknown("web"), {"postgres", levelBad, "unreachable", true}, silo}
	}
	return []service{apiService(status, now), mcpService(status, settings), webService(status), postgres, silo}
}

func apiService(status readserverstatus.Status, now time.Time) service {
	switch server := status.Server; {
	case server == nil:
		return service{"api", levelBad, "never started", false}
	case status.Running:
		return service{"api", levelOK, fmt.Sprintf("running · %s · up %s", server.Version, short(now.Sub(server.StartedAt))), false}
	case !server.StoppedAt.IsZero():
		return service{"api", levelBad, "stopped " + short(now.Sub(server.StoppedAt)) + " ago", false}
	default:
		return service{"api", levelBad, "stopped " + short(now.Sub(server.HeartbeatAt)) + " ago", false}
	}
}

// mcpService compares the setting with what serve really does.
func mcpService(status readserverstatus.Status, settings domain.ServerSettings) service {
	addr := ""
	if status.Server != nil && status.Running {
		addr = status.Server.MCPAddr
	}
	switch {
	case addr != "":
		return service{"mcp", levelOK, "serving on " + addr, false}
	case !settings.McpEnabled:
		return service{"mcp", levelOff, "off (setting)", false}
	case status.Running:
		return service{"mcp", levelBad, "enabled but not serving", true}
	}
	return service{"mcp", levelOff, "serve stopped", false}
}

func webService(status readserverstatus.Status) service {
	switch server := status.Server; {
	case server == nil || !status.Running:
		return service{"web", levelOff, "serve stopped", false}
	case server.WebAddr != "":
		return service{"web", levelOK, "served by serve", false}
	}
	return service{"web", levelOff, "not served", false}
}

// usageRow is a line of the Usage block: a figure with, sometimes, a note on it.
type usageRow struct{ name, value, note string }

func usageRows(status readserverstatus.Status) []usageRow {
	usage := status.Usage
	accounts := thousands(usage.Accounts)
	if usage.Disabled > 0 {
		accounts += fmt.Sprintf(" · %d disabled", usage.Disabled)
	}
	files := thousands(usage.Files) + " files"
	if usage.Files == 1 {
		files = "1 file"
	}
	trash := "(kept for ever)"
	if usage.TrashRetentionDays > 0 {
		trash = fmt.Sprintf("(purged after %d d)", usage.TrashRetentionDays)
	}
	return []usageRow{
		{"accounts", accounts, ""},
		{"online now", thousands(usage.Online), fmt.Sprintf("(seen in the last %d min)", int(readserverstatus.OnlineWindow.Minutes()))},
		{"active 7d", thousands(usage.Active7d), ""},
		{"database", size(status.Postgres.Size), ""},
		{"files", size(usage.FilesSize) + " · " + files, ""},
		{"trash", size(usage.TrashSize), trash},
	}
}
