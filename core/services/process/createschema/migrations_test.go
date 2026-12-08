package createschema

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// The sha256 of each migration's query, in order. Append the new one's when adding a migration (the test prints it);
// change one only if it has not shipped in a tag yet: a base that ran it would never run the new text.
var shipped = []struct{ id, sum string }{
	{"v1.17.3-sort-neutral", "d75bcfb2c9a99a272e2a16b87a1dd95c8792696644ae04f88109f37836a4150f"},
	{"v1.49.0-session-last-seen", "7821ffc53ed61d5856205bf79f1dda61f3ffae9d1fcc915c12dcb23abe93b204"},
	{"v2.6.0-fork-number", "c85d3b122176a4b263a5d7fb68d78ec69958f25abb66da4f82ea57a990732182"},
}

// A migration is append only: none edited, removed or reordered once pinned, and every one pinned.
func TestMigrationsAppendOnly(t *testing.T) {
	if len(migrations) < len(shipped) {
		t.Fatalf("%d migrations, %d pinned: a migration was removed", len(migrations), len(shipped))
	}
	for i, m := range migrations {
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(m.query)))
		if i >= len(shipped) {
			t.Errorf("migration %s not pinned: append {%q, %q} to shipped", m.id, m.id, sum)
			continue
		}
		if want := shipped[i]; m.id != want.id || sum != want.sum {
			t.Errorf("migration %d is %s (%s), pinned %s (%s): a shipped migration is never edited nor reordered", i, m.id, sum, want.id, want.sum)
		}
	}
}
