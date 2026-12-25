// Package messages holds the interface's text. The interface builds its
// English from en.json, and an application translates it in its own lang
// files, keyed by the English text.
package messages

import (
	"context"
	_ "embed"
	"encoding/json"

	"go.laravel.com/lang"
)

//go:embed en.json
var english []byte

// For returns the texts the request's language says differently, by key.
func For(ctx context.Context) map[string]string {
	var texts map[string]string
	_ = json.Unmarshal(english, &texts) // embedded, and read by the tests

	translated := map[string]string{}
	for key, text := range texts {
		if other := lang.Get(ctx, text); other != text {
			translated[key] = other
		}
	}

	return translated
}
