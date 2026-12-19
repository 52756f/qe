> **Estimated effort:** 4 tasks — S: 4 (<2hrs each) — approx. 2 hours total

---
### TASK-001 · Regression tests for redo
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#3
- **Dependencies**: None
- **Touches**: `main_test.go`

**What to do**: Write tests calling the not-yet-existing `applyRedo()` directly:
multi-level undo/redo round-trip, no-op on empty redo stack, a new edit clears the
redo stack, redo respects the undo cap when pushing back onto `undoStack`.

**Acceptance criteria**:
- [x] Tests exist, clearly named
- [x] Tests FAIL on current code — verified (compile error: `applyRedo` undefined)

**Self-verify**: Re-read FEATURE_SPEC.md#3. Every bullet has a covering assertion.
**Test requirement**: see "What to do".
**⚠️ Boundaries**: test file only.
**CODEBASE.md update?**: No — logic only.
**Architecture compliance**: n/a — tests only.

**Decisions**:
- None.
---

### TASK-002 · Implement redo
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#3, #8
- **Dependencies**: TASK-001
- **Touches**: `main.go`

**What to do**: Exactly FEATURE_PLAN.md §6 — `redoStack` field, `snapshotState`,
`pushUndoState`, updated `pushUndo`/`applyUndo`, new `applyRedo`, `KeyCtrlY` dispatch.

**Acceptance criteria**:
- [x] Only `main.go` modified
- [x] Matches FEATURE_PLAN.md §6/§7 exactly
- [x] No existing undo test's expected behaviour changed

**Self-verify**: Re-read FEATURE_SPEC.md#3. Every bullet now true.
**Test requirement**: TASK-001's tests pass.
**⚠️ Boundaries**: no files outside FEATURE_PLAN.md §1.
**CODEBASE.md update?**: No — logic only, CODEBASE.md updated separately in TASK-004.
**Architecture compliance**: pointer-receiver mutation, German comments, camelCase.

**Decisions**:
- None.
---

### TASK-003 · Verify and run full suite
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#10
- **Dependencies**: TASK-002
- **Touches**: none

**What to do**: Run new tests, full suite, `go build`, `go vet ./...`.

**Acceptance criteria**:
- [x] New tests pass
- [x] Full existing suite (64 tests) passes unchanged
- [x] `go vet` clean

**Self-verify**: n/a — verification task.
**Test requirement**: n/a.
**⚠️ Boundaries**: none — read-only task.
**CODEBASE.md update?**: No.
**Architecture compliance**: n/a.

**Decisions**:
- None.
---

### TASK-004 · Update docs
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#10
- **Dependencies**: TASK-003
- **Touches**: `README.md`, `vibe/SPEC.md`, `vibe/SPEC_INDEX.md`, `vibe/CODEBASE.md`

**What to do**: README key-bindings table gets a Ctrl+Y row. `SPEC.md`/`SPEC_INDEX.md`
Undo entries updated to say redo now exists. `CODEBASE.md` section 8 gains
`applyRedo`, section 6 gains `redoStack`, section 1's stale "19 tests" refreshed.

**Acceptance criteria**:
- [x] All four files updated

**Self-verify**: diff each file, confirm only the stated additions.
**Test requirement**: none — docs only.
**⚠️ Boundaries**: docs only, no code changes in this task.
**CODEBASE.md update?**: Yes — this task.
**Architecture compliance**: n/a.

**Decisions**:
- None.
---

---
#### Conformance: Redo
- [x] Ctrl+Y after Ctrl+Z restores the buffer/cursor exactly as before the undo
- [x] Ctrl+Y with an empty redo stack is a no-op
- [x] Any new destructive edit clears the redo stack
- [x] Multi-level undo/redo round-trips correctly
- [x] Redo respects the existing undo-stack cap, no new unbounded growth path
- [x] `dirty` flag after redo computed the same way `applyUndo` already does it
- [x] All new tests pass
- [x] All existing tests still pass
- [x] Linter (`go vet`) clean
- [x] No regressions in related features
- [x] CODEBASE.md updated
- [x] ARCHITECTURE.md update — not needed, no new pattern introduced
---
