# Debugbar for Laravel for Go

[![Go Reference](https://pkg.go.dev/badge/github.com/eznix86/laravel-go-debugbar.svg)](https://pkg.go.dev/github.com/eznix86/laravel-go-debugbar)

See what each request, command and job of your app did, right in your browser: its queries, logs, errors, timeline and AI calls. Your AI agent can read the same data from the console, and act on notes that you pin to the page.

![The Timeline tab, with an AI agent run, its model calls and its tools nested under the request](docs/timeline.png)

## Set it up with your AI agent

Paste this into Claude Code, Cursor or another coding agent, in the folder of your app:

```text
Read https://raw.githubusercontent.com/eznix86/laravel-go-debugbar/main/llms.txt, then add the debug bar to this app. Open the main pages, and list each error, slow query and repeated query you find, with the file and line it comes from. Ask me before you fix anything.
```

Prefer to do it yourself? Follow the next section. Using Laravel for Rust? See [laravel-rust-debugbar](https://github.com/eznix86/laravel-rust-debugbar).

## Install

You need Laravel for Go v0.6.0 or later.

1. Add the module:

   ```shell
   go get github.com/eznix86/laravel-go-debugbar@v0.6.1
   ```

2. List the package in `bootstrap/app.go`:

   ```go
   import debugbar "github.com/eznix86/laravel-go-debugbar"

   func Options() laravel.Options {
   	return laravel.Options{
   		Packages: []laravel.Package{debugbar.New()},
   		// ...
   	}
   }
   ```

3. Run `laravel dev`, and open a page. The bar is at the bottom.

> [!WARNING]
> Never turn the bar on in production. It shows queries, session data and configuration. By default, it is on only when `APP_DEBUG=true` and `APP_ENV` is not `production` or `testing`, and only local and private addresses can read its history.

## What you see

![The debug bar open on the Queries tab, over the Laravel welcome page](docs/screenshot.png)

- **Queries:** the SQL, its time and the line of your code that ran it. Slow and repeated queries are marked, and `EXPLAIN` is one click away.
- **Timeline:** middleware, handler, queries, cache, HTTP calls, mail and views, nested in the order they ran.
- **AI:** each agent run, model call and tool call, with its tokens. [Show the input and output too](#ai-calls).
- **Messages and exceptions:** each log line and error, with its file and line.
- **And more:** request, session, views, Inertia props, cache, mail and log files. [FEATURES.md](FEATURES.md) lists every feature.

AJAX requests, console commands and queued jobs are recorded too. Pick them in the list at the top right of the bar.

## Work with your agent

**Let it read what happened.** Your agent uses these commands. You can too:

| Command | What it does |
| --- | --- |
| `laravel debugbar:find --issues` | Lists the records with an exception or a failed status. |
| `laravel debugbar:get latest` | Shows one record. Use an ID in place of `latest` for another one. |
| `laravel debugbar:queries latest --explain` | Lists the queries of a record, with their plans. |
| `laravel debugbar:clear` | Deletes every record. |

`debugbar:find` also takes filters, such as `--uri "/users/*"` and `--kind job`. Add `--json` to the first three for machine-readable output.

**Point at what to change.** Press Annotate in the bar, click an element and write a note. The note keeps the element, the file that drew it and the record of the page. Then give your agent this prompt:

```text
Run `laravel debugbar:annotations:watch` in the background. For each note it prints, make the change, then run `laravel debugbar:annotations:resolve <id>`. Ask me when a note is not clear.
```

The marker leaves your page when the note is resolved. [More about annotations](docs/annotations.md).

**Teach it once.** Save the skill file, and your agent knows all of this in each session:

```shell
mkdir -p .claude/skills/laravel-go-debugbar
laravel debugbar:skills > .claude/skills/laravel-go-debugbar/SKILL.md
```

## AI calls

The bar shows each agent run, model call and tool call, with its tokens and time. It does not store what was sent unless you ask. Add one line to an agent to store it:

```go
ai.Agent("orders").Use(debugbar.AI())
```

A model call then shows its instructions, the new messages, and its reasoning, answer and tool calls. A tool call shows its arguments and its result. Attachments show only their type. API keys are always masked, and a text over 10,000 characters is cut. Agents without the line store nothing.

## Add your own data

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

## Settings

The defaults work for most apps. These are the ones people change first, in `.env`:

| Variable | Default | What it does |
| --- | --- | --- |
| `DEBUGBAR_ENABLED` | unset | Turns the bar on or off, whatever the environment. |
| `DEBUGBAR_EDITOR` | `vscode` | The editor that file links open. |
| `DEBUGBAR_SLOW_QUERY_MS` | `100` | Queries at or above this time are marked slow. |
| `DEBUGBAR_EXCEPT` | empty | Paths that are never recorded, separated by commas. |
| `DEBUGBAR_HIDE_SECRETS` | `false` | Masks passwords, tokens, two-factor secrets and cookies. The bar shows them by default. |

[docs/settings.md](docs/settings.md) lists every setting, the storages, and how to protect the bar's endpoints.

## Limits

- Query values show as placeholders, such as `$1`. Laravel for Go never logs bound values, and the query listener that has the connection name is an application option, not a package one. Each query shows as on the `default` connection.
- Commands are recorded from the process's arguments, so `laravel users:import` is recorded but a command called from code inside another one is part of the caller's record.
- Queued jobs show their name, duration and outcome, but not their queries or log lines. A package cannot tell which job a log line belongs to yet.
- The Views tab shows the view a handler rendered with `web.View`, with its data. A view rendered to a string with `view.Render` is listed by name, without data or duration. When the name is not written in the call, the tab shows the line that rendered it. For an Inertia page, it shows the default root view `app`.
- Memory is the process's peak, not the request's own use.
- There is no Redis tab. Laravel for Go does not log Redis commands.
- Annotations find component files only in a framework's development build. Vue 2 is not supported.
- Middleware that the app adds to the `web` or `api` group after the package shows inside the Handler row of the timeline. Add it with `m.Web.Append` or `m.API.Append`.

## The interface

The bar comes from [laravel-debugbar-ui](https://github.com/eznix86/laravel-debugbar-ui). It is one file, `resources/assets/debugbar.js`, with its CSS inside. `scripts/update-ui <version>` downloads a release, checks its checksum and replaces the file. The version in use is in `resources/ui-version`.

## License

MIT. See [LICENSE](LICENSE).
