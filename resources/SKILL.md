---
name: laravel-go-debugbar
description: Read what each request, command and job of a Laravel for Go app did (queries, logs, errors, timeline), and act on the notes that the developer pins to page elements in the browser. Use it to debug a request, a slow page, a query or an error, and whenever the developer mentions annotations or notes from the debugbar.
---

# Debugbar for Laravel for Go

Run each command from the app's root with `laravel <command>`, or `go run . <command>`. Add `--json` to get JSON, except on `debugbar:clear`, `debugbar:skills` and `debugbar:annotations:resolve`.

The commands read the debugbar's storage. They see the server's records only when `DEBUGBAR_STORAGE` is `file` (the default) or `database`, not `memory`.

## Annotations

The developer clicks an element in the browser and writes a note about what to change. Each note gives the element's selector, the component file that drew it, the page or view file, and the debugbar record of the page.

At the start of a session, start the watcher in the background and keep it running for the whole session:

```shell
laravel debugbar:annotations:watch
```

It prints every pending note when it starts, then each new note as soon as it is saved. Add `--json` to get one JSON object per line. `--interval 5s` reads the notes less often (the default is every second). For each note:

1. Read the files that it names: the component file first, then the page or view file. Find the element with the selector.
2. When the note is about data or behaviour, read the record of the page: `laravel debugbar:get <record>`.
3. Make the change.
4. Resolve the note: `laravel debugbar:annotations:resolve <annotation>`. Its marker leaves the page within a few seconds.

Resolve a note only when the change is done. When a note is unclear, ask the developer.

When you cannot keep a command running in the background, read the pending notes once:

```shell
laravel debugbar:annotations
laravel debugbar:annotations --all
```

`--all` adds the resolved notes. `debugbar:annotations:resolve all` resolves every pending note.

## Requests, commands and jobs

| Command | What it does |
| --- | --- |
| `debugbar:find` | Lists the records, newest first. Filter with `--uri "/users/*"`, `--method POST`, `--kind request`, `--kind command` or `--kind job`, `--ip`. `--issues` keeps the records with an exception or a failed status. `--limit` sets how many. |
| `debugbar:get <id>` | Shows one record: route, status, duration, queries, messages, exceptions. `latest` is the newest record. `--json` gives the whole record, with logs, timeline and view data. |
| `debugbar:queries <id>` | Lists the SQL of a record with its time, and flags slow and duplicate queries. `--explain` runs `EXPLAIN` on each `SELECT`. |
| `debugbar:clear` | Deletes every record. Run it only when the developer asks. |

To debug a request:

1. Make the request again, in the browser or with `curl -i`. The response has an `X-Debugbar-Id` header with the record's ID.
2. Read it: `laravel debugbar:get <id>`.
3. For a slow page, read the queries: `laravel debugbar:queries <id> --explain`. Look for duplicate queries first.
4. For an error, look at the exceptions and the messages of the record.

To find recent failures, run `laravel debugbar:find --issues`.

## This file

`laravel debugbar:skills` prints this file. To keep it as a skill:

```shell
mkdir -p .claude/skills/laravel-go-debugbar
laravel debugbar:skills > .claude/skills/laravel-go-debugbar/SKILL.md
```
