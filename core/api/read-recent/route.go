package readrecent

import (
	"net/http"

	"github.com/cyril-fl/tide/v2/core/api/services/respond"
	"github.com/cyril-fl/tide/v2/core/services/process/listrecent"
	"github.com/uptrace/bun"
)

// Handler lists the last changed notes: GET /api/recent.
// @Summary  List the last changed notes
// @Tags     search
// @Produce  json
// @Param    limit query int false "how many notes, 20 by default, 200 at most"
// @Success  200 {array} listrecent.Recent
// @Failure  400 {object} respond.Failure
// @Failure  500 {object} respond.Failure
// @Router   /api/recent [get]
func Handler(db bun.IDB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit, _, ok := respond.Paging(w, r)
		if !ok {
			return
		}
		process := listrecent.Process(r.Context(), db).Limit(limit)
		process.Run()
		if process.HasErr() {
			respond.Error(w, r, process.GetErr())
			return
		}
		respond.List(w, http.StatusOK, process.GetResult())
	}
}
