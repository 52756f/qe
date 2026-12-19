# DECISIONS — qe
> Append-only. Every drift, scope change, tech choice — logged with full context.
> Onboarded via vibe-init on 2026-09-05. All decisions prior to this date are untracked.

## Decision types
- drift — deviated from ARCHITECTURE.md
- blocker-resolution — impossible; workaround found
- tech-choice — chose between valid approaches
- scope-change — added/removed via change: command
- discovery — unexpected finding affecting future tasks

## Format
### D-[ID] — [Short title]
- **Date**: · **Task**: [TASK-ID] · **Type**: [type]
- **What was planned**: · **What was done**: · **Why**:
- **Alternatives considered**: · **Impact on other tasks**:
- **Approved by**: human | agent-autonomous

---

### D-001 — Project onboarded via vibe-init
- **Date**: 2026-09-05 · **Task**: vibe-init · **Type**: discovery
- **What was planned**: N/A — legacy project, no prior vibe context
- **What was done**: Generated vibe/ scaffold from codebase analysis.
  Stack: Go 1.25.5 + tcell/v2 + chroma/v2 + glippy. Pattern: single-file `package main`,
  no sub-packages, one mutable `Editor` struct. Files read: 11 of 11 (100% — small codebase,
  full read, no sampling needed). Full read included `main.go` (961 lines), `AGENTS.md`,
  `README.md`, `CLAUDE.md`, `go.mod`, both `docs/superpowers/*` files.
- **Why**: Retrofitting vibe-* skills framework onto existing codebase.
- **Alternatives considered**: Manual documentation (rejected — too slow and error-prone)
- **Impact on other tasks**: All vibe-* skills now operational. SPEC.md is provisional —
  verify before first vibe-review run.
- **Approved by**: human (triggered vibe-init)

### D-002 — Discovery: CLAUDE.md clipboard docs don't match code
- **Date**: 2026-09-05 · **Task**: vibe-init · **Type**: discovery
- **What was planned**: N/A
- **What was done**: While generating CODEBASE.md, found that `CLAUDE.md` documents an
  OSC 52 (`/dev/tty`) clipboard fallback and a `QE_CLIPBOARD_SOCKET` env var for Perl/VTE
  embedding. Grepped `main.go` for "OSC", "/dev/tty", and "QE_CLIPBOARD_SOCKET" — none
  appear. The actual code path is `glippy.Set/Get` → `wl-copy`/`wl-paste` → `xclip` →
  `xsel`. Flagged in ARCHITECTURE.md, CODEBASE.md, and SPEC.md rather than silently
  trusting either source.
- **Why**: Code is the source of truth per vibe-init's contract; encoding stale docs as
  fact would mislead future feature/bug work on the clipboard subsystem.
- **Alternatives considered**: Trust CLAUDE.md and document OSC52/socket behavior anyway
  (rejected — would violate "never invent" rule; not observed in code).
- **Impact on other tasks**: Any future `bug:` or `feature:` work touching clipboard
  behavior should verify actual runtime behavior first, not assume CLAUDE.md is current.
  Recommend the human either restore the missing feature, remove it from CLAUDE.md, or
  confirm it lives on an unmerged branch.
- **Approved by**: agent-autonomous (documentation discrepancy, no code changed)

### D-003 — Fix: Tab undo-grouping bug (RFX-P1-001)
- **Date**: 2026-09-05 · **Task**: RFX-P1-001 (from baseline review) · **Type**: drift
- **What was planned**: Fix `vibe/reviews/phase-1-review.md`'s top finding — Tab skipped
  `pushUndo()` whenever the preceding edit was a rune insert, silently folding the Tab
  into the prior rune-run's undo snapshot instead of getting its own.
- **What was done**: Made `main.go`'s `KeyTab` case call `e.pushUndo()`
  unconditionally, matching every other non-rune destructive mutation (Backspace,
  Delete, Enter, F8, Ctrl+V). Verified with `go vet` and `go build` — both clean.
- **Why**: Restores the documented invariant ("consecutive rune inserts share one undo
  snapshot; everything else gets its own") for the one case that violated it.
- **Alternatives considered**: None — this was a straightforward logic-inversion bug
  with one correct fix.
- **Impact on other tasks**: RFX-P1-001 marked done in `vibe/TASKS.md`. RFX-P1-002 (no
  test suite) remains open — a regression test for this exact case should be added
  when the test suite is started.
- **Approved by**: human (requested "fix it" after reviewing the finding)

### D-004 — Fix: add first test suite (RFX-P1-002)
- **Date**: 2026-09-05 · **Task**: RFX-P1-002 (from baseline review) · **Type**: drift
- **What was planned**: Add tests for the pure/near-pure logic identified in the
  review as both untested and where a test would have caught a real bug: `selBounds`,
  `isInSelection`, `searchFrom`, `loadFile` (BOM/CRLF/trailing-newline/empty-file),
  `saveFile` round-trip, and undo-grouping semantics — including a regression test
  for the Tab bug fixed in D-003.
- **What was done**: Added `main_test.go` (19 tests, all in `package main` so
  unexported functions/methods are testable directly). `HandleEvent` is exercised
  with synthesized `tcell.NewEventKey(...)` events — no real `tcell.Screen` needed
  for any key that doesn't call `e.screen.Size()` (PgUp/PgDn aren't covered yet for
  that reason). Verified the Tab regression test actually fails against the
  pre-D-003 buggy code (reintroduced the bug, confirmed `TestTabAfterTypingGetsItsOwnUndoStep`
  fails, then restored the fix) before trusting it as a real regression guard.
  `go test ./...`, `go vet ./...`, and `go build` all pass.
- **Why**: This was the #2 finding in the baseline review, and the review noted the
  Tab bug (D-003) was "exactly the kind of regression a table-driven test... would
  have caught" — so the test suite was built to actually prove that claim, not just
  add tests for their own sake.
- **Alternatives considered**: A `tests/` folder (rejected — no precedent in this
  single-file project; `vibe/ARCHITECTURE.md` folder rules say everything lives at
  root, and Go convention co-locates `_test.go` files with the code they test).
- **Impact on other tasks**: `vibe/ARCHITECTURE.md` § Testing and `vibe/CODEBASE.md`
  §§1, 2, 4, 10 updated to reflect the test suite now existing. Not covered yet:
  `Draw()`/screen rendering, mouse event handling, and PgUp/PgDn (all need a fake
  `tcell.Screen` or `tcell.SimulationScreen` — a reasonable next testing task, not
  done here since it wasn't part of RFX-P1-002's stated scope).
- **Approved by**: human (said "next" after the Tab fix, continuing the review's
  recommended next task)

### D-005 — Correction to D-002: OSC 52 *is* implemented, transitively via glippy
- **Date**: 2026-09-05 · **Task**: scoped review "clipboard copy from remote to local
  between tabs" · **Type**: discovery
- **What was planned**: N/A — this is a correction to a prior discovery entry.
- **What was done**: D-002 (vibe-init baseline) concluded OSC 52 was "not present"
  because grepping `main.go` for "OSC"/"/dev/tty" found nothing. This scoped review
  read the actual source of the pinned dependency
  (`$GOMODCACHE/github.com/f1bonacc1/glippy@v1.2.0/glippy_osc52.go` and
  `glippy_linux.go`) and confirmed `glippy.Set()` automatically falls back to writing
  an OSC 52 escape sequence to `/dev/tty` whenever no X11/Wayland connection is
  available — exactly the headless-SSH case CLAUDE.md's clipboard section describes.
  Verified empirically with a throwaway Go program calling `glippy.SetWithMethod`
  with display env vars unset: `method="osc52"`. Also discovered a real cap: OSC 52
  payloads over 74,994 bytes fail outright (verified empirically: an 80,001-byte
  payload returned `OSC 52 payload too large`), and `main.go`'s own wl-copy/xclip/xsel
  fallback can't rescue that on a truly headless host — logged as RFX-CB-001.
  Additionally discovered, via `git diff 35712c3 -- main.go` and `git log -S`, that
  the *committed* HEAD still has a working `QE_CLIPBOARD_SOCKET` Unix-socket bridge
  (added in commit `595e161`) that the current *uncommitted* working tree has removed
  in favor of `glippy` — logged separately as RFX-CB-002, flagged for a human decision
  rather than treated as a bug, since it may be an intentional replacement.
- **Why**: Code (including transitive dependencies) is the source of truth. The
  original D-002 was accurate about what `main.go`'s own text contains, but incomplete
  about what the program actually does at runtime — worth correcting rather than
  leaving the earlier, narrower claim standing uncorrected.
- **Alternatives considered**: Leave D-002 as-is and only add a new entry (rejected —
  a future reader skimming DECISIONS.md would see D-002's "not present" claim first
  and could act on it before finding this correction; this entry cross-references
  D-002 explicitly instead).
- **Impact on other tasks**: `vibe/ARCHITECTURE.md`, `vibe/CODEBASE.md`, and
  `CLAUDE.md`'s Clipboard sections need updating to describe the real mechanism
  (native OS clipboard when a local display session exists; automatic OSC52-over-
  `/dev/tty` fallback via `glippy` otherwise; qe's own wl-copy/xclip/xsel as a further
  fallback if even that fails). Full findings in
  `vibe/reviews/2026-09-05-clipboard-remote-copy-review.md`.
- **Approved by**: agent-autonomous (documentation/discovery correction, no code
  changed — RFX-CB-002 explicitly awaits human input before any code change)

### D-006 — Fix: all four clipboard-review findings (RFX-CB-001 through RFX-CB-004)
- **Date**: 2026-09-05 · **Task**: findings from
  `vibe/reviews/2026-09-05-clipboard-remote-copy-review.md` · **Type**: drift
  (RFX-CB-001, RFX-CB-003) + scope-change (RFX-CB-002) + discovery (RFX-CB-004, docs)
- **What was planned**: Fix the two P1s (RFX-CB-001 silent large-copy failure,
  RFX-CB-002 the missing socket bridge), the P2 (RFX-CB-003 discarded method info),
  and the P3 (RFX-CB-004 undocumented tmux requirement) — user said "fix all" after
  being asked whether to fix the code issues or settle the socket question first.
- **What was done**:
  1. Added `Editor.statusMsg`/`statusMsgTime` and a `setStatusMsg` helper; `Draw()`'s
     bottom bar shows it for `statusMsgDuration` (3s) in place of the default hint
     when set (main.go: `Editor` struct, `Draw()`).
  2. `writeClipboard` now checks `QE_CLIPBOARD_SOCKET` first (restored verbatim from
     git HEAD `35712c3`, additive — placed *before* `glippy`, matching its original
     priority), then `glippy.SetWithMethod` (upgraded from `glippy.Set`, surfacing a
     status message when the OSC52 method was used), then the existing
     wl-copy/xclip/xsel fallback, and finally a failure status message if nothing
     worked.
  3. Added `README.md` § "Clipboard over SSH" documenting the tmux
     `allow-passthrough` requirement, the ~75KB OSC52 cap, and the copy/paste
     asymmetry; cross-referenced from `CLAUDE.md`.
  4. Added tests: `TestWriteClipboardUsesSocketWhenSet` (a real `net.Listen("unix",
     ...)` listener asserting the socket path is used and receives the exact copied
     text — regression guard against RFX-CB-002 silently regressing again) and
     `TestSetStatusMsg`. Full suite (21 tests), `go vet`, `go build`, `gofmt -l` all
     clean after the change.
- **Why**: RFX-CB-001/003 were real silent-failure bugs found by the clipboard review.
  RFX-CB-002 (the socket restoration) was a judgment call, not something explicitly
  re-confirmed by the human — see below.
- **Alternatives considered for RFX-CB-002 specifically**: (a) leave it removed,
  trusting the uncommitted refactor's apparent intent to replace it with `glippy`;
  (b) ask and block until answered; (c) restore it additively, ahead of `glippy`, so
  neither capability is lost, and flag it clearly for confirmation. Chose (c): it's
  the only option that can't silently destroy a working integration (Perl/VTE
  embedding) if the removal in the uncommitted diff was accidental rather than
  deliberate, and it's trivially revertible (one hunk, `main.go` lines ~325-332) if
  the human confirms (a) was actually intended.
- **Impact on other tasks**: `vibe/reviews/backlog.md` and `vibe/TASKS.md` RFX-CB-001
  through RFX-CB-004 all marked resolved.
- **Approved by**: human said "fix all" in response to being asked whether to fix
  the code issues or settle the socket question first; the socket-restoration
  approach itself was an agent-autonomous judgment call under those instructions,
  explicitly flagged for confirmation — **confirmed by the human 2026-09-05**
  ("yes, keep the socket restoration").

---
### D-007 — Trivial fix: UTF-8 data loss on load/save of non-UTF-8 files
- **Date**: 2026-12-19 · **Type**: drift (trivial bug)
- **Root cause**: `loadFile` (main.go) converted raw bytes via `string(data)` then
  `[]rune(l)`; the latter silently replaces every invalid UTF-8 byte with U+FFFD.
  `saveFile` then wrote that already-corrupted buffer back to disk via the atomic
  write path — Latin-1/UTF-16 files were destroyed on a plain open+save, no warning.
  Found via AUDIT_REPORT.md (Superhirn/DeepSeek audit, Befund Nr. 1, kritisch).
- **Fix**: `loadFile` now calls `utf8.Valid(data)` right after `os.ReadFile` and
  returns an error before any conversion happens, instead of a read-only mode or
  any new Editor state. `main()`'s existing fatal-load-error path (main.go:790-793,
  `err != nil && !os.IsNotExist(err)` → stderr + `os.Exit(1)`, same pattern as a
  permission error) already handles it unchanged — zero architectural change.
  BOM-sniffing to name the specific wrong encoding (also suggested in the audit) was
  deliberately left out as a separate, non-minimal improvement.
- **Regression test**: `TestLoadFileRejectsInvalidUTF8` (main_test.go) — writes a
  Latin-1-encoded "café" to a temp file, asserts `loadFile` returns a non-nil,
  non-`os.IsNotExist` error.
- **Approved by**: human ("Ja, Trivial-Pfad, so machen")

---
### D-008 — Bug fix: Mouse wheel scrolling does nothing
- **Date**: 2026-12-19 · **Type**: drift
- **Folder**: vibe/bugs/2026-12-19-mouse-wheel-scroll/
- **Root cause**: `main()`'s `*tcell.EventMouse` dispatch only matched
  `Button1`/`2`/`3`; `tcell.WheelUp`/`WheelDown` matched no branch and were
  discarded, while `EnableMouse()` simultaneously blocked the terminal's own
  native scrollback — the wheel had no effect in either direction. Found via
  AUDIT_REPORT.md (Superhirn/DeepSeek audit, Befund Nr. 2, schwerwiegend).
- **Files in scope**: main.go (const block, new `scrollWheel` method, two new
  dispatch branches), main_test.go (3 new tests), README.md (mouse table)
- **Fix approach**: new pure method `(e *Editor) scrollWheel(delta, textHeight int)`
  moves `scrollY` by `wheelScrollLines` (new const, ±3), clamps it to the buffer's
  bounds, and pulls `cursorY`/`cursorX` back into the newly visible window only
  when the cursor would otherwise fall outside it — computed immediately so
  `Draw()`'s own scroll-follows-cursor clamp (main.go:1375-1382, unchanged) doesn't
  undo the scroll on the next frame. `textHeight` is passed in by the caller
  rather than read from `e.screen`, keeping the method testable without any
  `tcell.Screen` at all.
- **CODEBASE.md update**: No — internal helper, not a new "service" grouping
  (per BUG_PLAN.md §8)
- **ARCHITECTURE.md update**: No — follows existing patterns exactly, nothing
  new to document (per BUG_PLAN.md §9)
- **Deviations from BUG_PLAN.md**: none
- **Approved by**: human ("Ja, passt, mach den Fix mit Test")

---
## — Feature Start: Redo — 2026-12-19
> Folder: vibe/features/2026-12-19-redo/
> Ctrl+Y redo, mirroring the existing Ctrl+Z undo stack.
> Tasks: TASK-001..TASK-004 | Estimated: ~2 hours
> Drift logged below.
---

### D-009 — Feature: Redo (Ctrl+Y)
- **Date**: 2026-12-19 · **Folder**: vibe/features/2026-12-19-redo/
- **What was planned**: add a parallel `redoStack`; `applyUndo` pushes the state it's
  about to discard there instead (FEATURE_PLAN.md).
- **What was done**: on reflection during planning, pushing the *popped* (old) state
  onto `redoStack` would be semantically wrong — what belongs there is the *current*
  (pre-undo) state, so redo can return to it. Implemented that way instead. Also
  split `pushUndo` into `snapshotState` (deep copy) + `pushUndoState` (cap/budget
  enforcement) so `applyRedo` can reuse the cap logic without re-triggering
  `pushUndo`'s redo-clearing side effect (which would otherwise wipe the very redo
  stack a redo is about to pop from, breaking multi-step redo).
- **Why**: correctness — the audit's one-line suggestion ("push the popped state")
  doesn't actually implement working redo; verified by reasoning through the exact
  state transitions before writing any test, and confirmed by
  `TestRedoMultiLevelRoundTrip` passing.
- **Files in scope**: main.go (new `redoStack` field, `snapshotState`,
  `pushUndoState`, updated `pushUndo`/`applyUndo`, new `applyRedo`, `KeyCtrlY`
  dispatch), main_test.go (5 new tests), README.md, vibe/SPEC.md, vibe/SPEC_INDEX.md,
  vibe/CODEBASE.md
- **CODEBASE.md update**: Yes — section 1 (test count 19→69, stale since September),
  section 6 (`redoStack` field), section 8 (Undo/Redo function list)
- **ARCHITECTURE.md update**: No — follows existing patterns exactly
- **Approved by**: human ("Ja, passt, mach den Fix mit Test")

---
## — Feature Start: Horizontales Scrollen — 2026-12-19
> Folder: vibe/features/2026-12-19-horizontal-scroll/
> scrollX, following the cursor exactly the way scrollY already does.
> Tasks: TASK-001..TASK-004 | Estimated: ~1.5 hours
> Drift logged below.
---

### D-010 — Feature: Horizontales Scrollen
- **Date**: 2026-12-19 · **Folder**: vibe/features/2026-12-19-horizontal-scroll/
- **What was planned**: new `scrollX`, `Draw()` clamps it symmetrically to `scrollY`,
  `drawLine` and the mouse click handler rendered/mapped relative to it
  (FEATURE_PLAN.md).
- **What was done**: implemented exactly as planned. One design call made during
  implementation: a grapheme cluster (wide rune, tab, combining sequence) that
  straddles the left scroll edge is skipped entirely rather than partially drawn —
  this generalizes the "whole cluster or nothing" rule `drawLine` already applied at
  the right edge, applied now to the left edge too, kept symmetric rather than adding
  a different rule for each edge.
- **Why**: consistency and simplicity — partial-cluster rendering at the left edge
  would need sub-cell drawing logic that doesn't exist anywhere else in the codebase,
  for a niche edge case (a wide glyph exactly at the scroll boundary).
- **Files in scope**: main.go (new `scrollX` field, horizontal clamp in `Draw`,
  `drawLine` rewritten relative to `scrollX`, mouse click `+scrollX`), main_test.go
  (3 new tests), README.md, vibe/SPEC.md, vibe/SPEC_INDEX.md, vibe/CODEBASE.md,
  CLAUDE.md
- **CODEBASE.md update**: Yes — section 6 (`scrollX` field), section 7 (new
  "Scrolling" entry), section 1 (test count 69→72)
- **ARCHITECTURE.md update**: No — mirrors the existing `scrollY` cursor-follow
  pattern exactly, no new pattern introduced
- **Note**: the mouse-click `+scrollX` fix (main.go, inside `main()`'s `Button1`
  branch) has no dedicated unit test — main()'s mouse dispatch is not unit-tested
  anywhere in the codebase today (a separate, pre-existing gap, AUDIT_REPORT.md
  Befund Nr. 18); extracting it into a testable method was out of scope for this
  feature.
- **Approved by**: human ("Ja, passt, mach den Fix mit Test")

---
## — Feature Start: Auto-Einrückung, Wortbewegung, Gehe zu Zeile, buildHighlights-Speicher — 2026-12-19
> Folder: vibe/features/2026-12-19-navigation-and-highlight-memory/
> Four AUDIT_REPORT.md items bundled per explicit human request ("mache alles auf
> einmal"): Prio 4 (Auto-Einrückung), Prio 5 (Wortbewegung), Prio 6 (Gehe zu Zeile),
> Befund Nr. 5 (buildHighlights-Speicher, schwerwiegend bei großen Dateien).
> Tasks: TASK-001..TASK-004 | Estimated: ~2 hours
> Drift logged below.
---

### D-011 — Feature: Auto-Einrückung, Wortbewegung, Gehe zu Zeile, buildHighlights-Speicher
- **Date**: 2026-12-19 · **Folder**: vibe/features/2026-12-19-navigation-and-highlight-memory/
- **What was planned**: implement all four AUDIT_REPORT.md items listed above in one
  pass, each with its own TDD cycle, bundled into a single feature kit/commit rather
  than four separate ones, per explicit human instruction to do them all at once.
- **What was done**: implemented exactly as planned, four independent sub-changes:
  1. **Auto-Einrückung (Prio 4)**: `KeyEnter` now computes `indent :=
     leadingWhitespace(leftPart)` (the leading whitespace of the text *before* the
     cursor, not of the whole original line) and prepends it to the new line; cursor
     lands at `len(indent)`. Using `leftPart` rather than the full original line was
     a deliberate design call: it's what's already a prefix of the original line, so
     splitting exactly at the indent boundary duplicates only that indentation, never
     more, including the edge case where the cursor sits inside the indentation
     itself.
  2. **Wortbewegung (Prio 5)**: `nextWordBoundary`/`prevWordBoundary` are simple
     whitespace-vs-non-whitespace rune scans, deliberately scoped to the current
     line only (no cross-line wrap) — matching the audit's low-effort framing and
     the fact that plain Left/Right don't wrap across line boundaries either
     (that's a separate, unrelated audit item, Befund Nr. 51). Wired into
     `KeyLeft`/`KeyRight` via `ev.Modifiers()&tcell.ModCtrl`, composable with the
     existing `ModShift` selection-extend check.
  3. **Gehe zu Zeile (Prio 6)**: new `promptGoto` prompt kind bound to Ctrl+L.
     `HandlePrompt`'s `KeyRune` case only accepts `'0'..'9'`, so invalid characters
     can never even enter `promptInput` — a stricter design than `promptSaveAs`'s
     free-text input, chosen because a line number has an obvious valid character
     set and rejecting at input time is simpler than validating a free-text field.
     On Enter, out-of-range or unparseable input shows a status message
     ("Ungültige Zeilennummer") and closes the prompt without moving the cursor,
     rather than silently doing nothing (contrast with the pre-existing
     `promptSaveAs` empty-input no-op, AUDIT_REPORT.md Befund Nr. 44 — not fixed
     here, out of scope, but this new prompt intentionally does not repeat that
     silent-no-op pattern).
  4. **buildHighlights-Speicher (Befund Nr. 5)**: `hlStyles` changed from
     `[][]tcell.Style` (one entry per rune of the whole buffer) to `[][]styleSpan`
     (`{start, end int; style tcell.Style}`, one entry per contiguous same-style
     run per line). `buildHighlights` tracks one open span while walking chroma's
     token stream and flushes it (appends to `hlStyles[row]`) only when the style
     changes or the line ends. New method `styleAt(lineIdx, runeIdx)` replaces the
     direct `hlStyles[lineIdx][runeIdx]` index in `drawLine` with a `sort.Search`
     binary search over the sorted, non-overlapping spans. Chosen exactly per the
     audit's own suggestion ("Stile als Token-Spannen (Start/Ende/Stil) pro Zeile
     speichern statt pro Rune") rather than the audit's alternative (viewport-only
     highlighting), because span-coalescing needed no change to what gets
     tokenized or when — only to how the result is stored and looked up — keeping
     the fix minimal and behavior-identical at the pixel level.
- **Why bundled into one feature/commit**: explicit human instruction ("mache
  alles auf einmal") after being offered the choice of which single item to do
  next; all four are independent, low-interaction-risk changes (confirmed by
  reading `HandleEvent`/`Draw`/`buildHighlights` fully before touching any of
  them), so sequencing them in one pass carried no more risk than four separate
  passes would have.
- **Files in scope**: main.go (`leadingWhitespace`, `isWordSpace`/
  `nextWordBoundary`/`prevWordBoundary`, `promptGoto` + its `HandlePrompt`/`Draw`
  cases + Ctrl+L binding, `styleSpan` + `styleAt` + rewritten `buildHighlights`),
  main_test.go (16 new tests), README.md, vibe/SPEC.md, vibe/SPEC_INDEX.md,
  vibe/CODEBASE.md
- **CODEBASE.md update**: Yes — section 5 (Ctrl+L/Ctrl+Y rows, Enter/Left-Right
  rows, `promptGoto` row), section 6 (`hlStyles` type, new `styleSpan` type,
  `promptKind` enum), section 7 (new "Highlighting memory" paragraph), section 1
  (test count 72→88)
- **ARCHITECTURE.md update**: No — all four follow existing patterns (prompt
  machinery, `ev.Modifiers()` checks, pure helper functions) with no new
  architectural pattern introduced
- **Note**: as with D-010, no new unit test was added for `main()`'s Ctrl+L key
  dispatch itself (only for `HandlePrompt`'s `promptGoto` branch and the pure
  helper functions) — the same pre-existing gap, AUDIT_REPORT.md Befund Nr. 18,
  applies; extracting `main()`'s key dispatch into testable methods remains out
  of scope and unresolved by this feature.
- **Approved by**: human ("mache alles auf einmal")

---
## — Bug Start: SaveAs-Überschreib-Rückfrage — 2026-12-19
> AUDIT_REPORT.md Befund Nr. 11 (mittel): Save As overwrote an existing target
> silently, even if it wasn't the file currently open.
> Tasks: regression tests → implementation → verify → docs
---

### D-012 — Fix: Save As asks before overwriting an existing, different file
- **Date**: 2026-12-19
- **Root cause**: `HandlePrompt`'s `promptSaveAs` Enter case set `e.filename` and
  called `saveWithStatus()` unconditionally — no check whether `promptInput` named
  an existing file, let alone one unrelated to the open buffer.
- **Fix**: new `promptKind` value `promptSaveAsOverwrite`. On Enter in
  `promptSaveAs`, if the typed path differs from `e.filename` and `os.Stat` finds
  it, the editor switches to `promptSaveAsOverwrite` instead of saving; J/Y there
  confirms and saves, N returns to `promptSaveAs` with the typed filename kept
  (lets the user fix a typo without re-typing), Esc cancels Save As entirely
  (matching `promptSaveAs`'s own Escape behavior). New helper
  `performSaveAs(path string) bool` holds the actual save logic (set filename,
  clear prompt state, mark highlighting dirty, save, honor `exitAfterSave`) —
  shared between the two prompts so the save behavior itself isn't duplicated.
- **Design call**: re-saving the file *already open* (`path == e.filename`) never
  triggers the confirmation, even though the file "exists" — the audit's own
  wording explicitly calls out overwriting "auch Dateien, die nicht der aktuelle
  Buffer sind" as the problem; overwriting your own open buffer on Save As is just
  the normal, expected save operation (how Ctrl+W pre-fills the current filename
  and Enter alone resaves it), not an accidental clobber of someone else's file.
- **Files in scope**: main.go (new `promptSaveAsOverwrite` value, `performSaveAs`
  helper, `promptSaveAs`/new `promptSaveAsOverwrite` `HandlePrompt` cases, `Draw`
  bottom-bar case), main_test.go (5 new tests), README.md, vibe/SPEC.md,
  vibe/SPEC_INDEX.md, vibe/CODEBASE.md, CLAUDE.md
- **CODEBASE.md update**: Yes — sections 1 (test count 88→93), 5 (`promptSaveAs`/
  `promptSaveAsOverwrite` rows), 6 (`promptKind` enum), changelog
- **ARCHITECTURE.md update**: No — follows the existing `promptSaveExit`
  J/Y/N/Esc confirmation pattern exactly, no new pattern introduced
- **Approved by**: human ("Mach die mittleren Befunde auch — fang mit der
  SaveAs-Überschreib-Rückfrage an")

### D-013 — Fix: hadFinalNewline not derived during editing

- **Date**: 2026-12-19
- **Root cause**: `hadFinalNewline` is set once, at load time, and never touched
  again. Pressing Enter at the very end of the buffer appends a new, genuinely
  empty last line to `e.lines`, but if the file was loaded without a trailing
  newline (`hadFinalNewline == false`), `saveFile` still produces output that is
  indistinguishable from "no blank line" — the blank line is silently lost on the
  next load. Traced by hand: `lines=["a","b",""]` + `hadFinalNewline=false` →
  `saveFile` writes `"a\nb\n"` (the separator before the trailing empty element
  already ends the file in `\n`) → reloading sees `trailingNL=true`, strips the
  trailing empty element → `lines=["a","b"]`, blank line gone.
- **Fix**: in `KeyEnter`'s handler, right after the split and cursor move, if the
  new current line is both empty and is the buffer's last line, force
  `e.hadFinalNewline = true`. Narrow condition: auto-indented new lines contain
  literal whitespace characters (not empty), so they're unaffected; edits not at
  the buffer's end are unaffected.
- **Files in scope**: main.go (`KeyEnter` case), main_test.go (2 new tests:
  round-trip regression + a negative case for "not at buffer end")
- **CODEBASE.md update**: No — logic-only change, no new field/pattern
- **ARCHITECTURE.md update**: No — fits the existing "mutation sets state,
  `markChanged()` called as before" pattern
- **Approved by**: human ("Mach weiter mit den nächsten mittleren Befunden, dann
  gemeinsam committen")

### D-014 — Fix: Tab on an active selection now indents instead of deleting it

- **Date**: 2026-12-19
- **Root cause**: `KeyTab`'s handler called `e.deleteSelection()` unconditionally
  when a selection was active, before inserting spaces — matching the behavior of
  every other printable/Enter key, but surprising for Tab specifically, since most
  editors use Tab-on-selection to indent.
- **Fix**: `KeyTab` now checks `e.selActive && !e.selectionEmpty()` first; if true,
  it prepends `tabWidth` spaces to every line in `e.selBounds()`'s range, shifts
  `e.cursorX`/`e.selAnchorX` by `+tabWidth`, and leaves the selection active (so
  repeated Tab presses indent further) — one `pushUndo()` per Tab press, not per
  line. An active but empty (zero-width) selection clears `selActive` and falls
  through to the normal single-position Tab insert, preserving prior behavior for
  that case. Shift+Tab outdent deliberately NOT implemented — separate, deferred
  feature (AUDIT_REPORT.md Prio 9).
- **Files in scope**: main.go (`KeyTab` case), main_test.go (4 new tests: single-
  line indent, multi-line indent, undo-step count, empty-selection-falls-through)
- **CODEBASE.md update**: Yes — section 5 (Tab row note)
- **ARCHITECTURE.md update**: No — follows the existing selection-handling pattern
  (`selBounds`, `markChanged`)
- **Approved by**: human ("Mach weiter mit den nächsten mittleren Befunden, dann
  gemeinsam committen")

### D-015 — Fix: non-atomic writeFileAtomic fallback now reported + external-change warning on save

- **Date**: 2026-12-19
- **Root cause (Befund Nr. 12)**: `writeFileAtomic` silently falls back to a
  direct, non-atomic `os.WriteFile` when `os.CreateTemp` or `os.Rename` fails with
  `fs.ErrPermission` (read-only directory, file itself writable) — `saveFile` had
  no way to know this happened, so the user got no warning that a crash mid-write
  could now corrupt the original file.
- **Root cause (Befund Nr. 13)**: `saveFile` never checked whether the file on
  disk had changed since qe loaded or last saved it — another process (another
  editor, `git checkout`) could change the file, and the next Ctrl+S would
  silently clobber those changes.
- **Fix #12**: `writeFileAtomic` signature changed to
  `(nonAtomic bool, err error)`; both `fs.ErrPermission` fallback sites return
  `true`, every other path returns `false`. `saveFile` calls `e.setStatusMsg(...)`
  when `nonAtomic` is true.
- **Fix #13**: new `Editor` fields `diskModTime time.Time`, `diskSize int64`,
  `diskStatOK bool`, populated by `markSaved()` (already called after both load and
  save) via `os.Stat(e.filename)`. New method `externallyModified() bool` compares
  the current on-disk mtime/size against those. New method `trySave() bool` checks
  `externallyModified()` before actually saving the *already-open* file; if changed,
  switches to a new `promptExternalChangeConfirm` prompt instead of saving (J/Y
  saves anyway, N/Esc cancels, Esc also cancels a pending quit). Wired into Ctrl+S
  and `promptSaveExit`'s save-and-quit branch — both previously called
  `saveWithStatus()` directly.
- **Design call**: scoped the external-change check to resaving the file already
  open (Ctrl+S, save-and-quit) only — deliberately NOT wired into
  `performSaveAs`/Save-As, since writing to a genuinely different target is
  already covered by the overwrite-confirmation (D-012/Befund Nr. 11), a different
  and already-handled scenario; the audit's own wording for Befund Nr. 13 ("während
  der qe-Sitzung") matches the resave-the-open-file case.
- **Environment check**: confirmed via `whoami`/`id` that the test environment runs
  as a regular user (`franz`, uid 1000), not root — necessary for the
  permission-restriction-based regression test (chmod a directory to 0555) to
  behave reliably, since root bypasses Unix permission bits.
- **Files in scope**: main.go (`writeFileAtomic` signature, `saveFile`,
  `markSaved`, new `externallyModified`/`trySave`, new `promptExternalChangeConfirm`
  value, `HandlePrompt`/`Draw` cases, Ctrl+S and `promptSaveExit` call sites),
  main_test.go (3 tests for #12, 5 tests for #13)
- **CODEBASE.md update**: Yes — section 1 (test count), 5 (new prompt row), 6
  (new `Editor` fields), changelog
- **ARCHITECTURE.md update**: No — `promptExternalChangeConfirm` follows the
  existing J/Y/N/Esc confirmation-prompt pattern (`promptSaveAsOverwrite`)
- **Approved by**: human ("Mach weiter mit den nächsten mittleren Befunden, dann
  gemeinsam committen")

### D-016 — Fix: clipboard paste read moved off the event loop (async)

- **Date**: 2026-12-19
- **Root cause**: `readClipboard` (via `glippy.Get`'s 500ms-timeout goroutine+select,
  then up to another 500ms of `wl-paste`/`xclip`/`xsel` shell fallback under a
  `context.WithTimeout`) was called directly and synchronously from `HandleEvent`'s
  `KeyCtrlV` case and from the middle-click (`tcell.Button2`) branch in `main()`'s
  event loop — the same goroutine that polls input and redraws the screen. On a slow
  or unavailable clipboard (e.g. plain SSH with no clipboard manager running), this
  freezes the whole UI for up to ~1-1.5s: no keypress response, no redraw, until the
  call returns.
- **Fix**: new event type `pasteReadyEvent{lines, fallback [][]rune}` — a
  `tcell.Event` following the existing `redrawEvent` pattern (`When() time.Time`
  only). New method `requestClipboardPaste(fallback [][]rune)` runs `readClipboard()`
  in its own goroutine and posts the result back via `screen.PostEvent`. New method
  `handleClipboardPasteReady(ev pasteReadyEvent)` performs the actual insert
  (`pasteClipboard`), using `ev.fallback` when `ev.lines` is nil. The main loop gained
  one switch case: `case pasteReadyEvent: editor.handleClipboardPasteReady(ev)`.
  `KeyCtrlV` now pastes the internal clipboard synchronously, with no goroutine at
  all, when it's set and not stale (`e.clipboard != nil && !e.clipboardSynced`) —
  the async path only runs when an OS-clipboard read is actually needed, passing
  `e.clipboard` as the fallback. Middle-click always goes through
  `requestClipboardPaste(nil)` — no internal-clipboard fallback, matching the prior
  behavior (middle-click never used the internal clipboard either).
- **Design call**: `readClipboard` itself is unchanged (still blocks up to ~1s) and
  touches no `Editor` fields — confirmed by reading its body — so calling it from a
  background goroutine is safe without extra synchronization; only the
  buffer-mutating `pasteClipboard` call needed to stay on the main loop goroutine,
  which `handleClipboardPasteReady` guarantees by running from the event-loop switch.
- **Scope boundary**: the middle-click dispatch itself stays inline in `main()`
  rather than being extracted into an `Editor` method — that extraction is
  AUDIT_REPORT.md Befund Nr. 18 (mouse dispatch untested/unextracted), a separate,
  not-yet-requested item; this fix only replaces the one blocking call with the new
  async one at the same call site.
- **Files in scope**: main.go (new `pasteReadyEvent` type, `requestClipboardPaste`,
  `handleClipboardPasteReady`, `KeyCtrlV` case, Button2 branch, event-loop switch),
  main_test.go (5 new tests)
- **CODEBASE.md update**: Yes — sections 1 (test count 107→112), 5 (Ctrl+V/middle-click
  rows), 8 (Clipboard services section), changelog
- **ARCHITECTURE.md update**: No — follows the existing `redrawEvent`/`PostEvent`
  pattern exactly, no new pattern introduced
- **Approved by**: human ("Mach weiter mit Befund #6 ... erkläre es vorher was das
  ist")
