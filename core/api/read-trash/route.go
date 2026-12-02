package readtrash

import (
	"net/http"

	"github.com/cyril-fl/tide/v2/core/api/services/respond"
	"github.com/cyril-fl/tide/v2/core/services/process/listtrash"
	"github.com/uptrace/bun"
)

// Handler lists what was removed: GET /api/trash?limit=&offset=, X-Total-Count counting every removal.
// @Summary  List what was removed
// @Tags     trash
// @Produce  json
// @Param    limit  query integer false "removals in the page, all when left out or 0"
// @Param    offset query integer false "removals skipped before the page"
// @Success  200 {array} listtrash.Trashed
// @Header   200 {integer} X-Total-Count "every removal, not only the page"
// @Failure  400 {object} respond.Failure
// @Failure  500 {object} respond.Failure
// @Router   /api/trash [get]
func Handler(db bun.IDB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit, offset, ok := respond.Paging(w, r)
		if !ok {
			return
		}
		process := listtrash.Process(r.Context(), db).Page(limit, offset)
		process.Run()
		if process.HasErr() {
			respond.Error(w, r, process.GetErr())
			return
		}
		respond.Total(w, process.GetTotal())
		respond.List(w, http.StatusOK, process.GetResult())
	}
}
