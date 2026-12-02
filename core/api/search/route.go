package search

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cyril-fl/tide/v2/core/api/services/respond"
	"github.com/cyril-fl/tide/v2/core/services/process/searchnotes"
	"github.com/uptrace/bun"
)

// Handler finds notes by title or content: GET /api/search?q=&max_length=&untagged=&updated_before=&tags_all=&tags_any=
// &tags_none=&folders=&folders_none=&not_text=&empty_sections=&limit=&offset=, X-Total-Count counting the matches.
// @Summary  Find notes by title or content
// @Description The text in the title first, then in a heading, then the notes with the most backlinks, the latest edited, by path.
// @Tags     search
// @Produce  json
// @Param    q          query string  false "text to find, may be left out with another filter"
// @Param    max_length query integer false "only the notes whose content (title line included) has at most that many characters"
// @Param    untagged   query boolean false "only the notes with no tag"
// @Param    empty_sections query boolean false "only the notes with a heading followed by nothing up to a heading of its level or higher, or the end; each match lists them"
// @Param    updated_before query string false "only the notes last changed before this day (2026-01-31) or RFC 3339 instant, the oldest first without q"
// @Param    tags_all  query []string false "only the notes carrying every one of these tag ids" collectionFormat(multi)
// @Param    tags_any  query []string false "only the notes carrying at least one of these tag ids: Idée AND (Cuisine OR Boisson) is tags_all Idée and tags_any Cuisine, Boisson" collectionFormat(multi)
// @Param    tags_none query []string false "only the notes carrying none of these tag ids" collectionFormat(multi)
// @Param    folders   query []string false "only the notes of one of these folder uuids, in their subfolders too" collectionFormat(multi)
// @Param    folders_none query []string false "only the notes out of these folder uuids and their subfolders" collectionFormat(multi)
// @Param    not_text  query string   false "only the notes whose title and content do not hold this text, whatever its case"
// @Param    limit  query integer false "matches in the page, all when left out or 0"
// @Param    offset query integer false "matches skipped before the page"
// @Success  200 {array} searchnotes.Match
// @Header   200 {integer} X-Total-Count "the matches, not only the page: those read, and the notes after them that may match"
// @Failure  400 {object} respond.Failure
// @Failure  500 {object} respond.Failure
// @Router   /api/search [get]
func Handler(db bun.IDB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit, offset, ok := respond.Paging(w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		filter, ok := readFilter(w, query)
		if !ok {
			return
		}
		process := searchnotes.Process(r.Context(), db, query.Get("q")).Filter(filter).Page(limit, offset)
		process.Run()
		if process.HasErr() {
			respond.Error(w, r, process.GetErr())
			return
		}
		respond.Total(w, process.GetTotal())
		respond.List(w, http.StatusOK, process.GetResult())
	}
}

// readFilter reads the search filters of the query, answering 400 to an invalid one.
func readFilter(w http.ResponseWriter, query url.Values) (searchnotes.Filter, bool) {
	filter := searchnotes.Filter{
		Scope: searchnotes.Scope{TagsAll: query["tags_all"], TagsAny: query["tags_any"], TagsNone: query["tags_none"],
			Folders: query["folders"], FoldersNone: query["folders_none"]},
		Untagged:      query.Get("untagged") == "true",
		EmptySections: query.Get("empty_sections") == "true",
		NotText:       strings.TrimSpace(query.Get("not_text")),
	}
	if !respond.ValidIDs(w, slices.Concat(filter.TagsAll, filter.TagsAny, filter.TagsNone, filter.Folders, filter.FoldersNone)...) {
		return filter, false
	}
	if value := query.Get("max_length"); value != "" {
		var err error
		if filter.MaxLength, err = strconv.Atoi(value); err != nil || filter.MaxLength < 0 {
			respond.JSON(w, http.StatusBadRequest, respond.Failure{Error: "invalid max_length"})
			return filter, false
		}
	}
	if value := query.Get("updated_before"); value != "" {
		var err error
		if filter.UpdatedBefore, err = time.Parse(time.DateOnly, value); err != nil {
			if filter.UpdatedBefore, err = time.Parse(time.RFC3339, value); err != nil {
				respond.JSON(w, http.StatusBadRequest, respond.Failure{Error: "invalid updated_before: a day (2026-01-31) or an RFC 3339 instant"})
				return filter, false
			}
		}
	}
	return filter, true
}
