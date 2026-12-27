package debugbar_test

import (
	"testing"

	"go.laravel.com/laraveltest"
)

func TestARequestRecordsTheAppLocale(t *testing.T) {
	client := newApp(t, enabled, laraveltest.Env(map[string]string{"APP_LOCALE": "de"}))

	environment := recordOf(t, client, client.Get("/page").AssertOK()).Environment

	if environment["locale"] != "de" {
		t.Errorf("got locale %v, want de", environment["locale"])
	}
}
