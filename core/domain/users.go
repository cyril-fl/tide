package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

// User is an account: every item and tag belongs to one.
type User struct {
	bun.BaseModel `bun:"table:users,alias:u" json:"-"`

	ID           string `bun:",pk,type:uuid,default:gen_random_uuid()" json:"id"`
	Name         string `bun:",notnull" json:"name"` // unique case-insensitive, see createschema
	PasswordHash string `bun:",notnull" json:"-"`
	DataKey      string `bun:",nullzero" json:"-"`                          // the key of its notes sealed by TIDE_SECRET, see services/secret
	Locale       string `bun:",notnull,default:'fr'" json:"locale"`         // the language of the web app, one of Locales
	Theme        string `bun:",notnull,default:'notes'" json:"theme"`       // the colors of the web app, one of Themes
	ColorMode    string `bun:",notnull,default:'system'" json:"color_mode"` // light or dark, one of ColorModes
	View         string `bun:",notnull,default:'list'" json:"view"`         // how the web app lists items, one of Views
	Sort         string `bun:",notnull,default:''" json:"sort"`             // the order of a folder's items, see SortKeys
	Plan         string `bun:",notnull,default:'base'" json:"plan"`         // the features of the web app, one of Plans
	Admin        bool   `bun:",notnull,default:false" json:"admin"`         // may create, invite and delete accounts; the first account of the base gets it
	// A disabled account cannot log in and its sessions and tokens are refused (ErrDisabled), its data untouched: set by
	// `tide-server user disable`. An insert of false gets the default: only an update sets it.
	// Never in the API's JSON: a disabled account is refused before anything is read, so the app would only see false.
	Disabled bool `bun:",notnull,default:false" json:"-"`
	// Days before the trash is purged, 0 to never purge. An insert of 0 gets the default: only an update sets it.
	TrashRetentionDays int `bun:",notnull,default:30" json:"trash_retention_days"`
	// The most notes sharing a tag that a note shows around it, one of NeighborsLimits, 0 for all of them.
	// An insert of 0 gets the default: only an update sets it.
	NeighborsLimit int    `bun:",notnull,default:50" json:"neighbors_limit"`
	AfterMerge     string `bun:",notnull,default:'ask'" json:"after_merge"` // what a merge does with the fork, one of AfterMerges
	// A note's tile shows the start of its text, with the notePreviews feature; its icon otherwise.
	// An insert of false gets the default: only an update sets it.
	NotePreviews bool `bun:",notnull,default:true" json:"note_previews"`
	// The graph draws lines on hover at all: with it, GraphNoteLinks and GraphTagLinks choose which.
	// An insert of false gets the default: only an update sets it.
	GraphLinks bool `bun:",notnull,default:true" json:"graph_links"`
	// The graph draws the [[links]] of the hovered square's notes, with GraphLinks.
	// An insert of false gets the default: only an update sets it.
	GraphNoteLinks bool `bun:",notnull,default:true" json:"graph_note_links"`
	// The graph draws the lines from the hovered square's notes to their #tags, with GraphLinks.
	// An insert of false gets the default: only an update sets it.
	GraphTagLinks bool `bun:",notnull,default:true" json:"graph_tag_links"`
	// The graph shows its biggest #tags as labels at rest, with the graphTags feature; only the active square's otherwise.
	// An insert of false gets the default: only an update sets it.
	GraphTags bool   `bun:",notnull,default:true" json:"graph_tags"`
	Avatar    string `bun:",type:uuid,nullzero" json:"avatar,omitempty"` // the id of a File of the account, purgefiles keeps it
	// The folder quick notes go to, the root when empty. No foreign key: a folder deleted since leaves the id, and the
	// app then creates the note at the root and clears it.
	QuickNoteFolder string `bun:",type:uuid,nullzero" json:"quick_note_folder,omitempty"`
	// The text of the quick note being written, kept until it is created: another device takes it up. Sealed like a
	// note's text, NULL when empty.
	QuickNoteDraft secret.Text   `bun:",type:text,nullzero" json:"quick_note_draft,omitzero" swaggertype:"string"`
	Snippets       Snippets      `bun:",type:jsonb,notnull,default:'[]'" json:"snippets"`
	Skills         Skills        `bun:",type:jsonb,notnull,default:'[]'" json:"skills"` // kept when the plan loses skills, neither served nor editable then
	SavedSearches  SavedSearches `bun:",type:jsonb,notnull,default:'[]'" json:"saved_searches"`
	// The order of the sidebar lists and which ones show, [] for the app's default.
	SidebarSections []SidebarSection `bun:",type:jsonb,notnull,default:'[]'" json:"sidebar_sections"`
	CreatedAt       time.Time        `bun:",notnull,default:current_timestamp" json:"created_at"`
	// The version of the settings, bumped by every PATCH /api/me: sent back there, it refuses a write made over an older read.
	UpdatedAt time.Time `bun:",notnull,default:current_timestamp" json:"updated_at"`
	// The last use of a session or token purgesessions deleted: purgeinactive still sees it once the row is gone.
	LastSeenAt time.Time `bun:",nullzero" json:"-"`
	// Bumped by the triggers of createschema at every write that changes a path, from any process: Paths reads it to
	// know its cache is still right. From a sequence, so a rolled-back write never hands its number to another.
	ItemsVersion int64 `bun:",notnull,default:0" json:"-"`
	// The features of its plan, what the web app shows: not stored, filled from Plan at every read.
	Features []string `bun:"-" json:"features"`
}

var _ bun.AfterScanRowHook = (*User)(nil)

// AfterScanRow fills Features, so every answer with the account gives the features of its plan, and hides the skills
// of a plan without them (kept in the base for a plan that gets them back).
func (u *User) AfterScanRow(context.Context) error {
	u.Features = PlanFeatures(u.Plan)
	if !Unlocked("skills", u.Plan) {
		u.Skills = Skills{}
	}
	return nil
}

// Snippet is a piece of markdown of the account, inserted while typing or starting a new note; its #tags become tags of that note.
// The server sets its dates when the list is saved; one saved before they existed has none.
type Snippet struct {
	Name      string    `json:"name"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at,omitzero" binding:"optional"`
	UpdatedAt time.Time `json:"updated_at,omitzero" binding:"optional"`
}

// Snippets are kept sealed, as one JSON string in their jsonb column: write Seal's.
type Snippets []Snippet

// Seal gives the snippets sealed by the key of the account, as the JSON string to write.
func (s Snippets) Seal(userID string) (string, error) {
	return sealList([]Snippet(s), userID)
}

// Scan also reads a JSON array in clear: the column's default, [].
func (s *Snippets) Scan(src any) error {
	return scanList(src, (*[]Snippet)(s))
}

// Skill is an agent skill of the account (plan ultra), its SKILL.md in the Agent Skills format, served by the MCP.
// The server sets its dates when the list is saved.
type Skill struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"created_at,omitzero" binding:"optional"`
	UpdatedAt   time.Time `json:"updated_at,omitzero" binding:"optional"`
}

// Skills are kept sealed, as one JSON string in their jsonb column: write Seal's.
type Skills []Skill

// Seal gives the skills sealed by the key of the account, as the JSON string to write.
func (s Skills) Seal(userID string) (string, error) {
	return sealList([]Skill(s), userID)
}

// Scan also reads a JSON array in clear: the column's default, [].
func (s *Skills) Scan(src any) error {
	return scanList(src, (*[]Skill)(s))
}

// Locales are the languages of the web app, the first one by default.
var Locales = []string{"fr", "en"}

// Themes, ColorModes, Views and Plans are the other settings of the web app, the first one by default.
// Themes repeats the ids of web/app/utils/themes.ts and Plans the plans of web/app/utils/features.ts, users_test.go checks they match.
var (
	Themes     = []string{"notes", "dracula", "catppuccin", "nord", "gruvbox", "everforest", "tokyo", "vue"}
	ColorModes = []string{"system", "light", "dark"}
	Views      = []string{"list", "grid"}
	Plans      = []string{"base", "pro", "ultra"}
	// AfterMerges: the app asks at each merge whether to trash the fork, or trashes it, or keeps it without asking.
	AfterMerges = []string{"ask", "delete", "keep"}
)

// SortKeys order a folder's items: a sort is a comma-separated list of them, the first deciding first, "-" before a
// key for the reverse order ("pinned": the pinned ones first, "-pinned" last). "" is the neutral order: the pinned ones
// first, then by title.
var SortKeys = []string{"title", "created", "updated", "pinned"}

// SortList splits a sort into its keys, false when one is unknown or repeated.
func SortList(sort string) ([]string, bool) {
	if sort == "" {
		return nil, true
	}
	keys := strings.Split(sort, ",")
	seen := map[string]bool{}
	for _, key := range keys {
		key = strings.TrimPrefix(key, "-")
		if !slices.Contains(SortKeys, key) || seen[key] {
			return nil, false
		}
		seen[key] = true
	}
	return keys, true
}

// Features are the plan each feature of the web app comes from, each plan including those before it, "off" for no one
// (unfinished, withdrawn): the one list of them. The API refuses the routes of a feature to the plans without it, and
// gives each account its features (User.Features) and each plan its own (GET /api/plans) for the app to show.
var Features = map[string]string{
	"graph":             "base",
	"newNoteButton":     "pro",
	"tabs":              "pro",
	"splitView":         "ultra",
	"focusMode":         "pro",
	"contextPanel":      "pro",
	"settingsNav":       "pro",
	"slashCommands":     "base",
	"tables":            "base",
	"codeHighlight":     "base",
	"callouts":          "base",
	"wordCount":         "pro",
	"contextMenu":       "base",
	"paletteActions":    "pro",
	"sourceMode":        "base",
	"noteLock":          "base",
	"noteHistory":       "pro",
	"brokenLinks":       "ultra",
	"storageFiles":      "ultra",
	"wikiLinks":         "base",
	"linkSuggestions":   "pro",
	"noteEmbeds":        "base",
	"images":            "base",
	"attachments":       "base",
	"linkCards":         "base",
	"tagSuggestions":    "base",
	"snippets":          "base",
	"snippetSort":       "ultra",
	"skills":            "ultra",
	"savedSearches":     "pro",
	"sidebarOrder":      "pro",
	"hideFolders":       "pro",
	"replaceEverywhere": "ultra",
	"notePreviews":      "pro",
	"graphLinks":        "ultra",
	"graphTags":         "ultra",
	"listPreview":       "ultra",
	"search":            "base",
	"favorites":         "base",
	"backlinks":         "base",
	"themes":            "base",
	"importExport":      "base",
	"trash":             "base",
	"storageUsage":      "base",
}

// Unlocked tells whether an account of plan has feature; an unknown plan has the base features.
func Unlocked(feature, plan string) bool {
	level := slices.Index(Plans, Features[feature])
	return level >= 0 && level <= max(slices.Index(Plans, plan), 0)
}

// PlanFeatures are the features of plan, sorted.
func PlanFeatures(plan string) []string {
	var features []string
	for feature := range Features {
		if Unlocked(feature, plan) {
			features = append(features, feature)
		}
	}
	slices.Sort(features)
	return features
}

// SidebarSection is a list of the web app's sidebar, one of SidebarSectionIDs, shown or hidden.
type SidebarSection struct {
	ID    string `json:"id"`
	Shown bool   `json:"shown"`
}

// SidebarSectionIDs are the lists of the sidebar, in their default order: web/app/utils/sidebar.ts repeats them, users_test.go checks they match.
var SidebarSectionIDs = []string{"open", "favorites", "pinned", "recent", "folders", "savedSearches", "tags"}

// NeighborsLimits are the choices of User.NeighborsLimit, the first one by default; 0 shows them all.
var NeighborsLimits = []int{50, 20, 100, 0}

// SeenEvery is how often the use of a session or an API token is written down (Session.LastSeenAt,
// APIToken.LastUsedAt): a busy client does not write at each request.
const SeenEvery = time.Minute

// Session is a login of a device: the client keeps the token, the base only its hash.
type Session struct {
	bun.BaseModel `bun:"table:sessions,alias:s"`

	ID        string    `bun:",pk,type:uuid,default:gen_random_uuid()"`
	UserID    string    `bun:",notnull,type:uuid"`
	TokenHash string    `bun:",notnull,unique"`
	CreatedAt time.Time `bun:",notnull,default:current_timestamp"`
	ExpiresAt time.Time `bun:",notnull"`
	// LastSeenAt is the login, then the latest request, to the minute (SeenEvery): it tells when the account was last active.
	LastSeenAt time.Time `bun:",notnull,default:current_timestamp"`
}

// APIToken lets a script or an agent act for the account without a login: notes, folders, tags and files, never
// the account itself (auth refuses it there). The client keeps the token, the base only its hash.
type APIToken struct {
	bun.BaseModel `bun:"table:api_tokens,alias:at" json:"-"`

	ID         string      `bun:",pk,type:uuid,default:gen_random_uuid()" json:"id"`
	UserID     string      `bun:",notnull,type:uuid" json:"-"`
	Name       secret.Text `bun:",type:text,notnull" json:"name" swaggertype:"string"` // sealed: a stolen base does not tell what the tokens are for
	TokenHash  string      `bun:",notnull,unique" json:"-"`
	CreatedAt  time.Time   `bun:",notnull,default:current_timestamp" json:"created_at"`
	LastUsedAt time.Time   `bun:",nullzero" json:"last_used_at,omitzero" binding:"optional"` // never used when absent
	ExpiresAt  time.Time   `bun:",nullzero" json:"expires_at,omitzero" binding:"optional"`   // no limit when absent
	// ReadOnly refuses the token every request that changes something (auth), and the MCP its writing tools.
	ReadOnly bool `bun:",notnull,default:false" json:"read_only"`
	// Kind is TokenAPI, or TokenCLI for the login of the CLI (`tide login`): that one acts as the account, but for its
	// password and the admin's routes (auth).
	Kind string `bun:",notnull,default:'api'" json:"kind" enums:"api,cli"`
	// OAuth marks the connection of an OAuth client (the MCP over HTTP): Name is the client's, ExpiresAt the end of its
	// refresh token, 90 days after its last use. TokenHash is then its access token, valid until AccessExpiresAt only.
	OAuth           bool      `bun:"oauth,notnull,default:false" json:"oauth"`
	ClientID        string    `bun:",nullzero" json:"-"`
	RefreshHash     string    `bun:",nullzero" json:"-"`
	AccessExpiresAt time.Time `bun:",nullzero" json:"-"`
}

// The kinds of an APIToken.
const (
	TokenAPI = "api"
	TokenCLI = "cli"
)

// DeviceCode is a login of the CLI waiting for the account to allow it on the web app (OAuth device flow, RFC 8628):
// the CLI polls with the device code, the user types the user code. It serves once, for DeviceLifetime.
type DeviceCode struct {
	bun.BaseModel `bun:"table:device_codes,alias:dc"`

	CodeHash string `bun:",pk"`
	UserCode string `bun:",notnull,unique"` // upper case, without its dash
	Name     string `bun:",notnull"`        // the CLI's, sealed into its token once allowed
	UserID   string `bun:",nullzero,type:uuid"`
	Denied   bool   `bun:",notnull,default:false"`
	// PolledAt is the CLI's last poll: a faster one is told to slow down.
	PolledAt  time.Time `bun:",nullzero"`
	ExpiresAt time.Time `bun:",notnull"`
}

// OAuthCode is an authorization code of an OAuth client, between the consent and the token: it serves once, and for a
// minute. The client proves with the verifier of CodeChallenge (PKCE) that it is the one which asked.
type OAuthCode struct {
	bun.BaseModel `bun:"table:oauth_codes,alias:oc"`

	CodeHash      string    `bun:",pk"`
	UserID        string    `bun:",notnull,type:uuid"`
	ClientID      string    `bun:",notnull"`
	RedirectURI   string    `bun:",notnull"`
	CodeChallenge string    `bun:",notnull"`
	ReadOnly      bool      `bun:",notnull"`
	ExpiresAt     time.Time `bun:",notnull"`
}

// Throttle counts the wrong tries in a row of a key (a password from an address...): kept in the base, a restart does
// not forget them. ExpiresAt, a day after the last try, lets purgesessions drop it.
type Throttle struct {
	bun.BaseModel `bun:"table:throttles,alias:th"`

	Key       string    `bun:",pk"`
	Count     int       `bun:",notnull"`
	LastAt    time.Time `bun:",notnull"`
	ExpiresAt time.Time `bun:",notnull"`
}

// Invite is a link an admin hands out so someone creates their own account: the base keeps the hash of its token,
// and the token sealed, which only the admin panel reads back.
type Invite struct {
	bun.BaseModel `bun:"table:invites,alias:iv" json:"-"`

	ID        string `bun:",pk,type:uuid,default:gen_random_uuid()" json:"id"`
	TokenHash string `bun:",notnull,unique" json:"-"`
	// The token itself, sealed with the key of the admin who made it, so the admin panel shows the link again:
	// "" (NULL) for the invitations made before it was kept. The sign-up still finds an invitation by TokenHash.
	Token     secret.Text `bun:",type:text" json:"token" swaggertype:"string"`
	UserID    string      `bun:",notnull,type:uuid" json:"created_by"` // the admin who made it
	CreatedAt time.Time   `bun:",notnull,default:current_timestamp" json:"created_at"`
	ExpiresAt time.Time   `bun:",notnull" json:"expires_at"`
	UsedAt    time.Time   `bun:",nullzero" json:"-"` // set when it created an account, so a link serves once
}

// AddUserModes are the ways an account is created on a server, the first one by default: by invitation of an admin
// only, or by anyone reaching the web app.
var AddUserModes = []string{"invitation", "public"}

var ErrNoUser = errors.New("not logged in")

// ErrDisabled is an account the server's admin disabled: logging in, a session and a token of it are refused (401).
var ErrDisabled = errors.New("this account is disabled")

// EnsureEnabled is ErrDisabled when the account userID is disabled, for the processes that mint a token without
// reading a session (OAuth, the CLI's device code).
func EnsureEnabled(ctx context.Context, db bun.IDB, userID string) error {
	disabled, err := db.NewSelect().Model((*User)(nil)).Where("id = ? AND disabled", userID).Exists(ctx)
	if err == nil && disabled {
		err = ErrDisabled
	}
	return err
}

type userKey struct{}

// WithUser gives ctx the account the processes act for: the CLI from its session, the API from the request's.
func WithUser(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userKey{}, userID)
}

// UserID is the account of ctx, "" without one. A bun.Tx hands its RunInTx functions the ctx it began with, not the
// one given: begin transactions with a ctx that has the account (the API and the CLI do, tests use testaccount).
func UserID(ctx context.Context) string {
	id, _ := ctx.Value(userKey{}).(string)
	return id
}
