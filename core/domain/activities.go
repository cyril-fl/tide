package domain

import (
	"time"

	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

// Activity is one thing an account did, for the server's admin: what, on which item, from which client, when. It is
// kept as long as the account: an item purged since stays readable by its title.
type Activity struct {
	bun.BaseModel `bun:"table:activities,alias:act" json:"-"`

	ID     string `bun:",pk,type:uuid,default:gen_random_uuid()" json:"id"`
	UserID string `bun:",notnull,type:uuid" json:"-"`
	Kind   string `bun:",notnull" json:"kind"`
	// ItemID has no foreign key: the item may be purged, the entry stays.
	ItemID string      `bun:",type:uuid,nullzero" json:"item_id,omitzero"`
	Title  secret.Text `bun:",type:text,nullzero" json:"title,omitzero" swaggertype:"string"` // sealed: the base never holds a title in clear
	// Count is how many notes an import, a replace or an emptied trash touched, 0 for one item.
	Count  int    `bun:",nullzero" json:"count,omitzero"`
	Source string `bun:",notnull" json:"source"`
	// At is when it happened; an edit's, the latest save of its session.
	At time.Time `bun:",notnull,default:current_timestamp" json:"at"`
}
