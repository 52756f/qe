# FEATURE_PLAN — Redo

## 1. Impact map
Modify only: `main.go`, `main_test.go`, `README.md`, `vibe/SPEC.md`, `vibe/SPEC_INDEX.md`.
No new files — single-file project, no sub-packages (`vibe/ARCHITECTURE.md`: "Everything
lives in package main in main.go").

## 2. Files explicitly out of scope
Everything else: clipboard, search, syntax highlighting, selection, file I/O, mouse
handling (incl. the just-finished wheel-scroll fix) — none of it touches undo/redo.

## 3. DB migration plan
n/a — no DB.

## 4. Backend changes
n/a — no backend/API layer; see §6 below for the actual `main.go` changes.

## 5. Frontend changes
n/a in the web sense. The only "frontend" change is the new Ctrl+Y keybinding in
`main()`'s global-key switch (main.go, next to `case tcell.KeyCtrlZ:`, line ~905).

## 6. The actual change (main.go)
1. **`Editor` struct**: add `redoStack []undoState` next to the existing `undoStack`
   field (main.go:100).
2. **New helper** `(e *Editor) snapshotState() undoState`: factors out the deep-copy
   logic that `pushUndo` already does inline (main.go:331-335) — needed so both
   `pushUndo` and the new redo-stack push in `applyUndo` share it instead of
   duplicating the copy loop.
3. **New helper** `(e *Editor) pushUndoState(state undoState)`: factors out
   `pushUndo`'s existing cap/budget-eviction logic (main.go:336-344) so it can be
   reused by redo (pushing the pre-redo snapshot back onto `undoStack`) *without*
   also clearing `redoStack` — see §7 for why that distinction matters.
4. **`pushUndo` becomes**: `e.pushUndoState(e.snapshotState()); e.redoStack = nil`
   — same external behaviour as today, plus clearing the redo stack on every new
   edit (satisfies FEATURE_SPEC.md §3's "new edit clears redo").
5. **`applyUndo`**: add one line before it pops — `e.redoStack = append(e.redoStack,
   e.snapshotState())` — pushes the *current* (pre-undo) state onto `redoStack`
   before restoring the popped undo snapshot. Nothing else in `applyUndo` changes.
6. **New method `(e *Editor) applyRedo()`**, placed right after `applyUndo`:
   - No-op if `redoStack` is empty.
   - `e.pushUndoState(e.snapshotState())` — saves the current (pre-redo) state back
     onto `undoStack`, respecting the existing cap/budget (so a long undo/redo
     session still can't grow memory beyond what a normal edit session already
     allows).
   - Pop the last `redoStack` entry, restore `lines`/`cursorX`/`cursorY` from it.
   - `e.markChanged()`, then recompute `e.dirty` the exact same way `applyUndo`
     already does (hash-compare against `savedHash` if set, else `!bufferEmpty()`).
   - Clear `selActive`, `lastWasRune` — same cleanup `applyUndo` does.
7. **Dispatch**: add `case tcell.KeyCtrlY: editor.applyRedo()` next to
   `case tcell.KeyCtrlZ: editor.applyUndo()` (main.go:905).

## 7. Why `pushUndoState` is split out from `pushUndo`
`applyRedo` needs to push the pre-redo snapshot onto `undoStack` with the same
cap/budget enforcement `pushUndo` already has — but it must NOT trigger `pushUndo`'s
new redo-stack-clearing behaviour (step 4 above), or a redo would immediately wipe
out the very redo stack it's about to pop from, breaking multi-step redo. Splitting
the "append with cap enforcement" part out as `pushUndoState` lets both call sites
share the capping logic while only the real "new edit" path (`pushUndo` itself)
clears `redoStack`.

## 8. Conventions to follow
- `camelCase` method/field names, pointer receiver, direct mutation — matches
  `vibe/ARCHITECTURE.md` "State management" exactly.
- German doc comments on every new/changed function, matching project convention.
- No new error-handling pattern needed — this is pure in-memory state, no I/O.

## 9. Task breakdown
1. Regression tests for `applyRedo` (RED) — multi-level round-trip, no-op on empty,
   redo cleared by a new edit, cap respected when redo re-fills `undoStack`.
2. Implementation (GREEN) — struct field, `snapshotState`, `pushUndoState`, updated
   `pushUndo`, updated `applyUndo`, new `applyRedo`, dispatch case.
3. Verify — full suite green, `go vet` clean.
4. Docs — README key-bindings table, `vibe/SPEC.md`/`SPEC_INDEX.md` Undo entries.

## 10. Rollback plan
Single self-contained commit; `git revert` it. No migration, no data involved.

## 11. Testing strategy
New tests only (see Task 1). No existing test touches `undoStack`/`applyUndo`'s
*external* behaviour in a way the refactor changes — `pushUndo`'s and `applyUndo`'s
existing tests (`TestUndoBytesTrackedAndReleased`, `TestUndoByteBudgetEvictsOldest`,
`TestUndoRestoresDirtyFlag`, `TestUndoAfterSaveRestoresDirtyState`,
`TestUndoBackToSavedContentClearsDirty`, `TestNoopEditsDoNotPushUndo`,
`TestUndoGroupingResetsOnCursorMovement`) must all still pass unchanged, since
`pushUndo`'s and `applyUndo`'s observable behaviour is identical to today's except
for the one new line in each.

## 12. CODEBASE.md sections to update
Section 8 ("Undo" functional group) gains `applyRedo` to its function list and a
note that redo now exists. Section 6 (`Editor` fields table) gains `redoStack`.
Section 1 test count line gains an update (it currently says "19 tests", stale since
September — will be refreshed to the real current count while touching this section
anyway, per Step 1's "if significantly out of date, refresh relevant sections").
