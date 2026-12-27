# Settings

Set these in `.env`. [Back to the README](../README.md)

## General

| Variable | Default | What it does |
| --- | --- | --- |
| `DEBUGBAR_ENABLED` | unset | Turns the bar on or off, whatever the environment. |
| `DEBUGBAR_FORCE_ALLOW_ENABLE` | `false` | Sets the bar up but leaves it off, so a request can turn it on with `debugbar.Enable(r)`. |
| `DEBUGBAR_INJECT` | `true` | Adds the bar to HTML pages. When `false`, requests are still recorded. |
| `DEBUGBAR_ROUTE_PREFIX` | `_debugbar` | The path prefix of the bar's endpoints. |
| `DEBUGBAR_ROUTE_DOMAIN` | unset | Serves the bar's endpoints on this domain only. |
| `DEBUGBAR_EXCEPT` | empty | Paths that are never recorded, separated by commas. `*` matches anything, as in `/horizon*`. |
| `DEBUGBAR_EDITOR` | `vscode` | The editor that file links open: `vscode`, `cursor`, `phpstorm`, `zed`, `sublime` or `none`. |
| `DEBUGBAR_REMOTE_SITES_PATH`, `DEBUGBAR_LOCAL_SITES_PATH` | unset | Maps the application's path in a container or VM to the path on your machine, for editor links. |
| `DEBUGBAR_SERVER_TIMING` | `true` | Adds a `Server-Timing` header with the request and database time. |
| `DEBUGBAR_CLOCKWORK` | `true` | Adds Clockwork headers and serves `/__clockwork/{id}` for the Clockwork browser extension. |

## What is collected

| Variable | Default | What it does |
| --- | --- | --- |
| `DEBUGBAR_DISABLED_COLLECTORS` | empty | Collectors to leave out, separated by commas: `queries`, `messages`, `timeline`, `headers`, `cookies`, `session`, `user`, `body`, `environment`, `memory`, `route`, `inertia`, `cache`, `mail`, `views`, `http`, `exceptions`. |
| `DEBUGBAR_COLLECT_HEADERS` | `true` | Records request and response headers. |
| `DEBUGBAR_COLLECT_BODY` | `true` | Records JSON and form request bodies up to 64 KB. |
| `DEBUGBAR_COLLECT_INERTIA_PROPS` | `true` | Records the props of Inertia pages. |
| `DEBUGBAR_COLLECT_SESSION` | `true` | Records the session data. |
| `DEBUGBAR_COLLECT_USER` | `true` | Records the signed-in user's ID, or that the visitor is a guest. |
| `DEBUGBAR_COLLECT_CONFIG` | `true` | Lets the bar show the configuration, with secrets masked. |
| `DEBUGBAR_LOG_TAIL` | `true` | Lets the bar show the end of the newest daily log file. |
| `DEBUGBAR_LOG_TAIL_LINES` | `124` | How many log lines it shows. |
| `DEBUGBAR_HIDE_SECRETS` | `false` | Masks passwords, tokens, two-factor secrets, session cookies and the authorization, cookie and CSRF headers. This covers the request body, session, view data, Inertia props and the query parameters of stored URLs (request URI, `Referer`, `Location`, intended URL, annotations). Every field named `code` or `setup` is masked too, because two-factor pages use these names. By default, the bar shows them. API keys in AI calls and secrets in the configuration are always masked. |
| `DEBUGBAR_MASKED` | empty | Header, cookie, body, session, view data, Inertia prop and query parameter names that are always masked, separated by commas. |
| `DEBUGBAR_VIEW_EXCLUDE` | empty | View names to leave out, by prefix. |

## Queries

| Variable | Default | What it does |
| --- | --- | --- |
| `DEBUGBAR_SLOW_QUERY_MS` | `100` | Queries at or above this time are marked slow. |
| `DEBUGBAR_ONLY_SLOW_QUERIES` | `false` | Keeps only the slow queries. |
| `DEBUGBAR_BACKTRACE` | `true` | Keeps several application lines that led to each query. |
| `DEBUGBAR_BACKTRACE_FRAMES` | `5` | How many application lines it keeps per query. |
| `DEBUGBAR_BACKTRACE_EXCLUDE` | empty | Paths to skip in backtraces, by prefix. |
| `DEBUGBAR_QUERY_EXCLUDE_PATHS` | empty | Queries from these paths are counted but not listed. |
| `DEBUGBAR_QUERY_SOFT_LIMIT` | `100` | After this many queries, later ones have no backtrace. |
| `DEBUGBAR_QUERY_HARD_LIMIT` | `500` | After this many queries, later ones are only counted. |
| `DEBUGBAR_EXPLAIN` | `true` | Lets the bar run `EXPLAIN` on a `SELECT`, on PostgreSQL, MySQL, MariaDB and SQLite. On MySQL and MariaDB, each placeholder is replaced by `1`, and the plan says so. |
| `DEBUGBAR_TIMELINE_QUERIES` | `true` | Shows each query as a bar in the timeline. |
| `DEBUGBAR_SHOW_QUERY_RESULT` | `true` | Lets the bar run a `SELECT` without placeholders again and show its first 100 rows. |

## Storage

| Variable | Default | What it does |
| --- | --- | --- |
| `DEBUGBAR_STORAGE` | `file` | Where records are kept: `file`, `memory` or `database`. File and database storage keep records across restarts and let commands add theirs. `database` adds migrations for the `debugbar_records` and `debugbar_annotations` tables, so run `laravel migrate` after you turn it on. |
| `DEBUGBAR_STORAGE_PATH` | `storage/debugbar` | The folder for file storage. |
| `DEBUGBAR_HISTORY` | `200` | How many records are kept. Older ones are deleted. |
| `DEBUGBAR_HISTORY_HOURS` | `72` | Records older than this are deleted. `0` keeps them until the count limit removes them. |
| `DEBUGBAR_OPEN_STORAGE` | unset | Who may read the history. Unset allows only local and private addresses, `true` allows everyone, and `false` turns the history list off. |

## In code

`debugbar.New` takes functions that change the settings after they are read from the environment. Use them for what an environment variable cannot hold:

```go
debugbar.New(func(cfg *debugbar.Config) {
	cfg.Storage = myStorage                                // any debugbar.Storage
	cfg.RouteMiddleware = []web.Middleware{RequireAdmin{}} // runs on the bar's endpoints
	cfg.Collectors = []debugbar.Collector{SlowRequests{}}  // tabs of your own
})
```

A storage of your own keeps annotations only if it also implements `debugbar.AnnotationStorage`. Without it, the bar hides the Annotate button and the annotation commands stop with an error.
