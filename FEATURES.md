# Features

Checked against Laravel for Go v0.7.0.

Status:

- **done**: works in this package.
- **partial**: works, but with less detail than it could have.
- **blocked**: Laravel for Go does not give a package the data. It needs a framework change.
- **planned**: not built yet. The note says what to build.

The Issue column links the issue that tracks the missing part.

## Bar, requests and history

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Toolbar, tabs, themes, docking, settings | done | one `debugbar.js` file, with its CSS inside, from laravel-debugbar-ui | |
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
| Timeline as a trace view | done | name column beside the bars at every width, drag to resize (160px to half the bar, remembered), bars scroll sideways, zoom to 8x, round time marks, duration by its bar or at the edge when off-screen, self time, slowest badge, collapsible tree, an icon per kind, click to select a row | |
| Request phases on the timeline | done | Middleware before and after, and Handler with the middleware inside it; the handler phase also holds middleware the app adds after the package's, such as `m.Web.Append` or `m.API.Append`; records from older versions have none | |
| Mail, notification, broadcast and cache with their driver on the timeline, dots for entries without a duration | done | SMS, Slack and the log broadcast driver | |
| Stack trace of exceptions | partial | panics only: the framework logs `stack` for a panic, not for a returned error | [#7](https://github.com/eznix86/laravel-go-debugbar/issues/7) |
| Boot phases | blocked | | [#10](https://github.com/eznix86/laravel-go-debugbar/issues/10) |

## AI

| Feature | Status | Notes | Issue |
|---|---|---|---|
| Agent runs, model calls and tool calls on the timeline, with tokens | done | nested by who called whom | |
| AI tab: totals, then each run with its steps and tools | done | shown only when the request used AI | |
| Embeddings, classification, images, audio, transcription | done | one row each, with counts, sizes and cache hits | |
| Prompts, answers, tool arguments and tool results | done | stored only for agents that use `debugbar.AI()`; API keys are masked, attachments show their type only, and a text over 10,000 characters is cut | |
| AI runs inside queued jobs | blocked | nothing inside a job is collected yet | |

## Route, views, Inertia

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| URI pattern, method, handler | done | `r.Route()` | |
| Route name | done | `route_name` | |
| Middleware list | done | | |
| Handler file and line | blocked | the framework gives the handler's name only | [#11](https://github.com/eznix86/laravel-go-debugbar/issues/11) |
| View rendered with `web.View`, its file | done | `r.RenderedView()`; on the timeline the page view has a duration. Views rendered to a string with `view.Render` are listed with their name and call site but no duration, and the name is read from the source, so a built app without its source (such as `-trimpath`) or a name held in a variable shows `view.Render` | |
| View data and its parameter count | done | up to 64 KB; masked with `DEBUGBAR_HIDE_SECRETS` | |
| Inertia root view | partial | shown as `app` when `resources/views/app.html` exists | |
| Inertia component, props, page file | done | | |

## Request, session, auth

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Headers, cookies, body | done | masked with `DEBUGBAR_HIDE_SECRETS` | |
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
| Dispatched events and listeners | blocked | a listener for every event makes model saves run in a transaction, so this needs a framework hook that `HasListeners` ignores | [#16](https://github.com/eznix86/laravel-go-debugbar/issues/16) |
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
| Locale | partial | the Request tab shows the app locale. The request locale is missing: `lang.WithLocale` in a handler or in route middleware is not visible to the package | [#9](https://github.com/eznix86/laravel-go-debugbar/issues/9) |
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

## Annotations

Click an element on the page, write a note, and give it to an AI agent. Part of the bar in `debugbar.js`. It needs no extra dependency.

| Feature | Status | Note | Issue |
| --- | --- | --- | --- |
| Annotate button and element picker | done | hover highlights the element, click opens the note, Escape leaves | |
| CSS selector of the clicked element | done | id, then stable attributes, then `nth-of-type` | |
| Note popup and markers | done | numbered markers on pending annotations of the current page; a marker reopens its note to edit, resolve or delete; a marker follows its element by text when the page changes, and the tab says when the element is gone | |
| Annotation API | done | `GET`, `POST`, `PATCH`, `DELETE` on `/_debugbar/annotations`, local and private IPs only, like the history | |
| Annotation store | done | file, memory and database storage, through `debugbar.AnnotationStorage`; clearing the history keeps them; file storage locks the file, so the server and the CLI never lose a save | |
| Request ID of the clicked page | done | the latest Inertia visit, else the page load | |
| Page file from the request | done | Go view: `resources/views/<name>.html`; Inertia: `resources/js/pages/<Component>.*` | |
| Vue component file | done | Vue dev build | |
| React component file | done | React dev build: the file from the fiber's debug stack (React 19) or `_debugSource` (React 18) | |
| Svelte component file | done | Svelte dev build | |
| Annotations tab | done | list, resolve, reopen, copy, delete | |
| Copy as markdown | done | one annotation or all pending ones, the same text as the CLI | |
| `debugbar:annotations` | done | pending annotations as markdown, `--all` adds resolved ones, `--json` for JSON | |
| `debugbar:annotations:resolve <id>` | done | `all` resolves every pending one | |
| Live markers | done | the bar fetches the annotations when the tab comes back into view, and every 3 seconds while one is pending, so a resolve from the CLI removes its marker without a reload | |
| `debugbar:annotations:watch` | done | prints the pending annotations, then each new one as it is saved, until stopped; `--json` gives one line per annotation, `--interval` sets how often it reads | |
| `debugbar:skills` | done | prints a skill file that teaches an agent every command, and to keep the watcher running in the background | |
| Screenshot of the element | planned | `getDisplayMedia` asks for permission on each capture | |
