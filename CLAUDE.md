# CLAUDE.md — qe
> 📥 Onboarded via vibe-init on 2026-09-05.
> This project pre-dates the vibe-* framework. All prior decisions are untracked.
> From this point forward, all decisions are logged in vibe/DECISIONS.md.

---

## Project overview

**What it is:** A minimal terminal text editor written in Go — a single `main.go` file,
no sub-packages.
**Stack:** Go 1.25.5 + tcell/v2 (terminal I/O) + chroma/v2 (syntax highlighting) +
glippy (clipboard).
**Codebase scale:** 1 source file (~960 lines), no tests, no HTTP routes, no database.

---

## Commands

```bash
# Development
go run main.go

# Build
go build            # compile to ./qe binary
go build -o qe .    # explicit output name

# Test
go test ./...       # currently runs nothing — no tests exist yet

# Lint
go vet .            # not automated, run manually
```

There are no tests yet. Quit the running editor with `Ctrl+X`.

---

## Session startup — read in this order

Every agent session must read these files before writing any code:

1. `CLAUDE.md` (this file) — project context and rules
2. `vibe/CODEBASE.md` — what exists, where things live
3. `vibe/ARCHITECTURE.md` — patterns to follow, conventions to maintain
4. `vibe/SPEC_INDEX.md` — compressed feature map
5. `vibe/TASKS.md` — current work in progress

**If working on a feature:** also read `vibe/features/[date-slug]/FEATURE_TASKS.md`
**If fixing a bug:** also read `vibe/bugs/[date-slug]/BUG_TASKS.md`

`AGENTS.md` at the project root also carries a detailed architecture/style reference —
consult it alongside `vibe/ARCHITECTURE.md`.

Do not write code before completing this read sequence. Confirm the task before starting.

---

## Code style and conventions

**Files:** single `main.go`, no sub-packages expected.
**Functions:** camelCase (unexported) / PascalCase (exported) — e.g. `saveFile`, `HandleEvent`.
**Types:** PascalCase — e.g. `Editor`, `undoState`, `promptKind`.
**Constants:** camelCase, grouped in one `const` block — e.g. `tabWidth`, `maxUndoStates`.
**Comments:** written in **German** — this is a deliberate, consistent convention.
**Error handling:** explicit `if err != nil`; fatal init errors print to stderr and
`os.Exit(1)`; non-fatal errors returned or silently handled — no panics.
**Mutability:** all `Editor` methods use pointer receivers and mutate the struct directly.

Full detail in `vibe/ARCHITECTURE.md`.

---

## Architecture rules

- Everything lives in `package main` in `main.go` — no sub-packages. [Observed]
- Any text-buffer mutation must call `e.markChanged()` afterward (sets `dirty`,
  `hlDirty`, stamps `hlDebounce`).
- Any destructive text mutation must call `e.pushUndo()` first, except consecutive rune
  inserts, which share one undo snapshot via `e.lastWasRune`.
- Comments are written in German — keep this consistent when editing existing code.
- The README documents the full feature set and key bindings — keep it in sync when
  changing keyboard shortcuts.

Full detail in `vibe/ARCHITECTURE.md`.

---

## Clipboard

- `^C` copies selection (or current line) to the system clipboard via `glippy`, which
  transparently handles three cases: native X11/Wayland clipboard when a local display
  session exists; an automatic OSC 52 (`/dev/tty`) escape-sequence fallback — including
  correct tmux DCS-passthrough wrapping when `$TMUX` is set — when no display is
  available (the plain-SSH case); `main.go`'s own `wl-copy`/`xclip`/`xsel` shell
  fallback runs only if `glippy.Set()` still fails. `^V` reads back via `glippy.Get()` +
  `wl-paste`/`xclip -o`/`xsel -o`, falling back to the internal in-process clipboard if
  none succeed. See `vibe/reviews/2026-09-05-clipboard-remote-copy-review.md` for the
  full audit (verified empirically against `glippy` v1.2.0's actual source).
- **Known limits of the OSC 52 fallback** (not fixable from `main.go`, but worth
  knowing): payloads over ~75KB fail outright (no chunking) — e.g. Ctrl+A then Ctrl+C
  on a large file over plain SSH will silently not reach the local clipboard; tmux
  requires `set -g allow-passthrough on` for the sequence to escape to the outer
  terminal; and read-back (paste) has no OSC 52 equivalent — copy remote→local can
  work, paste local→remote generally cannot, over plain SSH. See RFX-CB-001,
  RFX-CB-003, RFX-CB-004 in the review above.
- **Mouse selection for terminal copy/paste**: qe captures mouse events (`EnableMouse`),
  so the terminal cannot select text normally. Use **Shift+drag** to let the terminal
  handle the selection instead.
- `QE_CLIPBOARD_SOCKET` (Perl/VTE embedding) is checked first in `writeClipboard`,
  ahead of `glippy` — restored 2026-09-05 after being dropped in an earlier
  in-progress refactor, confirmed intentional by the project owner. See
  `vibe/DECISIONS.md` D-005/D-006.

---

## Notes

- Scrolling follows the cursor on both axes (`scrollY` and `scrollX`) — no dedicated
  scroll keys, same as vertical scrolling always worked.
- Enter auto-indents (carries the leading whitespace before the cursor into the new
  line); Ctrl+Left/Right move by word (line-local); Ctrl+L opens a go-to-line prompt.
- Syntax highlighting styles are stored as per-line coalesced spans (`styleSpan`),
  looked up via `styleAt` — not one `tcell.Style` per rune of the buffer.
- Save As asks to confirm before overwriting an existing file that isn't the one
  already open (`promptSaveAsOverwrite`); re-saving the currently open file never
  prompts.
- Pressing Enter exactly at the buffer's end forces `hadFinalNewline = true`, so the
  new trailing blank line survives a save/reload round-trip.
- Tab on a non-empty active selection indents every touched line (keeps the selection
  active) instead of deleting it; an empty selection still falls through to a normal
  Tab insert.
- `writeFileAtomic` now reports (`nonAtomic bool`) when it had to fall back to a
  direct, non-atomic write (read-only directory); `saveFile` shows a status message
  when that happens.
- Saving the already-open file (Ctrl+S, or save-and-quit) first checks whether it
  changed on disk since load/save (`trySave`/`externallyModified`); if so, a
  confirmation prompt (`promptExternalChangeConfirm`) appears before overwriting it.
- Pasting from the OS clipboard (Ctrl+V, middle-click) no longer blocks the event
  loop: `requestClipboardPaste` reads it on a goroutine and posts a `pasteReadyEvent`
  (same mechanism as `redrawEvent`); `handleClipboardPasteReady` does the actual
  insert. Ctrl+V still pastes the internal clipboard synchronously when it's current.

---

## Session completion checklist

After every task — no exceptions:

- [ ] Code works and doesn't break existing functionality
- [ ] Follows naming conventions from ARCHITECTURE.md
- [ ] Error handling consistent with observed pattern
- [ ] `vibe/CODEBASE.md` updated if new file, route, schema, or pattern added
- [ ] `vibe/DECISIONS.md` updated if a decision was made (drift, tech choice, blocker)
- [ ] `vibe/TASKS.md` updated — "What just happened" and "What's next"
- [ ] `README.md` updated if key bindings changed
- [ ] If working a feature: `vibe/features/[slug]/FEATURE_TASKS.md` task marked done
- [ ] If fixing a bug: `vibe/bugs/[slug]/BUG_TASKS.md` task marked done

**The rule:** if something changed in the codebase, something changed in the docs.
If the docs aren't updated, the task isn't done.

---

## Active feature

[Managed by vibe-add-feature — do not edit manually]
<!-- ACTIVE FEATURE: none -->

---

## Active bug

[Managed by vibe-fix-bug — do not edit manually]
<!-- ACTIVE BUG: none -->

---

## No phase gates

This project was not built with the vibe-* framework.
There are no Phase 1 / Phase 2 / Phase 3 gates.

Use `review:` on demand — after completing a significant feature or before a release.
Use `feature:` and `bug:` to track all future work through the normal vibe-* workflow.

---

## What's untracked

All work done before 2026-09-05 is untracked (see `git log` for the real history).
`vibe/SPEC.md` is PROVISIONAL — verify before using `review:` as a correctness reference.
`vibe/DECISIONS.md` starts from today — prior decisions are unknown, except D-002 which
documents a discrepancy found during this onboarding.

When you encounter something in the code that doesn't match `vibe/ARCHITECTURE.md`
patterns, log it as a `discovery` type entry in `vibe/DECISIONS.md` rather than treating
it as drift. It may be intentional — you don't have the history to know.
