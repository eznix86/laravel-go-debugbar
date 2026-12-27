package debugbar

import (
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

var alwaysMasked = []string{"authorization", "proxy-authorization", "cookie", "set-cookie", "x-xsrf-token", "x-csrf-token"}

// Config is the debug bar's settings. Each field is read from the DEBUGBAR_
// variable named beside it.
type Config struct {
	Enabled          bool     // DEBUGBAR_ENABLED, on in debug mode outside production and testing
	ForceAllowEnable bool     // DEBUGBAR_FORCE_ALLOW_ENABLE
	Inject           bool     // DEBUGBAR_INJECT
	RoutePrefix      string   // DEBUGBAR_ROUTE_PREFIX
	RouteDomain      string   // DEBUGBAR_ROUTE_DOMAIN
	Except           []string // DEBUGBAR_EXCEPT
	Editor           string   // DEBUGBAR_EDITOR
	RemoteSitesPath  string   // DEBUGBAR_REMOTE_SITES_PATH
	LocalSitesPath   string   // DEBUGBAR_LOCAL_SITES_PATH
	ServerTiming     bool     // DEBUGBAR_SERVER_TIMING
	Clockwork        bool     // DEBUGBAR_CLOCKWORK

	DisabledCollectors []string // DEBUGBAR_DISABLED_COLLECTORS
	CollectHeaders     bool     // DEBUGBAR_COLLECT_HEADERS
	CollectBody        bool     // DEBUGBAR_COLLECT_BODY
	CollectInertia     bool     // DEBUGBAR_COLLECT_INERTIA_PROPS
	CollectSession     bool     // DEBUGBAR_COLLECT_SESSION
	CollectUser        bool     // DEBUGBAR_COLLECT_USER
	CollectConfig      bool     // DEBUGBAR_COLLECT_CONFIG
	LogTail            bool     // DEBUGBAR_LOG_TAIL
	LogTailLines       int      // DEBUGBAR_LOG_TAIL_LINES
	HideSecrets        bool     // DEBUGBAR_HIDE_SECRETS
	Masked             []string // DEBUGBAR_MASKED
	ViewExclude        []string // DEBUGBAR_VIEW_EXCLUDE

	SlowQueryMS       int      // DEBUGBAR_SLOW_QUERY_MS
	OnlySlowQueries   bool     // DEBUGBAR_ONLY_SLOW_QUERIES
	Backtrace         bool     // DEBUGBAR_BACKTRACE
	BacktraceFrames   int      // DEBUGBAR_BACKTRACE_FRAMES
	BacktraceExclude  []string // DEBUGBAR_BACKTRACE_EXCLUDE
	QueryExcludePaths []string // DEBUGBAR_QUERY_EXCLUDE_PATHS
	QuerySoftLimit    int      // DEBUGBAR_QUERY_SOFT_LIMIT
	QueryHardLimit    int      // DEBUGBAR_QUERY_HARD_LIMIT
	Explain           bool     // DEBUGBAR_EXPLAIN
	TimelineQueries   bool     // DEBUGBAR_TIMELINE_QUERIES
	ShowQueryResult   bool     // DEBUGBAR_SHOW_QUERY_RESULT

	StorageDriver string // DEBUGBAR_STORAGE: file, memory or database
	StoragePath   string // DEBUGBAR_STORAGE_PATH
	History       int    // DEBUGBAR_HISTORY
	HistoryHours  int    // DEBUGBAR_HISTORY_HOURS
	OpenStorage   *bool  // DEBUGBAR_OPEN_STORAGE

	// Storage replaces the storage that StorageDriver selects.
	Storage Storage
	// Collectors add a tab of their own to every record.
	Collectors []Collector
	// RouteMiddleware runs on the bar's endpoints, such as an authentication check.
	RouteMiddleware []web.Middleware
}

func readConfig(env *config.Env, app *config.Config) Config {
	debugging := app.App.Debug && app.App.Env != config.Production && app.App.Env != config.Testing
	cfg := Config{
		Enabled:            env.Value("DEBUGBAR_ENABLED", debugging, strconv.ParseBool),
		ForceAllowEnable:   env.Bool("DEBUGBAR_FORCE_ALLOW_ENABLE", false),
		Inject:             env.Bool("DEBUGBAR_INJECT", true),
		RoutePrefix:        "/" + strings.Trim(env.String("DEBUGBAR_ROUTE_PREFIX", "_debugbar"), "/"),
		RouteDomain:        env.String("DEBUGBAR_ROUTE_DOMAIN", ""),
		Except:             list(env, "DEBUGBAR_EXCEPT"),
		Editor:             env.String("DEBUGBAR_EDITOR", "vscode"),
		RemoteSitesPath:    env.String("DEBUGBAR_REMOTE_SITES_PATH", ""),
		LocalSitesPath:     env.String("DEBUGBAR_LOCAL_SITES_PATH", ""),
		ServerTiming:       env.Bool("DEBUGBAR_SERVER_TIMING", true),
		Clockwork:          env.Bool("DEBUGBAR_CLOCKWORK", true),
		DisabledCollectors: list(env, "DEBUGBAR_DISABLED_COLLECTORS"),
		CollectHeaders:     env.Bool("DEBUGBAR_COLLECT_HEADERS", true),
		CollectBody:        env.Bool("DEBUGBAR_COLLECT_BODY", true),
		CollectInertia:     env.Bool("DEBUGBAR_COLLECT_INERTIA_PROPS", true),
		CollectSession:     env.Bool("DEBUGBAR_COLLECT_SESSION", true),
		CollectUser:        env.Bool("DEBUGBAR_COLLECT_USER", true),
		CollectConfig:      env.Bool("DEBUGBAR_COLLECT_CONFIG", true),
		LogTail:            env.Bool("DEBUGBAR_LOG_TAIL", true),
		LogTailLines:       env.Int("DEBUGBAR_LOG_TAIL_LINES", 124),
		HideSecrets:        env.Bool("DEBUGBAR_HIDE_SECRETS", false),
		Masked:             list(env, "DEBUGBAR_MASKED"),
		ViewExclude:        list(env, "DEBUGBAR_VIEW_EXCLUDE"),
		SlowQueryMS:        env.Int("DEBUGBAR_SLOW_QUERY_MS", 100),
		OnlySlowQueries:    env.Bool("DEBUGBAR_ONLY_SLOW_QUERIES", false),
		Backtrace:          env.Bool("DEBUGBAR_BACKTRACE", true),
		BacktraceFrames:    max(env.Int("DEBUGBAR_BACKTRACE_FRAMES", 5), 1),
		BacktraceExclude:   list(env, "DEBUGBAR_BACKTRACE_EXCLUDE"),
		QueryExcludePaths:  list(env, "DEBUGBAR_QUERY_EXCLUDE_PATHS"),
		QuerySoftLimit:     env.Int("DEBUGBAR_QUERY_SOFT_LIMIT", 100),
		QueryHardLimit:     env.Int("DEBUGBAR_QUERY_HARD_LIMIT", 500),
		Explain:            env.Bool("DEBUGBAR_EXPLAIN", true),
		TimelineQueries:    env.Bool("DEBUGBAR_TIMELINE_QUERIES", true),
		ShowQueryResult:    env.Bool("DEBUGBAR_SHOW_QUERY_RESULT", true),
		StorageDriver:      env.String("DEBUGBAR_STORAGE", "file"),
		StoragePath:        env.String("DEBUGBAR_STORAGE_PATH", app.App.StoragePath("debugbar")),
		History:            max(env.Int("DEBUGBAR_HISTORY", 200), 1),
		HistoryHours:       env.Int("DEBUGBAR_HISTORY_HOURS", 72),
	}
	if _, set := env.Lookup("DEBUGBAR_OPEN_STORAGE"); set {
		cfg.OpenStorage = ptr(env.Bool("DEBUGBAR_OPEN_STORAGE", false))
	}

	return cfg
}

func list(env *config.Env, name string) []string {
	var values []string
	for value := range strings.SplitSeq(env.String(name, ""), ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}

	return values
}

func (c Config) excludesView(name string) bool {
	return slices.ContainsFunc(c.ViewExclude, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
}

func (c Config) masks(name string) bool {
	return namedIn(c.Masked, name) || c.HideSecrets && namedIn(alwaysMasked, name)
}

func (c Config) masksField(name string) bool {
	return c.masks(name) || c.HideSecrets && namedIn(maskedFields, name)
}

func (c Config) maskQuery(link string) string {
	rest, fragment, hasFragment := strings.Cut(link, "#")
	path, query, found := strings.Cut(rest, "?")
	if !found {
		return link
	}
	parameters := strings.Split(query, "&")
	for i, parameter := range parameters {
		name, _, valued := strings.Cut(parameter, "=")
		decoded, err := url.QueryUnescape(name)
		if err != nil {
			decoded = name
		}
		if valued && c.masksField(decoded) {
			parameters[i] = name + "=" + mask
		}
	}
	masked := path + "?" + strings.Join(parameters, "&")
	if hasFragment {
		masked += "#" + fragment
	}

	return masked
}

func (c Config) masksSessionKey(name string) bool {
	lower := strings.ToLower(name)

	return c.masks(name) || c.HideSecrets && slices.ContainsFunc(sessionSecretNames, func(secret string) bool { return strings.Contains(lower, secret) })
}

func (c Config) masksCookie(name string) bool {
	return c.masks(name) || c.HideSecrets && (strings.HasSuffix(name, "_session") || strings.EqualFold(name, "xsrf-token"))
}

func namedIn(names []string, name string) bool {
	return slices.ContainsFunc(names, func(candidate string) bool { return strings.EqualFold(candidate, name) })
}

func (c Config) editorRoot(root string) string {
	if c.RemoteSitesPath != "" && c.LocalSitesPath != "" {
		if rest, ok := strings.CutPrefix(root, c.RemoteSitesPath); ok {
			return c.LocalSitesPath + rest
		}
	}

	return root
}

func (c Config) allowsHistoryFrom(ip string) bool {
	if c.OpenStorage != nil {
		return *c.OpenStorage
	}

	return isLocal(ip)
}

func (c Config) allowsRecordFrom(ip string) bool {
	return (c.OpenStorage != nil && *c.OpenStorage) || isLocal(ip)
}

func isLocal(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()

	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast()
}
