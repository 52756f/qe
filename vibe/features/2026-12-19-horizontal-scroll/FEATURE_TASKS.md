# FEATURE_TASKS — Horizontal scrolling

> **Estimated effort:** 4 tasks — S: 3 (<2hrs), M: 1 (2-4hrs) — approx. 1.5 hours total

---
### TASK-001 · Regression tests (RED)
- **Status**: `[x]`
- **Size**: M
- **Spec ref**: FEATURE_SPEC.md#3
- **Dependencies**: None
- **Touches**: main_test.go

**What to do**: Add `TestDrawScrollsHorizontallyPastRightEdge`,
`TestDrawScrollsBackLeftWhenCursorMovesLeft` (via `newSimEditor` + `Draw()`), and
`TestDrawLineSkipsClusterStraddlingLeftEdge` (via direct `drawLine` call, since
`Draw()`'s own clamp would otherwise override a manually-set `scrollX`).

**Acceptance criteria**:
- [x] All three fail to compile (`e.scrollX` doesn't exist yet) — confirmed RED

**Self-verify**: Re-read FEATURE_SPEC.md#3. All three acceptance criteria that can be
tested at the `Draw()`/`drawLine` layer are covered.
**Test requirement**: compile failure citing `e.scrollX undefined`, confirmed via `go test`.
**⚠️ Boundaries**: test file only.
**CODEBASE.md update?**: No — test-only.
**Architecture compliance**: matches the existing `newSimEditor`/`TestDraw*` style exactly.

**Decisions**:
- None yet.
---

### TASK-002 · Implement scrollX (GREEN)
- **Status**: `[x]`
- **Size**: M
- **Spec ref**: FEATURE_SPEC.md#5
- **Dependencies**: TASK-001
- **Touches**: main.go

**What to do**: Exactly FEATURE_PLAN.md §6 — new `scrollX` field; `Draw()` gw moved up,
horizontal clamp added; `drawLine` rewritten relative to `scrollX`; mouse click `+scrollX`.

**Acceptance criteria**:
- [x] All three new tests pass
- [x] `go build` / `go vet` clean

**Self-verify**: Re-read FEATURE_SPEC.md#3. Every acceptance criterion testable at this
layer is met; `scrollX == 0` reproduces today's exact rendering (verified by the three
pre-existing `TestDraw*` tests staying green, unmodified).
**Test requirement**: the three TASK-001 tests, now passing.
**⚠️ Boundaries**: main.go only, no other files.
**CODEBASE.md update?**: Yes — done in TASK-004.
**Architecture compliance**: pointer-receiver mutation, German doc comments, mirrors
`scrollY`'s existing pattern.

**Decisions**:
- Grapheme cluster straddling the left edge: skip entirely (see D-010).
---

### TASK-003 · Verify
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#10
- **Dependencies**: TASK-002
- **Touches**: none

**What to do**: Run full suite + `go vet ./...`.

**Acceptance criteria**:
- [x] 72/72 tests pass (69 pre-existing + 3 new)
- [x] `go vet ./...` clean

**Self-verify**: confirmed via `go test ./... -v | grep -c "^--- PASS"` → 72.
**Test requirement**: full suite run.
**⚠️ Boundaries**: none — verification only.
**CODEBASE.md update?**: No.
**Architecture compliance**: n/a.

**Decisions**:
- None yet.
---

### TASK-004 · Update docs
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#10
- **Dependencies**: TASK-003
- **Touches**: README.md, vibe/SPEC.md, vibe/SPEC_INDEX.md, vibe/CODEBASE.md, CLAUDE.md,
  vibe/TASKS.md, vibe/DECISIONS.md

**What to do**: README feature bullet; SPEC.md "Line numbers and scrolling" section;
SPEC_INDEX.md row 8 + "Not implemented" footer; CODEBASE.md sections 1/6/7 + changelog;
CLAUDE.md Notes section; TASKS.md collapse + "What just happened"; DECISIONS.md D-010.

**Acceptance criteria**:
- [x] No doc still claims horizontal scrolling is absent/unimplemented
- [x] Test count refreshed everywhere it's quoted (69 → 72)

**Self-verify**: grepped for "horizontal" across vibe/ and CLAUDE.md — no stale
"not implemented" claims remain.
**Test requirement**: none — docs only.
**⚠️ Boundaries**: docs only, no code changes.
**CODEBASE.md update?**: Yes — this task.
**Architecture compliance**: n/a.

**Decisions**:
- None yet.
---

---
#### Conformance: Horizontal scrolling
> Tick after every task. All items ✅ before feature is shippable.
- [x] A line longer than the terminal's text width: cursor-follow scrolls right
- [x] Moving back left (Home/column 0) scrolls back to scrollX = 0
- [x] scrollX = 0 behaviour is pixel-for-pixel identical to before (pre-existing
      TestDraw* tests unmodified and still green)
- [x] A left-click on a horizontally-scrolled line maps to the correct rune position
      (code reviewed; no dedicated unit test — see D-010 note on main()'s untested
      mouse dispatch, a pre-existing gap)
- [x] A grapheme cluster that doesn't fully fit at either edge is skipped, not
      partially drawn
- [x] All new tests pass
- [x] All existing tests still pass (72/72)
- [x] Linter clean (`go vet`)
- [x] No regressions in related features
- [x] CODEBASE.md updated for structural changes this feature introduced
- [x] ARCHITECTURE.md updated if new patterns were established — n/a, no new pattern
- [x] DESIGN_SYSTEM.md updated — n/a, no design system in this project
---
