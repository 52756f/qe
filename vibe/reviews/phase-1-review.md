# qe — Baseline Review

> This project has no phase structure (`CLAUDE.md` § No phase gates — legacy project onboarded
> via vibe-init on 2026-09-05). This is the **first review**, establishing a quality baseline
> for the whole codebase, saved as `phase-1-review.md` per the vibe-review file convention.

**Date:** 2026-09-05
**Scope:** Full codebase (1 source file, `main.go`, 961 lines — well under the 30-file
feature-by-feature threshold, reviewed as a single pass)
**Reference docs read:** `vibe/ARCHITECTURE.md`, `vibe/CODEBASE.md`, `vibe/SPEC.md`,
`vibe/DECISIONS.md`, `vibe/TASKS.md`, `vibe/reviews/backlog.md` (empty — first review),
`CLAUDE.md`, `AGENTS.md`. No `BRIEF.md` / `PLAN.md` exist (not applicable — legacy project).

---

## Step 0 — Automated checks

```
$ go vet ./...
(clean — exit 0)

$ go build -o /tmp/qe_review_build .
(clean — exit 0)

$ go test ./...
?   github.com/52756f/qe   [no test files]
(exit 0 — no failures, but no tests exist to run)

$ gofmt -l .
(no output — all files already formatted)
```

`govulncheck` is not installed in this environment — dependency vulnerability scanning
was **not run**. Recommend running `govulncheck ./...` before the next release; none of
`go.sum`'s pinned versions are unusually old, but this wasn't independently verified.

**No automated test runner produces P0/P1 findings here** — nothing failed, but "no
tests exist" is itself flagged as P1 below (see Step 8).

---

## Step 0A — Graph-assisted boundary pre-screening

`vibe/graph/DEPENDENCY_GRAPH.json` exists (built during vibe-init). It contains exactly
one file node (`main.go`) with zero internal imports/imported_by edges — there is only
one file, so no cross-concept import violations are structurally possible. Pre-screening
found **0 architecture-boundary violations**. Full manual read of `main.go` was still
performed (see Step 3+) since graph pre-screening cannot substitute for review on a
single-file codebase.

---

## Step 1 — Review scope

Single pass, full read of `main.go` (961 lines) plus its supporting docs. Treated as
foundation-integrity review (equivalent to a "Phase 1" review) since this is the first
review this codebase has ever had.

---

## Step 2 — Carryover check

No previous reviews exist. `vibe/reviews/backlog.md` is the empty placeholder written
by vibe-init. No carryover to check.

---

## Step 3 — Architecture drift detection

`vibe/ARCHITECTURE.md` was generated *from* this same code during vibe-init, so by
construction there is no drift against the rules it documents — this check instead
verifies that the documented invariants actually hold consistently everywhere they claim
to, and surfaces one place where they don't.

**Invariant checked:** "Any text-buffer mutation must call `e.markChanged()` afterward."
✅ Holds everywhere — verified across all 8 mutating branches in `HandleEvent`
(Enter, Backspace, Delete, Ctrl+V, F8, Tab, Rune all call it; non-mutating branches
correctly don't).

**Invariant checked:** "Any destructive text mutation must call `e.pushUndo()` before
mutating, except consecutive rune inserts, which share one undo snapshot via
`e.lastWasRune`."

🔴 **ARCHITECTURE DRIFT — Undo grouping invariant violated for Tab**
```
Decision: "Consecutive rune inserts share one undo snapshot via e.lastWasRune;
           all other destructive mutations push their own undo snapshot."
Found: main.go:817-820

    case tcell.KeyTab:
        if !e.lastWasRune {
            e.pushUndo()
        }
        e.lastWasRune = false

Decision origin: AGENTS.md:141 ("e.lastWasRune tracks whether consecutive rune
                 inputs should share one undo snapshot") + observed pattern in
                 every other destructive branch (Backspace main.go:637-639, Delete
                 main.go:659-661, Enter main.go:620-621, F8 main.go:801-803,
                 Ctrl+V main.go:773-775 — all call pushUndo() unconditionally).
Impact: Tab is not a rune insert, so it should always push its own undo snapshot.
        Instead it copies KeyRune's conditional (main.go:836-838) verbatim, so if
        the immediately preceding edit was a typed character (lastWasRune == true),
        pressing Tab skips pushUndo(). The Tab edit then has no snapshot of its own
        and gets silently folded into the prior rune-run's undo step. One Ctrl+Z
        after "type a few characters, then Tab" undoes both the characters and the
        indent in a single step, instead of just the indent — a real, user-visible
        undo-granularity bug that contradicts the documented invariant.
Fix: Make Tab push unconditionally, matching every other non-rune mutation:
        case tcell.KeyTab:
            e.pushUndo()
            e.lastWasRune = false
```

No other architecture-documented invariant was found violated. Folder structure,
naming conventions (PascalCase types/exported methods, camelCase fields/unexported
functions, German comments) are consistent throughout the single file.

---

## Step 4 — SOLID principles review

Single-file, single-struct project — SOLID is evaluated at the function/method level
rather than component/module level, since there is no module boundary to violate.

**SRP:**
- `HandleEvent` (`main.go:607-849`, ~243 lines) is a single large switch dispatching
  every non-global key. Below the P1 threshold (>500 lines) but large enough to note.
  Not a violation given the project's scale (single-file CLI editor) — flagged as an
  informational P3, not a fix requirement.
- Every other method is small and single-purpose (`pushUndo`, `applyUndo`, `saveFile`,
  `loadFile`, `searchFrom`, etc. are all under 40 lines).

**OCP / LSP:** Not meaningfully applicable — no interfaces, no polymorphic call sites,
no plugin points. No conditional chains standing in for missing polymorphism were found.

**ISP:** N/A — no public API surface with parameter/props objects.

**DIP:**
- No direct database/localStorage-equivalent access to flag (this class of check
  doesn't apply to a terminal editor).
- Clipboard access (`writeClipboard`/`readClipboard`, `main.go:309-380`) is the
  closest analogue to an "external dependency" and is appropriately isolated in its
  own two methods rather than scattered through `HandleEvent` — good separation.

No P0/P1 SOLID violations found.

---

## Step 5 — Platform-specific review

None of the bundled platform checklists (React Web, React Native, Node/Express,
Supabase) apply — this is a Go terminal CLI tool with no web/mobile/server surface.
Applied Go-idiomatic equivalents instead: `go vet`, `go build`, `gofmt -l` (Step 0,
all clean). No platform-specific findings.

---

## Step 6 — Code quality analysis

**Component/function size audit:**
| Function | Lines | Threshold | Status |
|----------|-------|-----------|--------|
| `HandleEvent` | ~243 (607-849) | P1 at >500 | OK — informational only |
| `Draw` | ~98 (852-948) | P1 at >500 | OK |
| All other functions | <40 each | — | OK |

**Duplication analysis:**
🟡 **P2 — Redundant clipboard read on middle-click paste**
```
File: main.go:502-510 (mouse dispatch) and main.go:766-773 (KeyCtrlV handler)
Issue: Middle-click paste reads the OS clipboard once at main.go:505 to decide
       whether to synthesize a KeyCtrlV event, then HandleEvent's KeyCtrlV branch
       reads it again at main.go:768. Two external process invocations
       (wl-paste/xclip/xsel) for one paste action.
Fix: Either pass the already-read clipboard content into the synthesized event,
     or have the middle-click branch call the paste logic directly instead of
     round-tripping through a synthetic tcell.EventKey.
```

**TypeScript quality:** N/A — Go project, no `any`-equivalent concern. `go vet`
found no type or vet issues.

**Test quality:** No tests exist — see Step 8.

---

## Step 7 — Security review

- [x] No hardcoded secrets, tokens, or API keys anywhere in `main.go`.
- [x] `.gitignore` present; no `.env`-equivalent secrets file exists for this project
      (no external services are used at all — offline tool).
- [x] No user-rendered HTML/web output — XSS class not applicable.
- [x] No auth surface — not applicable (single-user local CLI tool).
- [x] No sensitive data logged — the only output is the editor screen itself.
- [x] External process invocation (`os/exec.Command` for `wl-copy`/`wl-paste`/`xclip`/
      `xsel`, `main.go:326-337, 350-361`) uses fixed argument lists with no
      interpolation of file content into command arguments — clipboard text is passed
      via stdin (`cmd.Stdin`), not as a shell argument, so there is no command
      injection vector here.
- [ ] `go.sum` dependency audit: **not run** — `govulncheck` unavailable in this
      environment (see Step 0). Not a finding, but not verified either — log as a
      follow-up rather than a pass.

No P0 security findings.

---

## Step 8 — Testing review

🔶 **P1 — No automated test suite**
```
File: N/A — no *_test.go files exist anywhere in the module.
Issue: All business logic (undo, selection bounds, search wraparound, line
       splitting/merging, clipboard formatting) is exercised only by manual use.
       The Tab/undo bug found in Step 3 is exactly the kind of regression a table-
       driven test on HandleEvent's undo behavior would have caught immediately.
Fix: Start with unit tests for the pure/near-pure logic that doesn't need a real
     tcell.Screen: selBounds, isInSelection, searchFrom, loadFile (round-trip BOM/
     CRLF/trailing-newline handling), and pushUndo/applyUndo grouping semantics
     (including a regression test for the Tab bug above once fixed).
```
This matches the gap already flagged in `vibe/ARCHITECTURE.md` § Testing and
`AGENTS.md` — not a new discovery, but re-confirmed and escalated to a numbered
finding here since it's now blocking a specific, demonstrated bug from being
caught automatically.

---

## Additional findings

🔶 **P2 — Save failures are not reported to the user**
```
File: main.go:448 (Ctrl+S), main.go:536 (save-then-exit), main.go:555 (Save As)
Issue: e.saveFile()'s returned error is discarded at all three call sites. If
       os.WriteFile fails (permission denied, disk full, read-only filesystem),
       e.dirty is never cleared (main.go:150-154) — the top bar's "*" indicator
       will keep showing unsaved changes, which is the only signal the user gets.
       There is no explicit error message, and the promptSaveExit "exit after
       save" path (main.go:556-559) will happily return true and quit even though
       the save silently failed, discarding the user's edits.
Fix: Check the error at all three call sites; on failure, keep the process alive
     (don't honor exitAfterSave) and show the error in the bottom status bar,
     e.g. by adding a transient error-message field to Editor and rendering it in
     Draw() instead of the default hint bar.
```

🔵 **P3 — pushUndo() runs even on no-op edits**
```
File: main.go:637-639 (Backspace), main.go:659-661 (Delete), main.go:801-803 (F8)
Issue: Backspace at buffer position (0,0), Delete at the very end of the last
       line, and F8 on an already-empty single line all call pushUndo()
       unconditionally before discovering there's nothing to do. pushUndo()
       deep-copies the entire line buffer every time (main.go:170-173). On a
       large file, holding Backspace at the start of the buffer wastes memory/CPU
       and burns through the 1000-entry undo cap with no-op snapshots.
Fix: Check the no-op condition before calling pushUndo(), or move the pushUndo()
     call after confirming a mutation will actually happen.
```

🔵 **P3 — `HandleEvent` is a single ~243-line switch**
```
File: main.go:607-849
Issue: Not a violation at this project's scale, but worth naming now: as more
       key bindings are added, this function is the one most likely to eventually
       cross the 500-line SRP threshold.
Fix: No action needed now. If/when new key bindings are added, consider
     extracting the modifier-driven cases (Home/End/arrows with Shift) into a
     small helper to keep growth linear rather than compounding this switch.
```

---

## Documentation accuracy note (carried from vibe-init)

`vibe/DECISIONS.md` D-002 already documents that `CLAUDE.md` (pre-init) described an
OSC 52 / `QE_CLIPBOARD_SOCKET` clipboard mechanism not present in `main.go`. This has
since been corrected in the current `CLAUDE.md`. Not re-counted as a new finding here,
but flagged so it isn't lost: if that feature is intentionally planned rather than
stale documentation, it should be implemented and this note removed.

---

## Quality score

| Severity | Count | Deduction |
|----------|-------|-----------|
| P0 | 0 | -0.0 |
| P1 | 2 | -1.0 |
| P2 | 2 | -1.0 |
| P3 | 2 | -0.2 |
| Architecture drift | 1 (counted above as the Tab/undo P1) | -0.5 |

**Score: 10.0 − 1.0 − 1.0 − 0.2 − 0.5 = 7.3 / 10 — Grade C+**

Strengths acknowledged:
- Clean `go vet` / `go build` / `gofmt` — zero automated-check findings (`main.go`, full file).
- Consistent naming and comment-language conventions across the entire file
  (`main.go`, confirmed against `AGENTS.md:121-127`).
- `markChanged()` invariant holds with 100% consistency across all 8 mutating
  `HandleEvent` branches.
- Clipboard OS-integration is well isolated in two dedicated methods
  (`main.go:309-380`) rather than inlined into key handling.
- No security findings — appropriately minimal external-process surface with no
  injection vectors.

---

## Findings summary

| ID | Severity | Summary | File:Line |
|----|----------|---------|-----------|
| RFX-P1-001 | P1 | Tab breaks undo grouping — merges with preceding rune-run instead of its own snapshot | main.go:817-820 |
| RFX-P1-002 | P1 | No automated test suite exists | N/A (absence) |
| RFX-P2-001 | P2 | Save failures silently swallowed, no user-facing error message | main.go:448, 536, 555 |
| RFX-P2-002 | P2 | Middle-click paste reads OS clipboard twice | main.go:502-510, 766-773 |
| RFX-P3-001 | P3 | pushUndo() runs on no-op edits, wasting deep copies and undo-stack slots | main.go:637-639, 659-661, 801-803 |
| RFX-P3-002 | P3 | HandleEvent is a large single switch — informational, watch as it grows | main.go:607-849 |

---

## Gate decision

**0 P0 issues found.** Per gate rules, no phase progression is blocked (this project
has no phase gates in any case — see `CLAUDE.md` § No phase gates).

✅ **PASS** — no P0 issues. 2 P1 issues logged as fix tasks below; 4 P2/P3 issues
logged to `vibe/reviews/backlog.md`. Recommend resolving RFX-P1-001 (the Tab/undo
bug) promptly since it's a demonstrated correctness bug in a core feature, not just
a style concern.
