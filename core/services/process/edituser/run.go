package edituser

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	agentskills "github.com/cyril-fl/tide/v2/cli/cmd-mcp/skills"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
)

// MaxRetentionDays keeps the trash retention a sane number of days, ten years.
const MaxRetentionDays = 3650

// MaxSnippets and MaxSnippetSize keep the snippets of an account a small list.
const (
	MaxSnippets    = 100
	MaxSnippetSize = 64 << 10
)

// MaxSkills keeps the skills of an account a small list, each of MaxSnippetSize bytes at most.
const MaxSkills = 100

// MaxQuickNoteDraft keeps the quick note being written to the size of a long note; its images are links.
const MaxQuickNoteDraft = 1 << 20

// MaxSavedSearches and MaxSavedSearchIDs keep the saved searches of an account a small list, each with a short
// enough set of tags/folders that a WHERE ... IN (?) stays cheap.
const (
	MaxSavedSearches  = 100
	MaxSavedSearchIDs = 50
)

var (
	ErrInvalidLocale      = errors.New("unknown locale")
	ErrInvalidTheme       = errors.New("unknown theme")
	ErrInvalidColorMode   = errors.New("unknown color mode")
	ErrInvalidView        = errors.New("unknown view")
	ErrInvalidSort        = errors.New("unknown sort")
	ErrInvalidPlan        = errors.New("unknown plan")
	ErrInvalidAfterMerge  = errors.New("unknown choice after a merge")
	ErrInvalidRetention   = fmt.Errorf("the trash retention is between 0 and %d days", MaxRetentionDays)
	ErrInvalidNeighbors   = errors.New("unknown limit of neighbors")
	ErrInvalidAvatar      = errors.New("the avatar is not an image of the account")
	ErrInvalidQuickFolder = errors.New("the quick note folder is not a folder of the account")
	ErrInvalidQuickDraft  = fmt.Errorf("the quick note draft is at most %d bytes", MaxQuickNoteDraft)
	ErrInvalidSnippet     = fmt.Errorf("a snippet needs a name, at most %d of them of %d bytes each", MaxSnippets, MaxSnippetSize)
	ErrInvalidSkill       = fmt.Errorf("a skill needs a name of lowercase letters, digits and hyphens (%d at most), unique and not one shipped with Tide, a description of 1 to %d characters, at most %d of them of %d bytes each", agentskills.MaxName, agentskills.MaxDescription, MaxSkills, MaxSnippetSize)
	ErrInvalidSavedSearch = fmt.Errorf("a saved search needs a name and a known tag/folder mode, at most %d of them with %d ids per list, and any_tag_ids only beside tag_ids in all mode", MaxSavedSearches, MaxSavedSearchIDs)
	ErrInvalidSidebar     = errors.New("the sidebar sections are known lists, each at most once")
	ErrNoSavedSearches    = errors.New("the plan of this account does not include savedSearches")
	ErrNoSkills           = errors.New("the plan of this account does not include skills")
	ErrStale              = errors.New("account settings changed elsewhere since they were read")
)

// Input holds the settings to change: a nil one is kept.
type Input struct {
	Locale             *string                  `json:"locale,omitempty" binding:"optional"`
	Theme              *string                  `json:"theme,omitempty" binding:"optional"`
	ColorMode          *string                  `json:"color_mode,omitempty" binding:"optional"`
	View               *string                  `json:"view,omitempty" binding:"optional"`
	Sort               *string                  `json:"sort,omitempty" binding:"optional"` // see domain.SortKeys, "" for the neutral order
	Plan               *string                  `json:"plan,omitempty" binding:"optional"`
	TrashRetentionDays *int                     `json:"trash_retention_days,omitempty" binding:"optional"`
	NeighborsLimit     *int                     `json:"neighbors_limit,omitempty" binding:"optional"` // one of domain.NeighborsLimits
	AfterMerge         *string                  `json:"after_merge,omitempty" binding:"optional"`     // one of domain.AfterMerges
	NotePreviews       *bool                    `json:"note_previews,omitempty" binding:"optional"`
	GraphLinks         *bool                    `json:"graph_links,omitempty" binding:"optional"`
	GraphNoteLinks     *bool                    `json:"graph_note_links,omitempty" binding:"optional"`
	GraphTagLinks      *bool                    `json:"graph_tag_links,omitempty" binding:"optional"`
	GraphTags          *bool                    `json:"graph_tags,omitempty" binding:"optional"`
	Name               *string                  `json:"name,omitempty" binding:"optional"`
	Avatar             *string                  `json:"avatar,omitempty" binding:"optional"`            // the id of an image of the account, "" for none
	QuickNoteFolder    *string                  `json:"quick_note_folder,omitempty" binding:"optional"` // the id of a folder of the account, "" for the root
	QuickNoteDraft     *string                  `json:"quick_note_draft,omitempty" binding:"optional"`  // the quick note being written, "" once created
	Snippets           *[]domain.Snippet        `json:"snippets,omitempty" binding:"optional"`          // the whole list, it replaces the saved one
	Skills             *[]domain.Skill          `json:"skills,omitempty" binding:"optional"`            // the whole list, it replaces the saved one; plan ultra
	SavedSearches      *[]domain.SavedSearch    `json:"saved_searches,omitempty" binding:"optional"`    // the whole list, it replaces the saved one
	SidebarSections    *[]domain.SidebarSection `json:"sidebar_sections,omitempty" binding:"optional"`  // the whole list, in order
	// UpdatedAt is the updated_at of the account as read: a 409 if its settings changed since, nothing written.
	UpdatedAt *time.Time `json:"updated_at,omitempty" binding:"optional"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	input Input
}

type cache struct {
	query  *bun.UpdateQuery // the update of the account, its columns set step by step
	result domain.User
}

// Process changes the settings of the account of ctx.
func Process(ctx context.Context, db bun.IDB, input Input) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		input: input,
	}
}

func (p *run) Run() {
	p.checkInput()
	p.checkPlan()
	p.checkAvatar()
	p.checkQuickNoteFolder()
	p.makeUpdate()
	p.setSettings()
	p.setProfile()
	p.setSavedSearches()
	p.setSidebar()
	p.updateUser()
}

// Getters & Setters

// GetResult returns the account with its new settings.
func (p *run) GetResult() domain.User {
	return p.cache.result
}

// Methods
func (p *run) checkInput() {
	switch {
	case p.input.QuickNoteDraft != nil && len(*p.input.QuickNoteDraft) > MaxQuickNoteDraft:
		p.SetErr(ErrInvalidQuickDraft)
	case !valid(p.input.Locale, domain.Locales):
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidLocale, *p.input.Locale))
	case !valid(p.input.Theme, domain.Themes):
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidTheme, *p.input.Theme))
	case !valid(p.input.ColorMode, domain.ColorModes):
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidColorMode, *p.input.ColorMode))
	case !valid(p.input.View, domain.Views):
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidView, *p.input.View))
	case p.input.Sort != nil && !validSort(*p.input.Sort):
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidSort, *p.input.Sort))
	case !valid(p.input.Plan, domain.Plans):
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidPlan, *p.input.Plan))
	case !valid(p.input.AfterMerge, domain.AfterMerges):
		p.SetErr(fmt.Errorf("%w: %q", ErrInvalidAfterMerge, *p.input.AfterMerge))
	case p.input.TrashRetentionDays != nil && (*p.input.TrashRetentionDays < 0 || *p.input.TrashRetentionDays > MaxRetentionDays):
		p.SetErr(fmt.Errorf("%w: %d", ErrInvalidRetention, *p.input.TrashRetentionDays))
	case p.input.NeighborsLimit != nil && !slices.Contains(domain.NeighborsLimits, *p.input.NeighborsLimit):
		p.SetErr(fmt.Errorf("%w: %d", ErrInvalidNeighbors, *p.input.NeighborsLimit))
	case p.input.Name != nil && strings.TrimSpace(*p.input.Name) == "":
		p.SetErr(adduser.ErrNoName)
	case !validSnippets(p.input.Snippets):
		p.SetErr(ErrInvalidSnippet)
	case !validSavedSearches(p.input.SavedSearches):
		p.SetErr(ErrInvalidSavedSearch)
	case !validSidebar(p.input.SidebarSections):
		p.SetErr(ErrInvalidSidebar)
	case p.input.Skills != nil:
		p.SetErr(checkSkills(*p.input.Skills))
	}
}

// checkPlan refuses saved searches or skills to an account whose plan, as this edit leaves it, lacks them, as
// plan.Require does for the routes of a feature.
func (p *run) checkPlan() {
	if p.HasErr() || p.input.SavedSearches == nil && p.input.Skills == nil {
		return
	}

	var plan string
	if p.input.Plan != nil {
		plan = *p.input.Plan
	} else {
		err := p.db.NewSelect().Model((*domain.User)(nil)).Column("plan").Where("id = ?", domain.UserID(p.ctx)).Scan(p.ctx, &plan)
		if err != nil {
			p.SetErr(err)
			return
		}
	}
	switch {
	case p.input.SavedSearches != nil && !domain.Unlocked("savedSearches", plan):
		p.SetErr(ErrNoSavedSearches)
	case p.input.Skills != nil && !domain.Unlocked("skills", plan):
		p.SetErr(ErrNoSkills)
	}
}

func (p *run) checkAvatar() {
	if p.HasErr() || p.input.Avatar == nil || *p.input.Avatar == "" {
		return
	}

	// id::text: a value that is not a uuid is not found, rather than a failed query.
	found, err := p.db.NewSelect().Model((*domain.File)(nil)).
		Where("id::text = ? AND user_id = ? AND content_type LIKE 'image/%'", *p.input.Avatar, domain.UserID(p.ctx)).
		Exists(p.ctx)
	if err == nil && !found {
		err = fmt.Errorf("%w: %q", ErrInvalidAvatar, *p.input.Avatar)
	}
	p.SetErr(err)
}

// checkQuickNoteFolder wants a folder of the account, out of the trash, as createnote does for a parent.
func (p *run) checkQuickNoteFolder() {
	if p.HasErr() || p.input.QuickNoteFolder == nil || *p.input.QuickNoteFolder == "" {
		return
	}

	// id::text: a value that is not a uuid is not found, rather than a failed query.
	found, err := p.db.NewSelect().Model((*domain.Item)(nil)).
		Where("id::text = ? AND kind = ? AND user_id = ?", *p.input.QuickNoteFolder, domain.FOLDER, domain.UserID(p.ctx)).
		Exists(p.ctx)
	if err == nil && !found {
		err = fmt.Errorf("%w: %q", ErrInvalidQuickFolder, *p.input.QuickNoteFolder)
	}
	p.SetErr(err)
}

// setQuickNoteDraft seals the draft with the key of the account, "" written as NULL.
func (p *run) setQuickNoteDraft() {
	if p.input.QuickNoteDraft == nil {
		return
	}
	var draft secret.Text
	if *p.input.QuickNoteDraft != "" {
		sealed, err := secret.Seal(domain.UserID(p.ctx), *p.input.QuickNoteDraft)
		if err != nil {
			p.SetErr(err)
			return
		}
		draft = sealed
	}
	p.cache.query.Set("quick_note_draft = ?", draft)
}

// makeUpdate starts the update of the account, run by updateUser in its transaction.
func (p *run) makeUpdate() {
	if p.HasErr() {
		return
	}

	p.cache.query = p.db.NewUpdate().
		Model(&p.cache.result).
		Where("id = ?", domain.UserID(p.ctx)).
		Returning("?Columns")
	// The draft saved as it is typed is no setting: alone, it keeps the version, or every settings page open
	// elsewhere would go stale. clock_timestamp, not now(): two edits in one transaction still get two versions.
	settings := p.input
	settings.QuickNoteDraft, settings.UpdatedAt = nil, nil
	if p.input.QuickNoteDraft == nil || settings != (Input{}) {
		p.cache.query.Set("updated_at = clock_timestamp()")
	}
	if p.input.UpdatedAt != nil {
		p.cache.query.Where("updated_at = ?", *p.input.UpdatedAt)
	}
}

func (p *run) setSettings() {
	if p.HasErr() {
		return
	}

	if p.input.Locale != nil {
		p.cache.query.Set("locale = ?", *p.input.Locale)
	}
	if p.input.Theme != nil {
		p.cache.query.Set("theme = ?", *p.input.Theme)
	}
	if p.input.ColorMode != nil {
		p.cache.query.Set("color_mode = ?", *p.input.ColorMode)
	}
	if p.input.View != nil {
		p.cache.query.Set("view = ?", *p.input.View)
	}
	if p.input.Sort != nil {
		p.cache.query.Set("sort = ?", *p.input.Sort)
	}
	if p.input.Plan != nil {
		p.cache.query.Set("plan = ?", *p.input.Plan)
	}
	if p.input.TrashRetentionDays != nil {
		p.cache.query.Set("trash_retention_days = ?", *p.input.TrashRetentionDays)
	}
	if p.input.NeighborsLimit != nil {
		p.cache.query.Set("neighbors_limit = ?", *p.input.NeighborsLimit)
	}
	if p.input.AfterMerge != nil {
		p.cache.query.Set("after_merge = ?", *p.input.AfterMerge)
	}
	if p.input.NotePreviews != nil {
		p.cache.query.Set("note_previews = ?", *p.input.NotePreviews)
	}
	if p.input.GraphLinks != nil {
		p.cache.query.Set("graph_links = ?", *p.input.GraphLinks)
	}
	if p.input.GraphNoteLinks != nil {
		p.cache.query.Set("graph_note_links = ?", *p.input.GraphNoteLinks)
	}
	if p.input.GraphTagLinks != nil {
		p.cache.query.Set("graph_tag_links = ?", *p.input.GraphTagLinks)
	}
	if p.input.GraphTags != nil {
		p.cache.query.Set("graph_tags = ?", *p.input.GraphTags)
	}
}

func (p *run) setProfile() {
	if p.HasErr() {
		return
	}

	if p.input.Name != nil {
		p.cache.query.Set("name = ?", strings.TrimSpace(*p.input.Name))
	}
	if p.input.Avatar != nil {
		p.cache.query.Set("avatar = NULLIF(?, '')::uuid", *p.input.Avatar)
	}
	if p.input.QuickNoteFolder != nil {
		p.cache.query.Set("quick_note_folder = NULLIF(?, '')::uuid", *p.input.QuickNoteFolder)
	}
	p.setQuickNoteDraft()
}

func (p *run) setSavedSearches() {
	if p.HasErr() || p.input.SavedSearches == nil {
		return
	}

	sealed, err := domain.SavedSearches(*p.input.SavedSearches).Seal(domain.UserID(p.ctx))
	if err != nil {
		p.SetErr(err)
		return
	}
	p.cache.query.Set("saved_searches = ?", sealed)
}

func (p *run) setSidebar() {
	if p.HasErr() || p.input.SidebarSections == nil {
		return
	}

	data, err := json.Marshal(*p.input.SidebarSections)
	if err != nil {
		p.SetErr(err)
		return
	}
	p.cache.query.Set("sidebar_sections = ?", string(data))
}

func (p *run) updateUser() {
	if p.HasErr() {
		return
	}

	// In a transaction, a savepoint: a name already taken must not abort the caller's.
	p.SetErr(p.db.RunInTx(p.ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := p.setDatedLists(ctx, tx); err != nil {
			return err
		}

		var pgErr pgdriver.Error
		err := p.cache.query.Conn(tx).Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) && p.input.UpdatedAt != nil {
			return ErrStale
		}
		if errors.As(err, &pgErr) && pgErr.Field('C') == "23505" {
			return fmt.Errorf("%w: %q", adduser.ErrNameTaken, strings.TrimSpace(*p.input.Name))
		}
		return err
	}))
}

// setDatedLists reads the saved snippets and skills in tx, under the update's lock: the dates of each one come from
// the saved list. Read in clear, not through a User, whose AfterScanRow would hide the skills of a plan without them.
func (p *run) setDatedLists(ctx context.Context, tx bun.Tx) error {
	if p.input.Snippets == nil && p.input.Skills == nil {
		return nil
	}

	now, userID := time.Now(), domain.UserID(p.ctx)
	if p.input.Snippets != nil {
		var saved domain.Snippets
		if err := readSaved(ctx, tx, "snippets", &saved); err != nil {
			return err
		}
		sealed, err := stampSnippets(saved, *p.input.Snippets, now).Seal(userID)
		if err != nil {
			return err
		}
		p.cache.query.Set("snippets = ?", sealed)
	}
	if p.input.Skills != nil {
		var saved domain.Skills
		if err := readSaved(ctx, tx, "skills", &saved); err != nil {
			return err
		}
		sealed, err := stampSkills(saved, *p.input.Skills, now).Seal(userID)
		if err != nil {
			return err
		}
		p.cache.query.Set("skills = ?", sealed)
	}
	return nil
}

// readSaved reads the saved list of column into dest, locking the account until the update. One column a query: given
// two destinations, bun takes a list for rows.
func readSaved(ctx context.Context, tx bun.Tx, column string, dest any) error {
	err := tx.NewSelect().Model((*domain.User)(nil)).Column(column).
		Where("id = ?", domain.UserID(ctx)).For("UPDATE").Scan(ctx, dest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// Helpers

// valid accepts a setting left out, or one of choices.
func valid(value *string, choices []string) bool {
	return value == nil || slices.Contains(choices, *value)
}

func validSort(sort string) bool {
	_, ok := domain.SortList(sort)
	return ok
}

func stampSnippets(saved, next []domain.Snippet, now time.Time) domain.Snippets {
	return stamp(saved, next, now, func(s *domain.Snippet) (string, [2]string, *time.Time, *time.Time) {
		return s.Name, [2]string{s.Content}, &s.CreatedAt, &s.UpdatedAt
	})
}

func stampSkills(saved, next []domain.Skill, now time.Time) domain.Skills {
	return stamp(saved, next, now, func(s *domain.Skill) (string, [2]string, *time.Time, *time.Time) {
		return s.Name, [2]string{s.Description, s.Content}, &s.CreatedAt, &s.UpdatedAt
	})
}

// stamp dates the items to save from the saved ones of the same name, fields giving an item's name, what it says and
// its dates: a new name is created now (or keeps the created_at it brings, a rename or an import), a changed one
// updated now, an unchanged one keeps its dates.
func stamp[T any](saved, next []T, now time.Time, fields func(*T) (string, [2]string, *time.Time, *time.Time)) []T {
	now = now.UTC().Truncate(time.Second)
	stamped := slices.Clone(next)
	for i := range stamped {
		name, body, created, updated := fields(&stamped[i])
		at := slices.IndexFunc(saved, func(item T) bool {
			savedName, _, _, _ := fields(&item)
			return savedName == name
		})
		if at < 0 {
			if created.IsZero() {
				*created = now
			}
			*updated = now
			continue
		}
		_, savedBody, savedCreated, savedUpdated := fields(&saved[at])
		*created, *updated = *savedCreated, *savedUpdated
		if savedBody != body {
			*updated = now
		}
	}
	return stamped
}

// checkSkills accepts a short list of skills, each with a name in the Agent Skills format, its own and none shipped with
// Tide, and a description; the error says which skill is wrong.
func checkSkills(list []domain.Skill) error {
	if len(list) > MaxSkills {
		return fmt.Errorf("%w: %d skills", ErrInvalidSkill, len(list))
	}
	shipped, err := agentskills.List(false)
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, skill := range shipped {
		taken[skill.Name] = true
	}
	for _, skill := range list {
		switch {
		case !agentskills.ValidName(skill.Name):
			return fmt.Errorf("%w: the name %q", ErrInvalidSkill, skill.Name)
		case taken[skill.Name]:
			return fmt.Errorf("%w: %q is taken", ErrInvalidSkill, skill.Name)
		case strings.TrimSpace(skill.Description) == "" || utf8.RuneCountInString(skill.Description) > agentskills.MaxDescription:
			return fmt.Errorf("%w: the description of %q", ErrInvalidSkill, skill.Name)
		case len(skill.Content) > MaxSnippetSize:
			return fmt.Errorf("%w: %q is too big", ErrInvalidSkill, skill.Name)
		}
		taken[skill.Name] = true
	}
	return nil
}

// validSnippets accepts snippets left out, or a short list of named ones.
func validSnippets(snippets *[]domain.Snippet) bool {
	if snippets == nil {
		return true
	}
	if len(*snippets) > MaxSnippets {
		return false
	}
	for _, snippet := range *snippets {
		if strings.TrimSpace(snippet.Name) == "" || len(snippet.Content) > MaxSnippetSize {
			return false
		}
	}
	return true
}

// validSavedSearches accepts saved searches left out, or a short list of named ones with a known tag mode,
// short enough lists of tag/folder ids, and AnyTagIDs only beside TagIDs in "all" mode.
func validSavedSearches(searches *[]domain.SavedSearch) bool {
	if searches == nil {
		return true
	}
	if len(*searches) > MaxSavedSearches {
		return false
	}
	byID := map[string]domain.SavedSearch{}
	for _, search := range *searches {
		byID[search.ID] = search
	}
	for _, search := range *searches {
		switch {
		case !validParent(search, byID):
			return false
		case strings.TrimSpace(search.ID) == "" || strings.TrimSpace(search.Name) == "":
			return false
		case search.TagMode != "" && !slices.Contains(domain.TagModes, search.TagMode):
			return false
		case !ValidSavedSearchIDs(search):
			return false
		case search.TagMode != "all" && len(search.TagIDs) > 0 && len(search.AnyTagIDs) > 0: // two "one of" lists: TagIDs in "all" mode
			return false
		}
	}
	return true
}

// validParent is true when search has no parent, or one that is a group of the list and does not lead back to search.
func validParent(search domain.SavedSearch, byID map[string]domain.SavedSearch) bool {
	for id, steps := search.ParentID, 0; id != ""; steps++ {
		parent, ok := byID[id]
		if !ok || !parent.Group || id == search.ID || steps > len(byID) {
			return false
		}
		id = parent.ParentID
	}
	return true
}

// ValidSavedSearchIDs is true when each list of tag or folder ids of search is short enough.
func ValidSavedSearchIDs(search domain.SavedSearch) bool {
	for _, ids := range [][]string{search.TagIDs, search.AnyTagIDs, search.NoTagIDs, search.FolderIDs, search.NoFolderIDs} {
		if len(ids) > MaxSavedSearchIDs {
			return false
		}
	}
	return true
}

// validSidebar accepts sidebar sections left out, or known ones each at most once.
func validSidebar(sections *[]domain.SidebarSection) bool {
	if sections == nil {
		return true
	}
	seen := map[string]bool{}
	for _, section := range *sections {
		if !slices.Contains(domain.SidebarSectionIDs, section.ID) || seen[section.ID] {
			return false
		}
		seen[section.ID] = true
	}
	return true
}
