// Package tokens holds the routes of the API tokens of the account logged in.
package tokens

import (
	"net/http"

	"github.com/cyril-fl/tide/v2/core/api/services/respond"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/listapitokens"
	"github.com/uptrace/bun"
)

// List lists the API tokens of the account logged in, never the tokens themselves: GET /api/me/tokens.
// @Summary  List the API tokens of the account logged in
// @Tags     account
// @Produce  json
// @Success  200 {array} domain.APIToken
// @Failure  401 {object} respond.Failure
// @Failure  403 {object} respond.Failure
// @Failure  500 {object} respond.Failure
// @Router   /api/me/tokens [get]
func List(db bun.IDB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		process := listapitokens.Process(r.Context(), db)
		process.Run()
		if process.HasErr() {
			respond.Error(w, r, process.GetErr())
			return
		}
		respond.List(w, http.StatusOK, process.GetResult())
	}
}

// Add gives the account logged in a new API token, shown once in the answer: POST /api/me/tokens.
// @Summary  Create an API token for the account logged in
// @Tags     account
// @Accept   json
// @Produce  json
// @Param    body body createapitoken.Input true "body"
// @Success  201 {object} createapitoken.Result
// @Failure  400 {object} respond.Failure
// @Failure  401 {object} respond.Failure
// @Failure  403 {object} respond.Failure
// @Failure  500 {object} respond.Failure
// @Router   /api/me/tokens [post]
func Add(db bun.IDB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input createapitoken.Input
		if !respond.Decode(w, r, &input) {
			return
		}

		process := createapitoken.Process(r.Context(), db, input)
		process.Run()
		if process.HasErr() {
			respond.Error(w, r, process.GetErr())
			return
		}
		respond.JSON(w, http.StatusCreated, process.GetResult())
	}
}

// Revoke revokes an API token of the account logged in: DELETE /api/me/tokens/{id}.
// @Summary  Revoke an API token of the account logged in
// @Tags     account
// @Param    id path string true "uuid"
// @Success  204
// @Failure  401 {object} respond.Failure
// @Failure  403 {object} respond.Failure
// @Failure  404 {object} respond.Failure
// @Failure  500 {object} respond.Failure
// @Router   /api/me/tokens/{id} [delete]
func Revoke(db bun.IDB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := respond.ID(w, r)
		if !ok {
			return
		}

		process := deleteapitoken.Process(r.Context(), db, id)
		process.Run()
		if process.HasErr() {
			respond.Error(w, r, process.GetErr())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
