// Package api is the HTTP API: one folder per route, each calling the same processes as the CLI.
package api

import (
	"net/http"

	apicreatediff "github.com/cyril-fl/tide/v2/core/api/create-diff"
	apicreatefile "github.com/cyril-fl/tide/v2/core/api/create-file"
	apicreatefolder "github.com/cyril-fl/tide/v2/core/api/create-folder"
	apicreatemerge "github.com/cyril-fl/tide/v2/core/api/create-merge"
	apicreatenote "github.com/cyril-fl/tide/v2/core/api/create-note"
	apicreatetag "github.com/cyril-fl/tide/v2/core/api/create-tag"
	apideletefolder "github.com/cyril-fl/tide/v2/core/api/delete-folder"
	apideleteitems "github.com/cyril-fl/tide/v2/core/api/delete-items"
	apideletenote "github.com/cyril-fl/tide/v2/core/api/delete-note"
	apideletetag "github.com/cyril-fl/tide/v2/core/api/delete-tag"
	apideletetrash "github.com/cyril-fl/tide/v2/core/api/delete-trash"
	apidevice "github.com/cyril-fl/tide/v2/core/api/device"
	apieditfolder "github.com/cyril-fl/tide/v2/core/api/edit-folder"
	apieditnote "github.com/cyril-fl/tide/v2/core/api/edit-note"
	apieditnotetext "github.com/cyril-fl/tide/v2/core/api/edit-note-text"
	apiedittag "github.com/cyril-fl/tide/v2/core/api/edit-tag"
	apiexport "github.com/cyril-fl/tide/v2/core/api/export"
	apiforknote "github.com/cyril-fl/tide/v2/core/api/fork-note"
	apiimport "github.com/cyril-fl/tide/v2/core/api/import"
	apilogin "github.com/cyril-fl/tide/v2/core/api/login"
	apimove "github.com/cyril-fl/tide/v2/core/api/move"
	apireadbrokenlinks "github.com/cyril-fl/tide/v2/core/api/read-broken-links"
	apireadduplicates "github.com/cyril-fl/tide/v2/core/api/read-duplicates"
	apireadfile "github.com/cyril-fl/tide/v2/core/api/read-file"
	apireadfiles "github.com/cyril-fl/tide/v2/core/api/read-files"
	apireadfinder "github.com/cyril-fl/tide/v2/core/api/read-finder"
	apireadfolder "github.com/cyril-fl/tide/v2/core/api/read-folder"
	apireadgraph "github.com/cyril-fl/tide/v2/core/api/read-graph"
	apireadnote "github.com/cyril-fl/tide/v2/core/api/read-note"
	apireadnotetags "github.com/cyril-fl/tide/v2/core/api/read-note-tags"
	apireadnotes "github.com/cyril-fl/tide/v2/core/api/read-notes"
	apireadpath "github.com/cyril-fl/tide/v2/core/api/read-path"
	apireadpinned "github.com/cyril-fl/tide/v2/core/api/read-pinned"
	apireadplans "github.com/cyril-fl/tide/v2/core/api/read-plans"
	apireadrecent "github.com/cyril-fl/tide/v2/core/api/read-recent"
	apireadsearch "github.com/cyril-fl/tide/v2/core/api/read-search"
	apireadtag "github.com/cyril-fl/tide/v2/core/api/read-tag"
	apireadtrash "github.com/cyril-fl/tide/v2/core/api/read-trash"
	apireadversions "github.com/cyril-fl/tide/v2/core/api/read-versions"
	apireplacenotes "github.com/cyril-fl/tide/v2/core/api/replace-notes"
	apirestore "github.com/cyril-fl/tide/v2/core/api/restore"
	apisearch "github.com/cyril-fl/tide/v2/core/api/search"
	"github.com/cyril-fl/tide/v2/core/api/services/auth"
	"github.com/cyril-fl/tide/v2/core/api/services/compress"
	"github.com/cyril-fl/tide/v2/core/api/services/events"
	"github.com/cyril-fl/tide/v2/core/api/services/guard"
	"github.com/cyril-fl/tide/v2/core/api/services/plan"
	apitagnotes "github.com/cyril-fl/tide/v2/core/api/tag-notes"
	apitokens "github.com/cyril-fl/tide/v2/core/api/tokens"
	apiusers "github.com/cyril-fl/tide/v2/core/api/users"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/uptrace/bun"
)

// @title    Tide API
// @version  1.0

// New gives the API, reachable by web pages from origin only (none when empty), and by logged-in accounts only.
// The images of the notes are in store. How accounts are created is read from the server's settings at each request.
func New(db bun.IDB, store silo.Store, origin string) http.Handler {
	mux := http.NewServeMux()
	accountRoutes(mux, db, store, origin)
	userRoutes(mux, db, store)
	noteRoutes(mux, db)
	folderRoutes(mux, db)
	itemRoutes(mux, db)
	tagRoutes(mux, db)
	findRoutes(mux, db)
	trashRoutes(mux, db)
	transferRoutes(mux, db, store)
	fileRoutes(mux, db, store)

	return guard.New(origin, auth.New(db, events.New(compress.New(mux))))
}

// accountRoutes are the session, the account and its devices.
func accountRoutes(mux *http.ServeMux, db bun.IDB, store silo.Store, origin string) {
	mux.Handle("POST /api/login", apilogin.Handler(db))
	mux.Handle("POST /api/logout", apilogin.Logout(db))
	mux.Handle("GET /api/me", apilogin.Me(db))
	mux.Handle("PATCH /api/me", apilogin.EditMe(db))
	mux.Handle("DELETE /api/me", apilogin.DeleteMe(db, store))
	mux.Handle("GET /api/me/stats", apilogin.Stats(db))
	mux.Handle("GET /api/me/export", apilogin.Export(db))
	mux.Handle("GET /api/plans", apireadplans.Handler())
	mux.Handle("DELETE /api/me/data", apilogin.DeleteData(db))
	mux.Handle("PATCH /api/me/password", apilogin.EditPassword(db))
	mux.Handle("GET /api/me/tokens", apitokens.List(db))
	mux.Handle("POST /api/me/tokens", apitokens.Add(db))
	mux.Handle("DELETE /api/me/tokens/{id}", apitokens.Revoke(db))
	mux.Handle("POST /api/device/code", apidevice.Code(db, origin))
	mux.Handle("POST /api/device/token", apidevice.Token(db))
	mux.Handle("POST /api/device/approve", apidevice.Approve(db))
}

// userRoutes are the accounts' creation and their administration.
func userRoutes(mux *http.ServeMux, db bun.IDB, store silo.Store) {
	mux.Handle("GET /api/add-user", apiusers.Modes(db))
	mux.Handle("POST /api/signup", apiusers.Signup(db))
	mux.Handle("GET /api/users", apiusers.List(db))
	mux.Handle("DELETE /api/users/{id}", apiusers.Delete(db, store))
	mux.Handle("POST /api/users/{id}/password", apiusers.ResetPassword(db))
	mux.Handle("GET /api/invites", apiusers.Invites(db))
	mux.Handle("POST /api/invites", apiusers.Invite(db))
	mux.Handle("DELETE /api/invites/{id}", apiusers.Revoke(db))
	mux.Handle("GET /api/version", apiusers.VersionHandler(db))
}

// noteRoutes are the notes, their versions and their forks.
func noteRoutes(mux *http.ServeMux, db bun.IDB) {
	mux.Handle("GET /api/notes", apireadgraph.List(db))
	mux.Handle("POST /api/notes", apicreatenote.Handler(db))
	mux.Handle("DELETE /api/notes", apideleteitems.Handler(db, domain.NOTE))
	mux.Handle("POST /api/notes/tags", apireadnotetags.Handler(db))
	mux.Handle("POST /api/notes/read", apireadnotes.Handler(db))
	mux.Handle("GET /api/notes/duplicates", apireadduplicates.Handler(db))
	mux.Handle("PATCH /api/notes/tags", apitagnotes.Handler(db))
	mux.Handle("GET /api/notes/{id}", apireadnote.Handler(db))
	mux.Handle("PATCH /api/notes/{id}", apieditnote.Handler(db))
	mux.Handle("PATCH /api/notes/{id}/text", apieditnotetext.Handler(db))
	mux.Handle("DELETE /api/notes/{id}", apideletenote.Handler(db))
	mux.Handle("GET /api/notes/{id}/neighbors", apireadgraph.Neighbors(db))
	mux.Handle("GET /api/notes/{id}/graph", apireadgraph.Graph(db))
	mux.Handle("GET /api/notes/{id}/versions", plan.Require(db, "noteHistory", apireadversions.Handler(db)))
	mux.Handle("POST /api/notes/{id}/versions", apireadversions.Keep(db))
	mux.Handle("GET /api/notes/{id}/versions/{version}", plan.Require(db, "noteHistory", apireadversions.Read(db)))
	// A fork, its merge and its undo are open to every plan: the note's toolbar forks its text, the Pro history an older version.
	mux.Handle("POST /api/notes/{id}/forks", apiforknote.Handler(db))
	mux.Handle("GET /api/notes/{id}/fork", apiforknote.Read(db))
	mux.Handle("POST /api/notes/{id}/merge", apiforknote.Merge(db))
	mux.Handle("POST /api/notes/{id}/unmerge", apiforknote.Unmerge(db))
	mux.Handle("POST /api/notes/{id}/rebase", apiforknote.Rebase(db))
	// Compute only, no base: the merge and the comparison of texts by lines.
	mux.Handle("POST /api/merge", apicreatemerge.Handler())
	mux.Handle("POST /api/diff", apicreatediff.Handler())
}

// folderRoutes are the folders.
func folderRoutes(mux *http.ServeMux, db bun.IDB) {
	mux.Handle("GET /api/folders", apireadfolder.List(db))
	mux.Handle("POST /api/folders", apicreatefolder.Handler(db))
	mux.Handle("DELETE /api/folders", apideleteitems.Handler(db, domain.FOLDER))
	mux.Handle("GET /api/folders/{id}", apireadfolder.Handler(db))
	mux.Handle("PATCH /api/folders/{id}", apieditfolder.Handler(db))
	mux.Handle("DELETE /api/folders/{id}", apideletefolder.Handler(db))
}

// itemRoutes are the notes and folders alike: their events, lookup and moves.
func itemRoutes(mux *http.ServeMux, db bun.IDB) {
	mux.Handle("GET /api/events", events.Handler())
	mux.Handle("GET /api/items", apireadfinder.Handler(db))
	mux.Handle("GET /api/resolve", apireadpath.Handler(db))
	mux.Handle("POST /api/move", apimove.Handler(db))
}

// tagRoutes are the tags.
func tagRoutes(mux *http.ServeMux, db bun.IDB) {
	mux.Handle("GET /api/tags", apireadtag.List(db))
	mux.Handle("POST /api/tags", apicreatetag.Handler(db))
	mux.Handle("DELETE /api/tags", apideletetag.Many(db))
	mux.Handle("PATCH /api/tags", apiedittag.Many(db))
	mux.Handle("GET /api/tags/{value}", apireadtag.Handler(db))
	mux.Handle("PATCH /api/tags/{value}", apiedittag.Handler(db))
	mux.Handle("DELETE /api/tags/{value}", apideletetag.Handler(db))
}

// findRoutes find notes: the graph, the links, the searches and the recent and pinned lists.
func findRoutes(mux *http.ServeMux, db bun.IDB) {
	mux.Handle("GET /api/graph", apireadgraph.Handler(db))
	mux.Handle("GET /api/graph/notes", apireadgraph.Notes(db))
	mux.Handle("GET /api/links/broken", plan.Require(db, "brokenLinks", apireadbrokenlinks.Handler(db)))
	mux.Handle("POST /api/replace", plan.Require(db, "replaceEverywhere", apireplacenotes.Handler(db)))
	mux.Handle("GET /api/search", apisearch.Handler(db))
	mux.Handle("POST /api/searches", plan.Require(db, "savedSearches", apireadsearch.Preview(db)))
	mux.Handle("GET /api/searches/{id}", plan.Require(db, "savedSearches", apireadsearch.Handler(db)))
	mux.Handle("GET /api/recent", apireadrecent.Handler(db))
	mux.Handle("GET /api/pinned", apireadpinned.Handler(db))
}

// trashRoutes are the trash and its restores.
func trashRoutes(mux *http.ServeMux, db bun.IDB) {
	mux.Handle("GET /api/trash", apireadtrash.Handler(db))
	mux.Handle("DELETE /api/trash", apideletetrash.Handler(db))
	mux.Handle("DELETE /api/trash/{id}", apideletetrash.Item(db))
	mux.Handle("POST /api/restore", apirestore.Handler(db))
}

// transferRoutes are the export and the import of the notes.
func transferRoutes(mux *http.ServeMux, db bun.IDB, store silo.Store) {
	mux.Handle("GET /api/export", apiexport.Handler(db, store))
	mux.Handle("POST /api/import", apiimport.Handler(db, store))
}

// fileRoutes are the images of the notes.
func fileRoutes(mux *http.ServeMux, db bun.IDB, store silo.Store) {
	mux.Handle("POST /api/files", apicreatefile.Handler(db, store))
	mux.Handle("GET /api/files", plan.Require(db, "storageUsage", apireadfiles.Handler(db)))
	mux.Handle("GET /api/files/{id}", apireadfile.Handler(db, store))
}
