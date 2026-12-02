package domain_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

// A sealed list reads back as written, nil as an empty list, and the column's default [] in clear reads as empty.
func TestSealedListRoundTrip(t *testing.T) {
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()

	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx, _ = testaccount.New(t, ctx, tx)
	userID := domain.UserID(ctx)

	snippets := domain.Snippets{{Name: "Recette", Content: "# Recette #cuisine"}}
	sealed, err := snippets.Seal(userID)
	if err != nil || strings.Contains(sealed, "Recette") {
		t.Fatalf("Seal() = %q, %v; want a value without the text", sealed, err)
	}
	var read domain.Snippets
	if err := read.Scan(sealed); err != nil || !reflect.DeepEqual(read, snippets) {
		t.Errorf("Scan(Seal()) = %v, %v; want %v", read, err, snippets)
	}

	sealed, err = domain.SavedSearches(nil).Seal(userID)
	var searches domain.SavedSearches
	if err != nil || searches.Scan([]byte(sealed)) != nil || searches == nil || len(searches) != 0 {
		t.Errorf("Seal(nil) read back = %#v, %v; want an empty list", searches, err)
	}
	searches = nil
	if err := searches.Scan("[]"); err != nil || searches == nil || len(searches) != 0 {
		t.Errorf("Scan([]) = %#v, %v; want an empty list", searches, err)
	}
}
