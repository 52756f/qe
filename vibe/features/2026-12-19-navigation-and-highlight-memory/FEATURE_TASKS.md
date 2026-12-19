# FEATURE_TASKS — Auto-Einrückung, Wortbewegung, Gehe zu Zeile, buildHighlights-Speicher

> **Estimated effort:** 4 tasks — S: 4 (<2hrs each) — approx. 2 hours total.
> Executed in one pass (per human instruction "mache alles auf einmal"); all tasks
> below are retroactively marked complete, consistent with the pattern used for the
> prior three fixes/features in this session.

---
### TASK-001 · Regression tests (RED) for all four items
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#3
- **Dependencies**: None
- **Touches**: `main_test.go`

**What to do**: Add 16 tests across four new sections: "Auto-Einrückung bei Enter"
(4 tests), "Wortbewegung (Ctrl+Left/Right)" (4 tests, plus a new `keyEventMod`
helper), "Gehe zu Zeile (Ctrl+L)" (4 tests), "buildHighlights: Token-Spannen statt
Pro-Rune-Styles" (4 tests). Confirm each group fails to compile/fails for the right
reason before implementing (no `leadingWhitespace`/word-boundary helpers/
`promptGoto`/`styleAt` exist yet).

**Acceptance criteria**:
- [x] All 16 tests exist and are correctly named
- [x] Confirmed RED: compile failure (`undefined: promptGoto`, `e.styleAt
      undefined`) or wrong cursor/line values for the first two groups

**Self-verify**: Re-read FEATURE_SPEC.md#3. All criteria have a corresponding test.
**Test requirement**: see above — 16 new tests.
**⚠️ Boundaries**: test-only changes in this task.
**CODEBASE.md update?**: No — test-only.
**Architecture compliance**: tests follow existing `newTestEditor`/`setLines`/
`assertLines`/`keyEvent` helper conventions exactly; `keyEventMod` added as a
minimal variant for modifier-bearing key events.

**Decisions**:
- None beyond what's in D-011.
---

### TASK-002 · Implementation (GREEN)
- **Status**: `[x]`
- **Size**: S (×4, one per item)
- **Spec ref**: FEATURE_SPEC.md#3, FEATURE_PLAN.md#6
- **Dependencies**: TASK-001
- **Touches**: `main.go`

**What to do**: Implement all four changes exactly as described in
FEATURE_PLAN.md#6 — `leadingWhitespace` + `KeyEnter` change; `isWordSpace`/
`nextWordBoundary`/`prevWordBoundary` + `KeyLeft`/`KeyRight` changes;
`promptGoto` + its three touch points (`main()`, `HandlePrompt`, `Draw`);
`styleSpan` + `styleAt` + rewritten `buildHighlights` + `drawLine` change.

**Acceptance criteria**:
- [x] All 16 new tests pass
- [x] Matches FEATURE_PLAN.md's described approach exactly
- [x] No other behavior changed

**Self-verify**: Re-read FEATURE_SPEC.md#3. All criteria pass.
**Test requirement**: the 16 tests from TASK-001, now green.
**⚠️ Boundaries**: only `main.go`, only the four described edit sites.
**CODEBASE.md update?**: Yes — done in TASK-004.
**Architecture compliance**: no new pattern; follows existing prompt/helper-function
conventions exactly (see FEATURE_PLAN.md#7).

**Decisions**:
- `nextWordBoundary`'s first implementation had the skip-whitespace/skip-word order
  reversed (copy-pasted from a forward-looking first draft without checking against
  the test); caught immediately by the RED→GREEN test run, fixed by swapping the two
  loops. No other deviations.
---

### TASK-003 · Full-suite verification
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#10
- **Dependencies**: TASK-002
- **Touches**: none (verification only)

**What to do**: `go build`, `go vet ./...`, `go test ./...` — all must be clean.

**Acceptance criteria**:
- [x] Build clean
- [x] `go vet ./...` clean (only pre-existing, unrelated `rangeint`/`stringscut`
      lint-style suggestions, same ones present before this feature)
- [x] All 88 tests pass

**Self-verify**: ran the exact command: `go build -o /tmp/qe-build-check . && go vet
./... && go test ./... && echo "ALL GREEN"` → `ALL GREEN`.
**Test requirement**: full suite, 88/88.
**⚠️ Boundaries**: no code changes in this task.
**CODEBASE.md update?**: No.
**Architecture compliance**: n/a (verification only).

**Decisions**:
- None.
---

### TASK-004 · Documentation updates
- **Status**: `[x]`
- **Size**: S
- **Spec ref**: FEATURE_SPEC.md#10
- **Dependencies**: TASK-003
- **Touches**: `README.md`, `vibe/SPEC.md`, `vibe/SPEC_INDEX.md`,
  `vibe/CODEBASE.md`, `vibe/DECISIONS.md`, `vibe/TASKS.md`,
  `vibe/graph/.graph-meta.json`, this feature kit

**What to do**: Update all docs per FEATURE_PLAN.md#11; write D-011 in
`vibe/DECISIONS.md`; update `vibe/TASKS.md` "Active work" and "What just happened";
bump `.graph-meta.json`.

**Acceptance criteria**:
- [x] `README.md` — Features list (3 new bullets) + Key Bindings table (3 new rows)
- [x] `vibe/SPEC.md` — "Text editing" and "Syntax highlighting" sections updated
- [x] `vibe/SPEC_INDEX.md` — rows 2 and 6 updated
- [x] `vibe/CODEBASE.md` — sections 1, 5, 6, 7, changelog updated
- [x] `vibe/DECISIONS.md` — D-011 written
- [x] `vibe/TASKS.md` — "Active work" and "What just happened" updated

**Self-verify**: re-read FEATURE_SPEC.md#10 conformance checklist, all ticked.
**Test requirement**: none (docs only).
**⚠️ Boundaries**: `vibe/ARCHITECTURE.md` intentionally not touched (no new
pattern).
**CODEBASE.md update?**: Yes — done in this task.
**Architecture compliance**: n/a (docs only).

**Decisions**:
- Bundled all four items into one feature folder/commit instead of four, per
  explicit human instruction — see D-011 "Why bundled" for the full rationale.
---

#### Conformance: Auto-Einrückung, Wortbewegung, Gehe zu Zeile, buildHighlights-Speicher
> Tick after every task. All items ✅ before feature is shippable.
- [x] Enter copies leading whitespace from before the cursor into the new line
- [x] Ctrl+Left/Right jump by word, line-local, composable with Shift
- [x] Ctrl+L go-to-line prompt validates range and digit-only input
- [x] `buildHighlights` stores coalesced spans, not one style per rune
- [x] All new tests pass (16)
- [x] All existing tests still pass (88/88 total)
- [x] Linter clean (`go vet ./...`)
- [x] No regressions in related features
- [x] `vibe/CODEBASE.md` updated for structural changes this feature introduced
- [x] `vibe/ARCHITECTURE.md` — no update needed, no new pattern established
- [x] `vibe/DESIGN_SYSTEM.md` — n/a, qe has no such file
