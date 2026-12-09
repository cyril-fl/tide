package creatediff

import (
	"net/http"

	"github.com/cyril-fl/tide/v2/core/api/services/respond"
	"github.com/cyril-fl/tide/v2/core/services/textmerge"
)

type Body struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// Handler compares two texts by lines, for the comparison of a version: POST /api/diff. Nothing is saved.
// @Summary  The lines kept, removed and added from before to after
// @Tags     notes
// @Accept   json
// @Produce  json
// @Param    body body Body true "body"
// @Success  200 {array} textmerge.Change
// @Failure  400 {object} respond.Failure
// @Failure  401 {object} respond.Failure
// @Failure  413 {object} respond.Failure
// @Router   /api/diff [post]
func Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input Body
		if !respond.Decode(w, r, &input) {
			return
		}
		respond.List(w, http.StatusOK, textmerge.Changes(input.Before, input.After))
	}
}
