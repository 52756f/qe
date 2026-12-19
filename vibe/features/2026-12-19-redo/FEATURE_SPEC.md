# FEATURE_SPEC — Redo

> Note: qe has no DB, no API, no UI framework beyond the TUI itself — sections of
> the standard template that don't apply here (data model, endpoints, wireframes)
> are marked n/a rather than padded out.

## 1. Feature overview
Ctrl+Z currently discards the state it undoes — there's no way back. This feature
adds Ctrl+Y (redo), so stepping back through undo history and forward again works
like in any standard editor. From AUDIT_REPORT.md Befund Nr. 4 (schwerwiegend) and
the audit's Top-1 priorised missing feature.

## 2. User stories
- As a qe user, after pressing Ctrl+Z I can press Ctrl+Y to get the undone change back.
- As a qe user, I can alternate Ctrl+Z/Ctrl+Y repeatedly and end up exactly where I
  started, in either direction.
- As a qe user, once I make a *new* edit after undoing, Ctrl+Y no longer has anything
  to redo — the redo history is gone, same as every other editor.

## 3. Acceptance criteria
- [ ] Ctrl+Y after Ctrl+Z restores the buffer/cursor exactly as they were before the undo.
- [ ] Ctrl+Y with an empty redo stack (nothing undone yet, or redo already exhausted) is a no-op.
- [ ] Any new destructive edit (anything that calls `pushUndo`) clears the redo stack.
- [ ] Multiple consecutive Ctrl+Z then multiple consecutive Ctrl+Y round-trip correctly
      (not just one level).
- [ ] Redo respects the existing undo-stack cap (`maxUndoStates`/`maxUndoBytes`) when a
      redo pushes the pre-redo state back onto the undo stack — no new unbounded growth
      path. The redo stack itself needs no separate cap: it only ever holds items moved
      1:1 out of the already-capped undo stack, and is fully cleared on any new edit.
- [ ] `dirty` flag after a redo is computed the same way `applyUndo` already does it
      (hash-compare against `savedHash` if set, else "buffer non-empty").

## 4. Scope boundaries
**Included:** the redo stack itself, Ctrl+Y binding, interaction with the existing
undo cap/budget.
**Explicitly deferred:** no "redo count" indicator in the status bar, no configurable
key for redo, no persistence of undo/redo history across restarts — none of this was
asked for or implied by the audit finding.

## 5. Integration points
All in `main.go` (qe's only source file — see `vibe/CODEBASE.md` section 9):
- `Editor` struct (undo/redo state fields)
- `pushUndo`, `applyUndo`, `undoStateSize`, `dropOldestUndo` (existing undo machinery)
- `main()`'s global-key switch, `case tcell.KeyCtrlZ` (main.go:905) — add `KeyCtrlY` beside it
- `README.md` key-bindings table (`Ctrl+Z | Undo`) — add the Ctrl+Y row

## 6. New data model changes
n/a — no DB. In-memory only: new `Editor.redoStack []undoState` field (same type as
the existing `undoStack`).

## 7. New API endpoints
n/a — no API, this is a TUI keybinding.

## 8. Edge cases and error states
- Redo with nothing to redo: no-op, matches `applyUndo`'s existing no-op-on-empty-stack pattern.
- Undo stack at its cap when a redo pushes the pre-redo snapshot back onto it: must evict
  the oldest undo entry exactly as a normal edit would (reuse the existing cap logic, not
  a second copy of it).
- Alternating undo/redo many times must not leak memory or grow either stack beyond what
  a single `pushUndo`-capped history already allows (see acceptance criteria §3).

## 9. Non-functional requirements
None beyond what the existing undo system already satisfies (same O(n) deep-copy cost
per snapshot, same byte-budget enforcement). No security or mobile considerations — n/a
for a local terminal editor.

## 10. Conformance checklist
- [ ] All acceptance criteria in §3 met
- [ ] New tests pass; full existing suite (64 tests) still green
- [ ] `go vet ./...` clean
- [ ] README key-bindings table updated
- [ ] `vibe/SPEC.md`/`SPEC_INDEX.md` Undo entry updated to say redo now exists
