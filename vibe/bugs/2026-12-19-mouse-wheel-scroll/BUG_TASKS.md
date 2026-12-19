---
### BUG-001 · Write the regression test
- **Status**: `[x]` | **Depends on**: None | **Touches**: `main_test.go`

**What to do**: Write `TestScrollWheelMovesViewportAndClampsCursor`, calling the
not-yet-existing `(e *Editor) scrollWheel(delta, textHeight int)` directly. Must FAIL
(compile error: `scrollWheel` undefined) before the fix.

**Acceptance criteria**:
- [x] Test exists and clearly named
- [x] Test FAILS on current unfixed code — verified (compile error, expected: method
      doesn't exist yet)
- [x] Test isolates the exact failing behaviour

**⚠️ Boundaries**: Do not touch any non-test files in this task.
**Decisions**: > None.
---

### BUG-002 · Implement the fix
- **Status**: `[x]` | **Depends on**: BUG-001 | **Touches**: `main.go`
- **CODEBASE.md update**: No — logic only (per BUG_PLAN.md §8)

**What to do**: Add `wheelScrollLines` const, `scrollWheel` method, and the two new
`WheelUp`/`WheelDown` dispatch branches, exactly as in BUG_PLAN.md §3.

**Acceptance criteria**:
- [x] Only `main.go` modified
- [x] Matches BUG_PLAN.md approach
- [x] Follows existing patterns — no new patterns introduced
- [x] No other behaviour changed
- [x] CODEBASE.md updated if structural change — n/a, none needed

**⚠️ Boundaries**: Ask first before files not in BUG_PLAN.md · never refactor unrelated code
**Decisions**: > None.
---

### BUG-003 · Verify fix and run full suite
- **Status**: `[x]` | **Depends on**: BUG-002 | **Touches**: none

**What to do**:
1. Run the regression test — must now pass
2. Run full test suite — all pre-existing tests must still pass
3. Run linter (`go vet`) — no new errors

**Acceptance criteria**:
- [x] Regression test passes
- [x] All pre-existing tests pass — no regressions
- [x] Linter clean

**Decisions**: > None.
---

### BUG-004 · Update docs
- **Status**: `[x]` | **Depends on**: BUG-003
- **Touches**: `vibe/TASKS.md`, `vibe/DECISIONS.md`, `CLAUDE.md` (clear active bug), `README.md`

**What to do**:
1. No inline comments describing *buggy* behaviour existed to correct (the gap was
   an absence, not a wrong comment).
2. CODEBASE.md / ARCHITECTURE.md: not needed (per BUG_PLAN.md §8/§9).
3. `README.md`'s key-bindings/mouse table gets the wheel behaviour added, per
   `AGENTS.md:157`'s "keep README in sync" rule.

**Acceptance criteria**:
- [x] CODEBASE.md updated if fix changed structure — n/a
- [x] ARCHITECTURE.md updated if fix revealed a pattern — n/a
- [x] README.md mouse table mentions wheel scrolling

**Decisions**: > None.
---

---
#### Bug Fix Sign-off: Mouse wheel scrolling does nothing
- [x] Regression test written, named clearly, passes after fix
- [x] Full test suite green — no regressions
- [x] Linter clean
- [x] No files outside BUG_PLAN.md scope modified (main.go + main_test.go + docs)
- [x] CODEBASE.md updated if fix changed structure — n/a
- [x] ARCHITECTURE.md updated if fix revealed a pattern — n/a
- [x] DECISIONS.md updated
- [x] Doc commits separate from code commits
---
