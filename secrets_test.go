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

func TestTwoFactorSecretsAreMaskedWhenSecretsAreHidden(t *testing.T) {
	client := newApp(t, enabled, hideSecrets)
	client.WithSession(map[string]any{"auth.two_factor_setup": "payload", "auth.two_factor_challenge": "pending"})

	rec := recordOf(t, client, client.PostJSON("/signup", map[string]any{"code": "123456"}))

	wantBody := map[string]any{"code": maskedText}
	wantAuth := map[string]any{"two_factor_setup": maskedText, "two_factor_challenge": maskedText}
	if !reflect.DeepEqual(rec.RequestBody, wantBody) || !reflect.DeepEqual(rec.Session["auth"], wantAuth) {
		t.Fatalf("got body %v and session %v, want the two-factor code and state masked", rec.RequestBody, rec.Session)
	}
}

func twoFactorPage() map[string]any {
	return map[string]any{
		"user":             "Taylor",
		"setup":            map[string]any{"qrCode": "<svg>", "key": "JBSWY3DP"},
		"recoveryCodes":    []any{"aaaa-bbbb"},
		"plain_text_token": "1|abc",
	}
}

func twoFactorRecord(t testing.TB, with ...laraveltest.Option) (props, viewData any) {
	t.Helper()
	client := newApp(t, append([]laraveltest.Option{enabled}, with...)...)

	props = recordOf(t, client, client.Get("/two-factor").AssertOK()).InertiaProps
	view := recordOf(t, client, client.Get("/two-factor-view").AssertOK())

	return props, activitiesOf(view, debugbar.ActivityViews)[0].Value
}

func TestInertiaPropsAndViewDataAreShownInFullByDefault(t *testing.T) {
	props, viewData := twoFactorRecord(t)

	if want := any(twoFactorPage()); !reflect.DeepEqual(props, want) || !reflect.DeepEqual(viewData, want) {
		t.Fatalf("got props %v and view data %v, want both in full", props, viewData)
	}
}

func TestTwoFactorPagesAreMaskedInPropsAndViewDataWhenSecretsAreHidden(t *testing.T) {
	props, viewData := twoFactorRecord(t, hideSecrets)

	want := any(map[string]any{"user": "Taylor", "setup": maskedText, "recoveryCodes": maskedText, "plain_text_token": maskedText})
	if !reflect.DeepEqual(props, want) || !reflect.DeepEqual(viewData, want) {
		t.Fatalf("got props %v and view data %v, want only the secrets masked", props, viewData)
	}
}
