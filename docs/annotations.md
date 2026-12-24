# Annotations

[Back to the README](../README.md)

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
