package debugbar

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/config"
)

func TestPasswordProvidersDoNotStopTheConfigFromBeingShown(t *testing.T) {
	provider := func(context.Context, config.PasswordRequest) (string, error) { return "token", nil }
	cfg := config.FromEnv(config.NewEnv(nil))
	cfg.Database.Password = provider
	cfg.Database.Connections = map[string]config.Connection{"reporting": {URL: "sqlite::memory:", Password: provider}}

	encoded, err := json.Marshal(withoutPasswordFuncs(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"reporting":{"URL":"sqlite::memory:"`) || strings.Contains(string(encoded), "Password") {
		t.Fatalf("got %s, want the named connection without its password provider", encoded)
	}
}
