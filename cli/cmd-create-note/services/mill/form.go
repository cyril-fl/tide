package millflagscreatenote

import (
	"errors"
	"strings"

	"charm.land/huh/v2"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
)

var errRequired = errors.New("required")

// askMissing opens one form with only the fields the flags left empty; no field, no form.
func (m *mill) askMissing() {
	if m.HasErr() {
		return
	}

	var fields []huh.Field

	if m.cache.input.Content == "" {
		fields = append(fields, huh.NewText().Title("Content").Description("The title is the first # heading, or the first words").Value(&m.cache.input.Content).Validate(notBlank))
	}
	// No existing tag: nothing to pick, the list is skipped.
	if m.cache.tagFromList && len(m.cache.tags) > 0 {
		fields = append(fields, huh.NewMultiSelect[string]().Title("Tags").Options(tagOptions(m.cache.tags)...).Value(&m.cache.input.Tags).Filterable(true))
	}

	if len(fields) == 0 {
		return
	}

	m.SetErr(huhform.New(fields...).Run())
}

// Helpers

func tagOptions(tags []apiclient.DomainTag) []huh.Option[string] {
	values := make([]string, len(tags))
	for i, tag := range tags {
		values[i] = string(tag.Value)
	}

	return huh.NewOptions(values...)
}

func notBlank(value string) error {
	if strings.TrimSpace(value) == "" {
		return errRequired
	}

	return nil
}
