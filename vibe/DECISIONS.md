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
