# Debugbar for Laravel for Go

[![Go Reference](https://pkg.go.dev/badge/github.com/eznix86/laravel-go-debugbar.svg)](https://pkg.go.dev/github.com/eznix86/laravel-go-debugbar)

![The Timeline tab, with an AI agent run, its model calls and its tools nested under the request](docs/timeline.png)

A debug bar for Laravel for Go. It shows what each request, command and job did, right in your browser. You can also pin notes to elements of a page for an AI agent to act on.

Looking for a debug bar for Laravel for Rust? See [laravel-rust-debugbar](https://github.com/eznix86/laravel-rust-debugbar).

![The debug bar open on the Queries tab, over the Laravel welcome page](docs/screenshot.png)

## Installation

Add the module. It needs Laravel for Go v0.5.0 or later:

```shell
go get github.com/eznix86/laravel-go-debugbar@v0.5.6
```

List the package in `bootstrap/app.go`:

```go
import debugbar "github.com/eznix86/laravel-go-debugbar"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{debugbar.New()},
		// ...
	}
}
```

The bar shows when `APP_DEBUG=true` and `APP_ENV` is not `production` or `testing`. Its history can only be read from local and private addresses unless you change `DEBUGBAR_OPEN_STORAGE`. Never turn it on in production.

## Settings

### General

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

### What is collected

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
| `DEBUGBAR_MASKED` | empty | More header, cookie, body and session names to mask, separated by commas. Passwords, tokens, cookies and CSRF headers are always masked. |
| `DEBUGBAR_VIEW_EXCLUDE` | empty | View names to leave out, by prefix. |

### Queries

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

### Storage

| Variable | Default | What it does |
| --- | --- | --- |
| `DEBUGBAR_STORAGE` | `file` | Where records are kept: `file`, `memory` or `database`. File and database storage keep records across restarts and let commands add theirs. `database` adds migrations for the `debugbar_records` and `debugbar_annotations` tables, so run `laravel migrate` after you turn it on. |
| `DEBUGBAR_STORAGE_PATH` | `storage/debugbar` | The folder for file storage. |
| `DEBUGBAR_HISTORY` | `200` | How many records are kept. Older ones are deleted. |
| `DEBUGBAR_HISTORY_HOURS` | `72` | Records older than this are deleted. `0` keeps them until the count limit removes them. |
| `DEBUGBAR_OPEN_STORAGE` | unset | Who may read the history. Unset allows only local and private addresses, `true` allows everyone, and `false` turns the history list off. |

### In code

`debugbar.New` takes functions that change the settings after they are read from the environment. Use them for what an environment variable cannot hold:

```go
debugbar.New(func(cfg *debugbar.Config) {
	cfg.Storage = myStorage                                // any debugbar.Storage
	cfg.RouteMiddleware = []web.Middleware{RequireAdmin{}} // runs on the bar's endpoints
	cfg.Collectors = []debugbar.Collector{SlowRequests{}}  // tabs of your own
})
```

A storage of your own keeps annotations only if it also implements `debugbar.AnnotationStorage`. Without it, the bar hides the Annotate button and the annotation commands stop with an error.

## Annotations

Annotations let you point at a part of the page and tell an AI agent what to change.

1. Press the Annotate button in the bar. Move the pointer over the page: the element under it is outlined.
2. Click an element, write a note, and save it. Press Escape to stop.
3. A numbered marker shows on the element. Click it to edit the note, resolve it or delete it. The Annotations tab lists every note.

Each note keeps the element's selector, the page and its debugbar record, and the files that drew it:

- a page rendered with `web.View`: its view file, such as `resources/views/home.html`;
- an Inertia page: its page file, such as `resources/js/pages/Users/Index.tsx`;
- a Vue, React or Svelte component: its name and file, read from the framework's development build.

Give the notes to an agent in one of these ways:

- **Copy.** "Copy pending as markdown" in the Annotations tab, or Copy on one note.
- **Read once.** The agent runs `laravel debugbar:annotations`, then `laravel debugbar:annotations:resolve <id>` when a change is done.
- **Watch.** The agent runs `laravel debugbar:annotations:watch` in the background. It prints each note as soon as you save it. The agent makes the change and resolves the note, and the marker leaves your page within a few seconds, with no reload.

`laravel debugbar:skills` prints a skill file that teaches an agent this loop. Save it where your agent reads skills, for example `.claude/skills/laravel-go-debugbar/SKILL.md`. The commands read the storage from another process, so they need file or database storage, not memory.

## Timeline

The Timeline tab keeps its names in a column on the left and its bars on the right at every size. Drag the column edge to resize it, and double click the edge to reset it. A request shows Middleware before, the Handler and Middleware after. The Handler row lists the route middleware that runs inside it. Middleware the app adds to the `web` or `api` group after the package runs inside the Handler row. Add it with `m.Web.Append` or `m.API.Append`.

## AI calls

The bar shows each agent run, model call and tool call, with its tokens and time. It does not store what was sent unless you ask. Add one line to an agent to store it:

```go
ai.Agent("orders").Use(debugbar.AI())
```

A model call then shows its instructions, the new messages, and its reasoning, answer and tool calls. A tool call shows its arguments and its result. Attachments show only their type. Keys such as `password` and `token` are masked at any depth, API keys are masked in text, and a text over 10,000 characters is cut. Agents without the line store nothing.

## Console

```shell
laravel debugbar:find --uri "/users/*" --kind request
laravel debugbar:find --issues
laravel debugbar:get latest
laravel debugbar:queries latest --explain
laravel debugbar:clear
laravel debugbar:annotations
laravel debugbar:annotations:resolve 1733390000000001
laravel debugbar:annotations:watch
laravel debugbar:skills
```

Each command takes `--json` for machine-readable output, except `debugbar:clear`, `debugbar:skills` and `debugbar:annotations:resolve`.

## In your code

Every line you log with `slog.InfoContext(r, ...)` during a request shows in the Messages tab with its file and line. The package also has these helpers. Each takes the request, or the `ctx` your code receives:

```go
debugbar.Dump(r, order)
debugbar.Message(r, "billing", "Invoice sent")
debugbar.AddError(r, err)

report, err := debugbar.Measure(r, "monthly report", buildReport)
rows, err := debugbar.Measure(r, "import", importUsers, "file", "users.csv")

debugbar.StartMeasure(r, "render")
debugbar.StopMeasure(r, "render")

debugbar.Collect(r, "payments", payment)
debugbar.Disable(r)
```

A custom collector adds its own tab to every record:

```go
type SlowRequests struct{}

func (SlowRequests) Name() string { return "slow requests" }

func (SlowRequests) Collect(rec *debugbar.Record) (any, bool) {
	return map[string]float64{"ms": rec.DurationMS}, rec.DurationMS > 500
}
```

## Limits

- Query values show as placeholders, such as `$1`. Laravel for Go never logs bound values, and the query listener that has the connection name is an application option, not a package one. Each query shows as on the `default` connection.
- Commands are recorded from the process's arguments, so `laravel users:import` is recorded but a command called from code inside another one is part of the caller's record.
- Queued jobs show their name, duration and outcome, but not their queries or log lines. A package cannot tell which job a log line belongs to yet.
- The Views tab shows the view a handler rendered with `web.View`, with its data. A view rendered to a string with `view.Render` is listed by name, without data or duration. When the name is not written in the call, the tab shows the line that rendered it. For an Inertia page, it shows the default root view `app`.
- Memory is the process's peak, not the request's own use.
- There is no Redis tab. Laravel for Go does not log Redis commands.
- Annotations find component files only in a framework's development build. Vue 2 is not supported.

[FEATURES.md](FEATURES.md) lists every feature and its state.

## The interface

The bar comes from [laravel-debugbar-ui](https://github.com/eznix86/laravel-debugbar-ui). It is one file, `resources/assets/debugbar.js`, with its CSS inside. `scripts/update-ui <version>` downloads a release, checks its checksum and replaces the file. The version in use is in `resources/ui-version`.

## License

MIT. See [LICENSE](LICENSE).
