package cmdtrash

import (
	"context"
	"fmt"
	"math"
	"time"

	"charm.land/huh/v2"
	plumtypes "github.com/cyril-fl/plum/types"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/cyril-fl/tide/v2/core/services/navigator"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/services/screen"
	"github.com/spf13/cobra"
)

// Trash lists what was removed, each removal once with how many items went with it, and when it is purged, through
// GET /api/trash and the retention of GET /api/me.
func Trash(cobra *cobra.Command, args []string) error {
	var asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"json": &asJSON}); err != nil {
		return err
	}
	limit, err := cobra.Flags().GetInt("limit")
	if err != nil {
		return err
	}
	offset, err := cobra.Flags().GetInt("offset")
	if err != nil {
		return err
	}
	if limit < 0 || offset < 0 {
		return fmt.Errorf("--limit and --offset are 0 or more, got %d and %d", limit, offset)
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	ctx := cobra.Context()
	list := func() ([]apiclient.ListtrashTrashed, int, error) {
		return apiclient.Paged[[]apiclient.ListtrashTrashed](client.GetApiTrash(ctx, &apiclient.GetApiTrashParams{Limit: &limit, Offset: &offset}))
	}
	if asJSON {
		trash, _, err := list()
		if err == nil {
			screen.PrintJSON(trash)
		}
		return err
	}

	// Read again after each restore or delete, which reopens the screen.
	load := func(navigator.Target) (navigator.Page, error) {
		trash, total, err := list()
		if err != nil {
			return navigator.Page{}, err
		}
		me, err := client.GetApiMeWithResponse(ctx)
		if err != nil {
			return navigator.Page{}, err
		}
		if me.JSON200 == nil {
			return navigator.Page{}, apiclient.Fail(me.HTTPResponse, me.Body)
		}
		return page(trash, total, me.JSON200.TrashRetentionDays, time.Now())
	}
	shortcuts := []navigator.Shortcut{{Key: plumtypes.KEY_ENTER, Label: "Restore", Action: actionRestore}, {Key: plumtypes.SHORT_CTRL_D, Label: "Delete", Action: actionDelete}}
	return navigator.Run(load, navigator.Target{}, navigator.Options{Shortcuts: shortcuts}, func(action navigator.Action, row navigator.Target) error {
		if action == actionRestore {
			return restore(ctx, client, row.Key)
		}
		return deleteOne(cobra, client, row.Key)
	})
}

// The screen's own keys: ↳ restores the removal, ^D deletes it for good once confirmed.
const (
	actionRestore = navigator.ActionCaller + iota
	actionDelete
)

func restore(ctx context.Context, client *apiclient.ClientWithResponses, id string) error {
	response, err := client.PostApiRestoreWithResponse(ctx, apiclient.RestoreBody{Ids: []string{id}})
	if err != nil {
		return err
	}
	if response.JSON200 == nil {
		return apiclient.Fail(response.HTTPResponse, response.Body)
	}
	return nil
}

func deleteOne(cobra *cobra.Command, client *apiclient.ClientWithResponses, id string) error {
	confirmed := false
	if err := huhform.New(huh.NewConfirm().Title("Delete this removal for good?").Value(&confirmed)).Run(); err != nil || !confirmed {
		return err
	}
	return remove(cobra, client, []string{id})
}

// page is the trash as the screen shows it, the title first like the other screens; a pipe gets it once.
func page(trash []apiclient.ListtrashTrashed, total, retention int, now time.Time) (navigator.Page, error) {
	p := navigator.Page{Title: "Trash", Path: config.Current.Name + " restore <uuid> brings an item back", Info: info(len(trash), total, retention), Empty: "The trash is empty"}
	for _, item := range trash {
		deletedAt, err := time.Parse(time.RFC3339Nano, item.DeletedAt)
		if err != nil {
			return navigator.Page{}, err
		}
		title := item.Title
		if title == "" {
			title = "untitled"
		}
		if item.Inside > 0 {
			title += fmt.Sprintf(" (+%d inside)", item.Inside)
		}
		cells := []string{title, string(item.Kind), "removed " + deletedAt.Format("2 Jan 2006"), purge(deletedAt, retention, now), item.Id}
		p.Rows = append(p.Rows, navigator.Row{Cells: cells, Target: navigator.Target{Kind: string(item.Kind), Key: item.Id}})
	}
	return p, nil
}

func info(removals, total, retention int) string {
	count := fmt.Sprintf("%d removals", removals)
	if removals == 1 {
		count = "1 removal"
	}
	if total > removals {
		count = fmt.Sprintf("%d of %d removals (--limit, --offset)", removals, total)
	}
	if retention <= 0 {
		return count + " · never purged"
	}
	return fmt.Sprintf("%s · purged after %d days", count, retention)
}

// purge says when purgeitems (run at every start) deletes the item for good.
func purge(deletedAt time.Time, retention int, now time.Time) string {
	if retention <= 0 {
		return "kept"
	}
	// At most retention: the server writing deleted_at with a clock ahead of the CLI's would round it up to one more.
	days := min(int(math.Ceil(deletedAt.AddDate(0, 0, retention).Sub(now).Hours()/24)), retention)
	switch {
	case days <= 0:
		return "purged at next start"
	case days == 1:
		return "purged in 1 day"
	default:
		return fmt.Sprintf("purged in %d days", days)
	}
}
