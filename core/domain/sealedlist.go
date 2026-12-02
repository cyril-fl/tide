package domain

import (
	"encoding/json"

	"github.com/cyril-fl/tide/v2/core/services/secret"
)

// sealList gives the items sealed by the key of the account, as the JSON string their jsonb column holds; nil is [].
func sealList[T any](items []T, userID string) (string, error) {
	if items == nil {
		items = []T{}
	}
	data, err := json.Marshal(items)
	if err != nil {
		return "", err
	}
	sealed, err := secret.Seal(userID, string(data))
	if err != nil {
		return "", err
	}
	data, err = json.Marshal(sealed)
	return string(data), err
}

// scanList reads the items written by sealList, or a JSON array in clear: the column's default, [].
func scanList[T any](src any, items *[]T) error {
	var data []byte
	switch src := src.(type) {
	case string:
		data = []byte(src)
	case []byte:
		data = src
	}
	var sealed string
	if json.Unmarshal(data, &sealed) == nil {
		text, err := secret.Open(sealed)
		if err != nil {
			return err
		}
		data = []byte(text)
	}
	return json.Unmarshal(data, items)
}
