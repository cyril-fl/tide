package domain

import (
	"encoding/json"
	"time"
)

// SavedSearch is a smart folder: the criteria are replayed by runsavedsearch, never stored as a result.
type SavedSearch struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	Group    bool   `json:"group,omitempty" binding:"optional"`     // a folder of smart folders: no criteria, only holds the ones whose parent_id is its id
	ParentID string `json:"parent_id,omitempty" binding:"optional"` // the id of the group it sits in, none at the root

	TagIDs    []string `json:"tag_ids,omitempty" binding:"optional"`
	TagMode   string   `json:"tag_mode,omitempty" binding:"optional"`    // "any" (default) or "all", one of TagModes
	AnyTagIDs []string `json:"any_tag_ids,omitempty" binding:"optional"` // the notes also carry one of them, beside tag_ids in "all" mode only: a AND (b OR c) is tag_ids [a] and any_tag_ids [b, c]
	NoTagIDs  []string `json:"no_tag_ids,omitempty" binding:"optional"`  // the notes carry none of them

	FolderIDs   []string `json:"folder_ids,omitempty" binding:"optional"`    // the notes are in one of them, their subfolders too
	NoFolderIDs []string `json:"no_folder_ids,omitempty" binding:"optional"` // the notes are out of them and their subfolders

	CreatedFrom *time.Time `json:"created_from,omitempty" binding:"optional"`
	CreatedTo   *time.Time `json:"created_to,omitempty" binding:"optional"`
	EditedFrom  *time.Time `json:"edited_from,omitempty" binding:"optional"`
	EditedTo    *time.Time `json:"edited_to,omitempty" binding:"optional"`

	Text    string `json:"text,omitempty" binding:"optional"`
	NotText string `json:"not_text,omitempty" binding:"optional"` // the title and content do not hold it, whatever its case
}

// TagModes are the choices of SavedSearch.TagMode, the first one its default.
var TagModes = []string{"any", "all"}

// UnmarshalJSON also reads a search saved before v2.0.0, whose folder_mode "exclude" made its folder_ids the folders
// left out: they become its no_folder_ids, and the next save writes them so.
func (s *SavedSearch) UnmarshalJSON(data []byte) error {
	type plain SavedSearch
	var read struct {
		plain
		FolderMode string `json:"folder_mode"`
	}
	if err := json.Unmarshal(data, &read); err != nil {
		return err
	}
	*s = SavedSearch(read.plain)
	if read.FolderMode == "exclude" && len(s.NoFolderIDs) == 0 {
		s.FolderIDs, s.NoFolderIDs = nil, s.FolderIDs
	}
	return nil
}

// SavedSearches are kept sealed, as one JSON string in their jsonb column: write Seal's.
type SavedSearches []SavedSearch

// Seal gives the saved searches sealed by the key of the account, as the JSON string to write.
func (s SavedSearches) Seal(userID string) (string, error) {
	return sealList([]SavedSearch(s), userID)
}

// Scan also reads a JSON array in clear: the column's default, [].
func (s *SavedSearches) Scan(src any) error {
	return scanList(src, (*[]SavedSearch)(s))
}
