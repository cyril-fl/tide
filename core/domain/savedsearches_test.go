package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
)

// A search saved before v2.0.0 with folder_mode "exclude" reads its folders as the ones left out; "include" or none
// keeps them as the folders it keeps.
func TestSavedSearchFolderModeRead(t *testing.T) {
	for body, want := range map[string]domain.SavedSearch{
		`{"id":"a","folder_ids":["f"],"folder_mode":"exclude"}`:  {ID: "a", NoFolderIDs: []string{"f"}},
		`{"id":"a","folder_ids":["f"],"folder_mode":"include"}`:  {ID: "a", FolderIDs: []string{"f"}},
		`{"id":"a","folder_ids":["f"],"no_folder_ids":["g"]}`:    {ID: "a", FolderIDs: []string{"f"}, NoFolderIDs: []string{"g"}},
		`{"id":"a","name":"x","tag_ids":["t"],"tag_mode":"all"}`: {ID: "a", Name: "x", TagIDs: []string{"t"}, TagMode: "all"},
	} {
		var got domain.SavedSearch
		if err := json.Unmarshal([]byte(body), &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Unmarshal(%s) = %+v, %v; want %+v", body, got, err, want)
		}
	}
}
