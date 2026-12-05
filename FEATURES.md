# Features

Checked against Laravel for Go v0.2.0.

Status:

- **done**: works in this package.
- **partial**: works, but with less detail than it could have.
- **blocked**: Laravel for Go does not give a package the data. It needs a framework change.

The Issue column links the issue that tracks the missing part.

## Bar, requests and history

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Toolbar, tabs, themes, docking, settings | done | the same `debugbar.js` and `debugbar.css` | |
| Inject before `</body>`, turn injection off | done | `DEBUGBAR_INJECT` | |
| Route prefix, domain, extra middleware | done | `DEBUGBAR_ROUTE_PREFIX`, `DEBUGBAR_ROUTE_DOMAIN`, `Config.RouteMiddleware` | |
| Capture XHR and fetch requests | done | `X-Debugbar-Id` | |
| Stacked data across redirects | done | `laravel_debugbar_stack` cookie | |
| Streamed responses and files | done | stored when the response ends, with the full duration, through `r.OnFinish` | |
| Browse, filter and clear the history | done | method, URI pattern, IP, kind | |
| History only from local and private IPs | done | `DEBUGBAR_OPEN_STORAGE` | |
| Server-Timing and Clockwork | done | `DEBUGBAR_SERVER_TIMING`, `DEBUGBAR_CLOCKWORK` | |

## Queries

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| SQL, time, slow flag, duplicates, repeated shapes | done | from the framework's `query` log line | |
| Application line that ran the query | done | the call stack at the log line | |
| Backtrace, excluded paths, soft and hard limits | done | | |
| Transactions | done | queries inside `db.Transaction` are recorded | |
| `EXPLAIN` and run the query again | done | PostgreSQL, MySQL, MariaDB, SQLite | |
| Connection name | partial | every query shows `default`: the log line has the dialect, not the connection | [#6](https://github.com/eznix86/laravel-go-debugbar/issues/6) |
| Bound values | blocked | Laravel for Go never logs them | [#2](https://github.com/eznix86/laravel-go-debugbar/issues/2) |
| Failed query count and error | blocked | the `query` log line has no error | [#3](https://github.com/eznix86/laravel-go-debugbar/issues/3), [#4](https://github.com/eznix86/laravel-go-debugbar/issues/4) |
| Row count | blocked | | [#5](https://github.com/eznix86/laravel-go-debugbar/issues/5) |

## Messages, timeline, exceptions

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| `slog` lines at every level, with file and line | done | grouped by the package that logged them | |
| `Dump`, `Message`, `Measure`, `StartMeasure`, `StopMeasure`, `AddError`, `Collect` | done | | |
| Reported errors with code around the line | done | | |
| Stack trace of exceptions | partial | panics only: the framework logs `stack` for a panic, not for a returned error | [#7](https://github.com/eznix86/laravel-go-debugbar/issues/7) |
| Boot phases | blocked | | [#10](https://github.com/eznix86/laravel-go-debugbar/issues/10) |

## Route, views, Inertia

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| URI pattern, method, handler | done | `r.Route()` | |
| Route name | done | `route_name` | |
| Middleware list | done | | |
| Handler file and line | blocked | the framework gives the handler's name only | [#11](https://github.com/eznix86/laravel-go-debugbar/issues/11) |
| View rendered with `web.View`, its file | done | `r.RenderedView()` | |
| View data and its parameter count | done | masked, up to 64 KB | |
| Inertia root view | partial | shown as `app` when `resources/views/app.html` exists | |
| Inertia component, props, page file | done | | |

## Request, session, auth

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Headers, cookies, body, masked | done | | |
| Session data | done | `DEBUGBAR_COLLECT_SESSION` | |
| Signed-in user | partial | the user ID from the session, or guest | |
| Guard name | blocked | | [#8](https://github.com/eznix86/laravel-go-debugbar/issues/8) |
| Gate and policy checks | blocked | no log line or event | [#12](https://github.com/eznix86/laravel-go-debugbar/issues/12) |

## Cache, mail, HTTP client, Redis

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Cache reads, writes and removals with key and store | done | | |
| Forget a key from the bar | done | | |
| Cache values and size | blocked | | [#13](https://github.com/eznix86/laravel-go-debugbar/issues/13) |
| Mail sent: mailer, id, mailable | done | | |
| Mail subject, recipients, body | blocked | not in the log line | [#14](https://github.com/eznix86/laravel-go-debugbar/issues/14) |
| HTTP client method, URL, status, time | done | | |
| HTTP client headers and bodies | blocked | | [#15](https://github.com/eznix86/laravel-go-debugbar/issues/15) |
| Redis commands | blocked | Laravel for Go does not log them | [#21](https://github.com/eznix86/laravel-go-debugbar/issues/21) |

## Events, jobs, models, feature flags

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Dispatched events and listeners | blocked | no log line or hook | [#16](https://github.com/eznix86/laravel-go-debugbar/issues/16) |
| Jobs dispatched in the request | blocked | no log line or hook | [#17](https://github.com/eznix86/laravel-go-debugbar/issues/17) |
| Model counts | blocked | | [#19](https://github.com/eznix86/laravel-go-debugbar/issues/19) |
| Feature flag checks | blocked | | [#20](https://github.com/eznix86/laravel-go-debugbar/issues/20) |

## Commands and jobs

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Console commands with queries, messages, exit code | done | from the process's arguments, so one command per process | |
| Queued jobs | partial | name, duration and outcome from `queue.JobProcessed`; a package cannot tell which job a log line belongs to | [#18](https://github.com/eznix86/laravel-go-debugbar/issues/18) |

## Config, environment, memory

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Framework and Go version, app, environment, debug, URL | done | | |
| Locale | blocked | the config has no locale | [#9](https://github.com/eznix86/laravel-go-debugbar/issues/9) |
| Config values, masked | done | `DEBUGBAR_COLLECT_CONFIG` | |
| Log file tail | done | `DEBUGBAR_LOG_TAIL`, the newest `storage/logs/laravel*.log` | |
| Peak memory | partial | the process's peak: Go has one heap for every request | [#22](https://github.com/eznix86/laravel-go-debugbar/issues/22) |

## Storage and CLI

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| File and memory storage | done | `DEBUGBAR_STORAGE=file` or `memory` | |
| Database storage | done | `DEBUGBAR_STORAGE=database` adds the `debugbar_records` migration | |
| Custom storage | done | `Config.Storage`, any `debugbar.Storage` | |
| Auto-prune | done | `DEBUGBAR_HISTORY`, `DEBUGBAR_HISTORY_HOURS` | |
| `debugbar:find`, `debugbar:get`, `debugbar:queries`, `debugbar:clear` | done | `--json` on each but `clear` | |
