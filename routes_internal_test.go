package debugbar

import (
	"reflect"
	"testing"
)

func TestSecretsAreMaskedAtEveryDepthOfTheConfig(t *testing.T) {
	values := map[string]any{
		"Name":    "app",
		"APIKey":  "k1",
		"Mail":    map[string]any{"Host": "smtp", "Password": "p1", "Nested": map[string]any{"SigningSecret": "s1", "Port": float64(25)}},
		"Servers": []any{map[string]any{"Name": "a", "AuthToken": "t1"}, "plain"},
		"DSN":     "dsn1",
		"URL":     "url1",
		"Creds":   map[string]any{"Credentials": "c1"},
		"Keys":    []any{"k2", "k3"},
	}
	want := map[string]any{
		"Name":    "app",
		"APIKey":  "••••••",
		"Mail":    map[string]any{"Host": "smtp", "Password": "••••••", "Nested": map[string]any{"SigningSecret": "••••••", "Port": float64(25)}},
		"Servers": []any{map[string]any{"Name": "a", "AuthToken": "••••••"}, "plain"},
		"DSN":     "••••••",
		"URL":     "••••••",
		"Creds":   map[string]any{"Credentials": "••••••"},
		"Keys":    "••••••",
	}

	got := maskSecrets(values)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
