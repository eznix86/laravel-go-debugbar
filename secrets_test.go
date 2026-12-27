package debugbar_test

import (
	"encoding/json"
	"reflect"
	"strings"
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

	fields := []string{"code", "current_password", "otpauth_url", "otpauthUrl", "qr_code_svg", "qrCodeSvg", "setup_key", "setupKey"}
	body, wantBody := map[string]any{}, map[string]any{}
	for _, field := range fields {
		body[field], wantBody[field] = "123456", maskedText
	}

	rec := recordOf(t, client, client.PostJSON("/signup", body))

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

const linkQuery = "page=2&token=hunter2&q=a%20b+c&toke%6E=hunter2&flag&reset=hunter2"

type links struct {
	uri, listed, referer, location, inertia, intended, annotated, request string
	record                                                                string
}

func followLinks(t testing.TB, with ...laraveltest.Option) links {
	t.Helper()
	client := newApp(t, append([]laraveltest.Option{enabled}, with...)...)

	res := local(client).WithoutRedirects().WithHeader("Referer", "http://localhost/from?"+linkQuery+"#top").Get("/links?" + linkQuery)
	rec := recordOf(t, client, res)
	encoded, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	listed := local(client).Get("/_debugbar/requests").AssertOK().JSON[[]debugbar.Summary]()
	note := createAnnotation(t, client, map[string]any{"request_id": rec.ID, "url": "http://localhost/links?" + linkQuery})
	url, _ := rec.Session["url"].(map[string]any)
	intended, _ := url["intended"].(string)

	return links{
		uri: rec.URI, listed: listed[len(listed)-1].URI,
		referer: rec.RequestHeaders.Value("referer"), location: rec.ResponseHeaders.Value("location"),
		inertia: rec.ResponseHeaders.Value("x-inertia-location"), intended: intended,
		annotated: note.URL, request: note.Request, record: string(encoded),
	}
}

func linksWith(query string) links {
	return links{
		uri: "/links?" + query, listed: "/links?" + query,
		referer: "http://localhost/from?" + query + "#top", location: "/next?" + query + "#done",
		inertia: "http://localhost/next?" + query, intended: "http://example.com/links?" + query,
		annotated: "http://localhost/links?" + query, request: "GET /links?" + query,
	}
}

func TestQueryStringsAreStoredInFullByDefault(t *testing.T) {
	got := followLinks(t)
	got.record = ""

	if want := linksWith(linkQuery); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSecretQueryParametersAreMaskedInEveryStoredURLWhenSecretsAreHidden(t *testing.T) {
	got := followLinks(t, hideSecrets)

	if strings.Contains(got.record, "token=hunter2") || strings.Contains(got.record, "toke%6E=hunter2") {
		t.Errorf("a token is stored: %s", got.record)
	}
	got.record = ""
	masked := "page=2&token=" + maskedText + "&q=a%20b+c&toke%6E=" + maskedText + "&flag&reset=hunter2"
	if want := linksWith(masked); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestQueryParametersNamedInDebugbarMaskedAreMaskedWhileSecretsAreShown(t *testing.T) {
	got := followLinks(t, laraveltest.Env(map[string]string{"DEBUGBAR_MASKED": "reset"}))
	got.record = ""

	want := linksWith(strings.Replace(linkQuery, "reset=hunter2", "reset="+maskedText, 1))
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
