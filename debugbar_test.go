package debugbar_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	debugbar "github.com/eznix86/laravel-go-debugbar"
)

func enabledWith(env map[string]string) laraveltest.Option {
	all := map[string]string{"DEBUGBAR_ENABLED": "true"}
	maps.Copy(all, env)

	return laraveltest.Env(all)
}

func TestAPageGetsTheBarBeforeTheClosingBodyTag(t *testing.T) {
	client := newApp(t, enabled)

	client.Get("/page").AssertOK().
		AssertSee(`<script>window.__debugbar = {`).
		AssertSee(`"prefix":"/_debugbar"`).
		AssertSee(`"language":"go"`).
		AssertDontSee(`rel="stylesheet"`).
		AssertSee(`defer></script></body>`)
}

func TestJSONResponsesAreLeftAlone(t *testing.T) {
	client := newApp(t, enabled)

	client.Get("/json").AssertOK().AssertJSON(map[string]any{"ok": true}).AssertHeaderPresent("X-Debugbar-Id")
}

func TestTheBarServesOneScriptAndNoStylesheet(t *testing.T) {
	client := newApp(t, enabled)

	client.Get("/vendor/debugbar/debugbar.js").AssertOK()
	client.Get("/vendor/debugbar/debugbar.css").AssertNotFound()
}

func TestTheBarIsOffWhileTesting(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"APP_DEBUG": "true"}))

	client.Get("/page").AssertOK().AssertDontSee("__debugbar").AssertHeaderMissing("X-Debugbar-Id")
	client.Get("/vendor/debugbar/debugbar.js").AssertNotFound()
}

func TestTurningInjectionOffStillRecordsTheRequest(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_INJECT": "false"}))

	client.Get("/page").AssertOK().AssertDontSee("__debugbar").AssertHeaderPresent("X-Debugbar-Id")
}

func TestTheRoutePrefixMovesTheEndpoints(t *testing.T) {
	client := newApp(t, enabledWith(map[string]string{"DEBUGBAR_ROUTE_PREFIX": "/tools/bar/"}))

	client.Get("/page").AssertSee(`"prefix":"/tools/bar"`)
	client.WithIP("127.0.0.1").Get("/tools/bar/requests").AssertOK()
}

func TestAnUnknownStorageStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"DEBUGBAR_ENABLED": "true", "DEBUGBAR_STORAGE": "s3"}),
		Packages: []laravel.Package{debugbar.New()},
	})
	if err == nil || !strings.Contains(err.Error(), "DEBUGBAR_STORAGE") {
		t.Fatalf("got %v, want an error about DEBUGBAR_STORAGE", err)
	}
}

func TestTheConfigTabShowsTheConfiguration(t *testing.T) {
	local(newApp(t, enabled)).Get("/_debugbar/config").AssertOK().AssertSee("MaxConnections")
}

func TestTheConfigTabMasksSecretsAtEveryDepth(t *testing.T) {
	client := newApp(t, enabled, laraveltest.Env(map[string]string{
		"APP_KEY":           "base64:APP-KEY-SECRET",
		"APP_PREVIOUS_KEYS": "OLD-KEY-SECRET",
		"ANTHROPIC_API_KEY": "ANTHROPIC-SECRET",
	}))

	res := local(client).Get("/_debugbar/config").AssertOK()

	for _, secret := range []string{"APP-KEY-SECRET", "OLD-KEY-SECRET", "ANTHROPIC-SECRET"} {
		res.AssertDontSee(secret)
	}
	res.AssertSee(`\"Key\": \"••••••\"`).AssertSee(`\"APIKey\": \"••••••\"`)
}

func TestMailSMSSlackAndLogBroadcastsSentThroughTheFrameworkAreRecordedAsTheirConceptWithoutTheWebhook(t *testing.T) {
	slackAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	t.Cleanup(slackAPI.Close)
	client := newApp(t, enabled, laraveltest.Env(map[string]string{"SMS_FROM": "+15555550100", "BROADCAST_CONNECTION": "log"}))

	rec := recordOf(t, client, client.Get("/notify?webhook="+url.QueryEscape(slackAPI.URL+"/services/T0/SECRET")).AssertNoContent())

	got := map[string]debugbar.ActivityKind{}
	for _, activity := range rec.Activity {
		if activity.Kind != debugbar.ActivityHTTP {
			got[activity.Message] = activity.Kind
		}
		if strings.Contains(activity.Message, "SECRET") {
			t.Errorf("got the webhook in the message %q", activity.Message)
		}
		for _, field := range activity.Fields {
			if strings.Contains(field[1], "SECRET") {
				t.Errorf("got the webhook in %s of %q", field[0], activity.Message)
			}
		}
	}
	want := map[string]debugbar.ActivityKind{
		"mail sent":            debugbar.ActivityMail,
		"SMS sent":             debugbar.ActivityNotification,
		"Slack message posted": debugbar.ActivityNotification,
		"broadcasting event":   debugbar.ActivityBroadcast,
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAnAppLineThatOnlyLooksLikeASendStaysInTheMessages(t *testing.T) {
	client := newApp(t, enabled)

	rec := recordOf(t, client, client.Get("/lookalike").AssertNoContent())

	if len(rec.Activity) != 0 || len(rec.Messages) != 3 {
		t.Errorf("got activity %+v and messages %+v, want three messages", rec.Activity, rec.Messages)
	}
}
