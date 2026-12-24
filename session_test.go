package debugbar_test

import (
	"reflect"
	"testing"
)

func TestSecretSessionValuesAreMaskedAtEveryDepthAndOthersStayReadable(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_MASKED": "locale", "DEBUGBAR_HIDE_SECRETS": "true"}))
	client.WithSession(map[string]any{
		"api_token":         "abc",
		"password":          "hunter2",
		"password_hash_web": "hash",
		"cart":              "3 items",
		"locale":            "fr",
		"profile.api_key":   "key-1",
		"profile.nickname":  "taylor",
		"_previous.url":     "http://localhost/page",
	})

	rec := recordOf(t, client, client.Get("/page").AssertOK())

	want := map[string]any{
		"api_token":         "••••••",
		"password":          "••••••",
		"password_hash_web": "••••••",
		"cart":              "3 items",
		"locale":            "••••••",
		"profile":           map[string]any{"api_key": "••••••", "nickname": "taylor"},
		"_previous":         map[string]any{"url": "http://localhost/page"},
	}
	for key, value := range want {
		if !reflect.DeepEqual(rec.Session[key], value) {
			t.Errorf("session %q is %v, want %v", key, rec.Session[key], value)
		}
	}
}

func TestSessionValuesAreShownByDefaultExceptTheNamesInDebugbarMasked(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_MASKED": "locale"}))
	client.WithSession(map[string]any{"password": "hunter2", "locale": "fr", "profile.api_key": "key-1"})

	rec := recordOf(t, client, client.Get("/page").AssertOK())

	want := map[string]any{"password": "hunter2", "locale": "••••••", "profile": map[string]any{"api_key": "key-1"}}
	for key, value := range want {
		if !reflect.DeepEqual(rec.Session[key], value) {
			t.Errorf("session %q is %v, want %v", key, rec.Session[key], value)
		}
	}
}
