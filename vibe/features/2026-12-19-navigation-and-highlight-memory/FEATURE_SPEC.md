# FEATURE_SPEC — Auto-Einrückung, Wortbewegung, Gehe zu Zeile, buildHighlights-Speicher

> Bundles four independent AUDIT_REPORT.md items into one feature kit, per explicit
> human instruction ("mache alles auf einmal") after being offered the choice of
> which single item to tackle next. qe has no DB/API/UI framework, so sections 6-7
> below are marked n/a as in prior feature kits for this project.

## 1. Feature overview

Four low-risk, low-interaction improvements from `AUDIT_REPORT.md`:
- **Prio 4** — Auto-indent: Enter carries the current line's leading whitespace
  (up to the cursor) into the new line.
- **Prio 5** — Word movement: Ctrl+Left/Ctrl+Right jump the cursor by word on the
  current line, combinable with Shift for selection.
- **Prio 6** — Go to line: Ctrl+L opens a prompt that jumps the cursor to a given
  1-indexed line number.
- **Befund Nr. 5** (schwerwiegend bei großen Dateien) — `buildHighlights` no longer
  allocates one `tcell.Style` per rune of the whole buffer; styles are stored as
  per-line coalesced run spans instead.

## 2. User stories

- As a qe user editing code, when I press Enter inside an indented block, I want the
  new line to start at the same indentation so I don't have to re-type it.
- As a qe user navigating a long line, I want Ctrl+Left/Right to skip whole words
  instead of moving one character at a time.
- As a qe user working with a log file or compiler output, I want to jump straight
  to a known line number instead of scrolling.
- As a qe user opening a large source file, I don't want highlighting to cost
  megabytes of extra memory proportional to file size.

## 3. Acceptance criteria

- [x] Enter on an indented line copies the leading whitespace of the text before the
      cursor (not the whole original line) into the new line; cursor lands right
      after the copied indentation.
- [x] Enter on an unindented line adds no indentation.
- [x] Splitting exactly at the indent/content boundary duplicates only the
      indentation, never more.
- [x] Ctrl+Right moves to the start of the next word, skipping any run of spaces;
      a no-op at end of line.
- [x] Ctrl+Left moves to the start of the previous word, skipping any run of
      spaces; a no-op at column 0.
- [x] Ctrl+Shift+Left/Right extend the selection the same way plain Shift+Left/
      Right do, just by word instead of by character.
- [x] Ctrl+L opens a line-number prompt; only digits are accepted as input.
- [x] Enter in the go-to-line prompt jumps to the given line if it's within
      `1..len(lines)`; otherwise shows a status message and leaves the cursor
      unchanged.
- [x] Escape cancels the go-to-line prompt without moving the cursor.
- [x] `buildHighlights` stores one span per contiguous same-style run per line,
      not one entry per rune — verified by a test asserting a single-token comment
      line produces exactly one span.
- [x] Highlighting lookup (`styleAt`) returns the exact same visual style per rune
      as before the refactor (verified via the pre-existing SimulationScreen draw
      tests staying green unmodified, plus new span-specific tests).
- [x] A position with no coverage (no filename, or a line/rune index outside any
      span) renders with `tcell.StyleDefault`, never panics.

## 4. Scope boundaries

**Included:** the four items above, each as a minimal, self-contained change;
regression tests for each; documentation updates.

**Explicitly deferred (not fixed here, logged separately in AUDIT_REPORT.md):**
- Word movement does not cross line boundaries (matches plain Left/Right, which
  also don't wrap — Befund Nr. 51, unrelated to this feature).
- Go-to-line's digit-only input restriction is a new, stricter pattern than the
  pre-existing `promptSaveAs` free-text field; `promptSaveAs`'s own empty-input
  no-op (Befund Nr. 44) is not touched.
- `main()`'s mouse/key dispatch remains untested as a whole (Befund Nr. 18) —
  only `HandlePrompt`'s new `promptGoto` branch and the pure helper functions
  (`leadingWhitespace`, `nextWordBoundary`/`prevWordBoundary`, `styleAt`) are
  covered by new tests.
- No viewport-only highlighting (the audit's alternative suggestion for Befund
  Nr. 5) — span-coalescing was chosen instead, see D-011 for the rationale.

## 5. Integration points

- `main.go`, `HandleEvent`'s `KeyEnter` case (auto-indent).
- `main.go`, `HandleEvent`'s `KeyLeft`/`KeyRight` cases (word movement).
- `main.go`, `main()`'s `KeyCtrlZ`/`KeyCtrlY` block (new `KeyCtrlL` case) and
  `HandlePrompt` (new `promptGoto` case) and `Draw` (bottom bar + cursor
  positioning for `promptGoto`).
- `main.go`, `buildHighlights` and `drawLine` (highlighting storage).
- See `vibe/SPEC.md` "Text editing" and "Syntax highlighting" sections.

## 6. New data model changes

N/A — no database. New in-memory types: `styleSpan` (main.go), new `promptKind`
value `promptGoto`.

## 7. New API endpoints

N/A — terminal application, no HTTP routes.

## 8. Edge cases and error states

- Enter with the cursor inside the indentation itself (not just at its boundary):
  only the whitespace before the cursor is duplicated, matching the
  `leftPart`-based design (see D-011).
- Ctrl+Right/Left at the very start/end of a line: no-op, not an error.
- Go-to-line with non-numeric or out-of-range input: status message, prompt
  closes, cursor unchanged.
- `styleAt` called with a line index beyond the buffer, or a rune index beyond
  any span: returns `tcell.StyleDefault`.

## 9. Non-functional requirements

- The highlighting storage change must not alter rendered output for existing
  behavior — proven by the three pre-existing SimulationScreen draw tests
  (`TestDrawWideRuneUsesTwoCells`, `TestDrawExpandsTabs`, `TestDrawCombiningCluster`)
  staying green unmodified.
- No new dependency added (sort/strconv are stdlib).

## 10. Conformance checklist

- [x] All acceptance criteria above verified
- [x] All new tests pass (16 new tests)
- [x] All existing tests still pass (88/88 total)
- [x] `go vet ./...` clean
- [x] No regressions in related features (selection, undo, scrolling)
- [x] `vibe/CODEBASE.md` updated (sections 1, 5, 6, 7, changelog)
- [x] `vibe/SPEC.md`/`SPEC_INDEX.md` updated
- [x] `README.md` updated (features list + key bindings table)
- [x] `vibe/ARCHITECTURE.md` — no update needed, no new pattern introduced
