package debugbar_test

import (
	"maps"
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
		AssertSee(`defer></script></body>`)
}

func TestJSONResponsesAreLeftAlone(t *testing.T) {
	client := newApp(t, enabled)

	client.Get("/json").AssertOK().AssertJSON(map[string]any{"ok": true}).AssertHeaderPresent("X-Debugbar-Id")
}

func TestTheBarServesItsAssets(t *testing.T) {
	client := newApp(t, enabled)

	client.Get("/vendor/debugbar/debugbar.js").AssertOK()
	client.Get("/vendor/debugbar/debugbar.css").AssertOK()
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
