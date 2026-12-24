package messages_test

import (
	"maps"
	"testing"
	"testing/fstest"

	"go.laravel.com/laraveltest"

	"github.com/iz-ahmad/wheelhouse-go/internal/messages"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestOnlyTranslatedTextsAreSent(t *testing.T) {
	t.Parallel()

	options := testapp.Options(nil)
	options.Translations = fstest.MapFS{"pt_BR.json": {Data: []byte(`{"Retry":"Tentar de novo","Unused":"x"}`)}}

	for locale, want := range map[string]map[string]string{
		"en":    {},
		"pt_BR": {"retry": "Tentar de novo"},
	} {
		client := laraveltest.New(t, options,
			laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_LOCALE": locale}))

		if got := messages.For(client.Context()); !maps.Equal(got, want) {
			t.Errorf("%s: got %v", locale, got)
		}
	}
}
