package cmdadmin

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/readserverstatus"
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

// errorWindow is how recent a failure of serve is for the api row to show it.
const errorWindow = 10 * time.Minute

type level int

const (
	levelOK level = iota
	levelOff
	levelBad
)

// service is one row, the same columns for each: its state in a word, its version, its address and the time it took
// to answer. A column it has nothing for is "-".
type service struct {
	name    string
	level   level
	state   string
	version string
	address string
	ping    string
}

// servicesOf says how each part is. With a base that does not answer (baseErr), nothing is known of serve and what it
// serves: those rows are unknown.
func servicesOf(status readserverstatus.Status, settings domain.ServerSettings, baseErr error, now time.Time) []service {
	silo := service{"silo", levelOK, "running", "-", orDash(status.Silo.Endpoint), latency(status.Silo.Latency)}
	if !status.Silo.OK {
		silo.level, silo.state, silo.ping = levelBad, reason(status.Silo.Error), "-"
	}
	postgres := service{"postgres", levelOK, "running", majorMinor(status.Postgres.Version), postgresAddr(), latency(status.Postgres.Latency)}
	if baseErr != nil {
		unknown := func(name string) service { return service{name, levelOff, "unknown", "-", "-", "-"} }
		postgres.level, postgres.state, postgres.version, postgres.ping = levelBad, reason(baseErr.Error()), "-", "-"
		return []service{unknown("api"), unknown("mcp"), unknown("web"), postgres, silo}
	}
	return []service{apiService(status, now), mcpService(status, settings), webService(status, settings), postgres, silo}
}

func apiService(status readserverstatus.Status, now time.Time) service {
	server := status.Server
	if server == nil {
		return service{"api", levelBad, "never run", "-", "-", "-"}
	}
	row := service{"api", levelBad, "stopped", server.Version, orDash(server.APIAddr), "-"}
	switch errors := recentErrors(server, now); {
	case !status.Running:
	case !status.API.OK:
		row.state = reason(status.API.Error)
	case errors > 0:
		row.state, row.ping = fmt.Sprintf("%d errors", errors), latency(status.API.Latency)
	default:
		row.level, row.state, row.ping = levelOK, "running", latency(status.API.Latency)
	}
	return row
}

// mcpService compares the setting with what serve really does.
func mcpService(status readserverstatus.Status, settings domain.ServerSettings) service {
	server := status.Server
	row := service{"mcp", levelOff, "stopped", "-", "-", "-"}
	if server != nil {
		row.version, row.address = server.Version, orDash(server.MCPAddr)
	}
	switch {
	case !settings.McpEnabled:
		row.state = "off"
	case server == nil || !status.Running:
	case server.MCPListen == "":
		row.level, row.state = levelBad, "not serving"
	case !status.MCP.OK:
		row.level, row.state = levelBad, reason(status.MCP.Error)
	default:
		row.level, row.state, row.ping = levelOK, "running", latency(status.MCP.Latency)
	}
	return row
}

func webService(status readserverstatus.Status, settings domain.ServerSettings) service {
	server := status.Server
	row := service{"web", levelOff, "stopped", "-", "-", "-"}
	if server != nil {
		row.version, row.address = server.Version, orDash(server.APIAddr)
	}
	switch {
	case !settings.WebEnabled:
		row.state = "off"
	case server == nil || !status.Running:
	case server.WebAddr == "":
		row.state = "no folder"
	case !server.WebOn:
		row.level, row.state = levelBad, "not serving"
	case !status.Web.OK:
		row.level, row.state = levelBad, reason(status.Web.Error)
	default:
		row.level, row.state, row.ping = levelOK, "running", latency(status.Web.Latency)
	}
	return row
}

// recentErrors is how many failures serve met within errorWindow.
func recentErrors(server *domain.ServerStatus, now time.Time) int {
	n := 0
	for _, failure := range server.Errors {
		if now.Sub(failure.At) < errorWindow {
			n++
		}
	}
	return n
}

// reason is the word for an error of a connection, for the state column.
func reason(err string) string {
	lower := strings.ToLower(err)
	for _, known := range []struct{ word, in string }{
		{"refused", "connection refused"},
		{"timeout", "deadline exceeded"},
		{"timeout", "timeout"},
		{"no host", "no such host"},
		{"auth failed", "password authentication"},
		{"auth failed", "access denied"},
		{"auth failed", "invalidaccesskeyid"},
		{"auth failed", "signaturedoesnotmatch"},
		{"no bucket", "bucket"},
		{"not found", "not found"},
	} {
		if strings.Contains(lower, known.in) {
			return known.word
		}
	}
	if err == "" {
		return "no answer"
	}
	return "error"
}

// why says in a sentence what a state of the state column means, empty when it says enough.
func why(state string) string {
	return map[string]string{
		"refused":     "Nothing listens there: its container is likely down.",
		"timeout":     "It did not answer in time: overloaded, or the network is cut.",
		"no host":     "Its name does not resolve: the container is not on the network.",
		"auth failed": "It refuses the credentials: the .env and the service disagree.",
		"no bucket":   "The bucket S3_BUCKET is missing: serve creates it when it starts.",
		"not found":   "It answers, but not with the page: check the --web folder.",
		"no answer":   "It did not answer.",
		"error":       "It answered with an error: see below.",
		"no folder":   "serve runs without --web: it has no web app to serve (in dev, Nuxt serves it on its own port).",
		"not serving": "serve has the setting on but does not serve it: see the api's errors.",
		"stopped":     "serve is not running.",
		"never run":   "No serve has ever run on this base.",
	}[state]
}

// hostService is the compose service to restart on the host when a row is red and the screen cannot help.
func hostService(svc int) string {
	return map[int]string{svcAPI: "notes", svcWeb: "notes", svcPostgres: "postgres", svcSilo: "silo"}[svc]
}

func postgresAddr() string {
	host, port := strings.TrimSpace(os.Getenv("POSTGRES_HOST")), strings.TrimSpace(os.Getenv("PORT"))
	if host == "" {
		return "-"
	}
	if port == "" {
		return host
	}
	return host + ":" + port
}

// majorMinor keeps "18.1" of "18.1 (Debian 18.1-1.pgdg13+2)".
func majorMinor(version string) string {
	if fields := strings.Fields(version); len(fields) > 0 {
		return fields[0]
	}
	return "-"
}

func orDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

// storageRow is a line of the Storage tab: what, its size, how many, and sometimes a note.
type storageRow struct{ name, size, count, note string }

func storageRows(status readserverstatus.Status) []storageRow {
	usage := status.Usage
	orphans := ""
	if usage.Orphans > 0 {
		orphans = thousands(usage.Orphans) + " not cited"
	}
	trash := "kept for ever"
	if usage.TrashRetentionDays > 0 {
		trash = fmt.Sprintf("purged after %d d", usage.TrashRetentionDays)
	}
	return []storageRow{
		{"database", size(status.Postgres.Size), "-", ""},
		{"files", size(usage.FilesSize), plural(usage.Files, "file"), orphans},
		{"trash", size(usage.TrashSize), plural(usage.Trash, "item"), trash},
	}
}

// storageCells are the rows of the storage table, its header first.
func storageCells(status readserverstatus.Status) [][]string {
	cells := [][]string{{"WHAT", "SIZE", "COUNT", "NOTE"}}
	for _, row := range storageRows(status) {
		cells = append(cells, []string{row.name, row.size, row.count, row.note})
	}
	return cells
}

// accountsLine is the figures of the accounts: how many, disabled, online now and active in 7 days.
func accountsLine(accounts, disabled, online, active int64) string {
	line := plural(accounts, "account")
	if disabled > 0 {
		line += fmt.Sprintf(" · %d disabled", disabled)
	}
	return line + fmt.Sprintf(" · %d online · %d active 7d", online, active)
}

func plural(n int64, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return thousands(n) + " " + word + "s"
}
