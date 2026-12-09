package createmerge

import (
	"net/http"

	"github.com/cyril-fl/tide/v2/core/api/services/respond"
	"github.com/cyril-fl/tide/v2/core/services/textmerge"
)

type Body struct {
	Base   string `json:"base"`
	Mine   string `json:"mine"`
	Theirs string `json:"theirs"`
	Kind   string `json:"kind" enums:"plain,fork,rebase"` // fork merges a fork into its original, rebase the other way
}

// Merged is the merge by parts, with how many of them are conflicts.
type Merged struct {
	Parts     []textmerge.Part `json:"parts"`
	Conflicts int              `json:"conflicts"`
}

// Handler merges two texts changed from the same base, by lines: POST /api/merge. Nothing is saved.
// @Summary  Merge two texts changed from the same base, by lines
// @Tags     notes
// @Accept   json
// @Produce  json
// @Param    body body Body true "body"
// @Success  200 {object} Merged
// @Failure  400 {object} respond.Failure
// @Failure  401 {object} respond.Failure
// @Failure  413 {object} respond.Failure
// @Router   /api/merge [post]
func Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input Body
		if !respond.Decode(w, r, &input) {
			return
		}
		merge, err := textmerge.Kind(input.Kind)
		if err != nil {
			respond.Error(w, r, err)
			return
		}

		merged := Merged{Parts: merge(input.Base, input.Mine, input.Theirs)}
		for _, part := range merged.Parts {
			if part.Conflict() {
				merged.Conflicts++
			}
		}
		respond.JSON(w, http.StatusOK, merged)
	}
}
