package debugbar_test

import (
	"reflect"
	"testing"

	"github.com/eznix86/laravel-go-debugbar"
	"go.laravel.com/laraveltest"
)

const maskedText = "••••••"

type seen struct {
	body    any
	header  string
	cookie  string
	session string
}

func signup(t testing.TB, with ...laraveltest.Option) seen {
	t.Helper()
	client := newApp(t, append([]laraveltest.Option{enabled}, with...)...)
	client.WithSession(map[string]any{"password": "hunter2"})

	res := client.
		WithHeader("Authorization", "Bearer abc").
		WithCookie("app_session", "cookie-value").
		PostJSON("/signup", map[string]any{"email": "a@b.c", "password": "hunter2", "profile": map[string]any{"token": "abc"}})

	rec := recordOf(t, client, res)
	password, _ := rec.Session["password"].(string)

	return seen{rec.RequestBody, rec.RequestHeaders.Value("authorization"), rec.Cookies.Value("app_session"), password}
}

func TestRequestDataIsShownInFullByDefault(t *testing.T) {
	got := signup(t)

	wantBody := map[string]any{"email": "a@b.c", "password": "hunter2", "profile": map[string]any{"token": "abc"}}
	if !reflect.DeepEqual(got.body, wantBody) || got.header != "Bearer abc" || got.cookie != "cookie-value" || got.session != "hunter2" {
		t.Fatalf("got %+v, want the body, authorization header, session cookie and session password in full", got)
	}
}

func TestRequestDataIsMaskedWhenSecretsAreHidden(t *testing.T) {
	got := signup(t, hideSecrets)

	wantBody := map[string]any{"email": "a@b.c", "password": maskedText, "profile": map[string]any{"token": maskedText}}
	if !reflect.DeepEqual(got.body, wantBody) || got.header != maskedText || got.cookie != maskedText || got.session != maskedText {
		t.Fatalf("got %+v, want the secrets masked", got)
	}
}

func TestNamesInDebugbarMaskedAreMaskedEverywhereWhileSecretsAreShown(t *testing.T) {
	got := signup(t, laraveltest.Env(map[string]string{"DEBUGBAR_MASKED": "token,authorization,app_session"}))

	wantBody := map[string]any{"email": "a@b.c", "password": "hunter2", "profile": map[string]any{"token": maskedText}}
	if !reflect.DeepEqual(got.body, wantBody) || got.header != maskedText || got.cookie != maskedText || got.session != "hunter2" {
		t.Fatalf("got %+v, want only the listed names masked", got)
	}
}

func TestViewDataIsShownInFullByDefault(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/dashboard").AssertOK())

	data, _ := activitiesOf(rec, debugbar.ActivityViews)[0].Value.(map[string]any)
	if data["password"] != "secret" {
		t.Fatalf("got %v, want the password in full", data)
	}
}
