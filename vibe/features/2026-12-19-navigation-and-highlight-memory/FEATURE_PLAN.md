# FEATURE_PLAN — Auto-Einrückung, Wortbewegung, Gehe zu Zeile, buildHighlights-Speicher

## 1. Impact map

**Modify:**
- `main.go` — four independent, non-overlapping edits (see section 6 below)
- `main_test.go` — 16 new tests, one `keyEventMod` test helper added
- `README.md` — Features list + Key Bindings table
- `vibe/SPEC.md` — "Text editing" and "Syntax highlighting" sections
- `vibe/SPEC_INDEX.md` — rows 2 and 6
- `vibe/CODEBASE.md` — sections 1, 5, 6, 7, changelog

**No new files** except this feature kit and `vibe/DECISIONS.md` D-011.

## 2. Files explicitly out of scope

- `vibe/ARCHITECTURE.md` — no new pattern introduced.
- `main()`'s mouse dispatch and the rest of its key switch — untouched beyond the
  one new `KeyCtrlL` case.
- `promptSaveAs`/`promptSearch` — untouched; `promptGoto` is new, stricter code,
  not a retrofit of the existing prompts.

## 3. DB migration plan

N/A — no database.

## 4. Backend changes

N/A — no backend/frontend split; everything is `main.go`.

## 5. Frontend changes

N/A (see above). UI surface changes are the bottom-bar prompt text and the
Key Bindings README table, covered in section 1.

## 6. The actual change

1. **Auto-indent** — `HandleEvent`'s `KeyEnter` case: compute
   `indent := leadingWhitespace(leftPart)` right after `leftPart`/`rightPart` are
   built, before the line-split logic; new line becomes `append(indent, rightPart...)`;
   `e.cursorX = len(indent)` instead of `0`. New pure function `leadingWhitespace(line
   []rune) []rune`.
2. **Word movement** — new pure functions `isWordSpace(r rune) bool`,
   `nextWordBoundary(line []rune, x int) int`, `prevWordBoundary(line []rune, x int)
   int` (skip current run, then skip the following/preceding whitespace run — order
   matters and is opposite between the two directions, see D-011 if revisiting).
   `HandleEvent`'s `KeyLeft`/`KeyRight` cases each get an
   `if ev.Modifiers()&tcell.ModCtrl != 0 { ... } else { <existing single-step logic>
   }` branch, composed with the existing `ModShift` check above it (unchanged).
3. **Go to line** — new `promptKind` value `promptGoto`; `main()`'s key switch gets
   a `case tcell.KeyCtrlL:` setting `editor.prompt = promptGoto; editor.promptInput =
   nil`; `HandlePrompt` gets a new `case promptGoto:` block (Enter parses+validates+
   jumps or shows a status message, Escape cancels, Backspace trims, `KeyRune`
   accepts only `'0'..'9'`); `Draw`'s bottom-bar switch and cursor-positioning switch
   each get a `case promptGoto:` mirroring the existing `promptSearch` case's shape.
4. **buildHighlights memory** — new type `styleSpan{start, end int; style
   tcell.Style}`; `Editor.hlStyles` type changes from `[][]tcell.Style` to
   `[][]styleSpan`; `buildHighlights` rewritten to track one open span while
   iterating chroma's token stream, flushing (appending) it to `hlStyles[row]` only
   on a style change or newline; new method `styleAt(lineIdx, runeIdx int)
   tcell.Style` does a `sort.Search` binary search over the sorted spans; `drawLine`'s
   direct `hlStyles[lineIdx][runeIdx]` index replaced with a call to `styleAt`.

## 7. Conventions to follow

- camelCase unexported functions/fields, PascalCase exported methods — unchanged.
- German comments throughout new code, matching the rest of `main.go`.
- Pure helper functions (`leadingWhitespace`, `nextWordBoundary`/`prevWordBoundary`,
  `styleAt`) take/return plain values, no `*Editor` receiver where not needed —
  mirrors existing helpers like `cellColumnAt`/`runeIndexAtCell`/`calcGutterWidth`.
- New prompt kind follows the existing `HandlePrompt`/`Draw` switch-per-`promptKind`
  shape exactly (see `promptSearch` as the closest existing analog: single-line
  text input, Enter/Escape/Backspace/`KeyRune`).

## 8. Task breakdown

1. Regression tests (RED) for all four items.
2. Implementation (GREEN) for all four items.
3. Full-suite verification (`go build`, `go vet ./...`, `go test ./...`).
4. Documentation updates (README, SPEC.md, SPEC_INDEX.md, CODEBASE.md,
   DECISIONS.md D-011, TASKS.md, this feature kit, `.graph-meta.json`).

## 9. Rollback plan

Single commit; `git revert` restores the prior `main.go`/`main_test.go` and
documentation state. The four sub-changes don't depend on each other, so a partial
revert (e.g. `git revert` of a follow-up commit touching only one item) would also
be safe if ever needed — but they ship as one commit per the human's "alles auf
einmal" instruction.

## 10. Testing strategy

- New tests per item (see FEATURE_TASKS.md for the full list).
- Regression safety for the highlighting refactor rests on the three pre-existing
  SimulationScreen draw tests (`TestDrawWideRuneUsesTwoCells`, `TestDrawExpandsTabs`,
  `TestDrawCombiningCluster`) staying green unmodified — they exercise `drawLine`
  end-to-end through `styleAt` without being highlighting-specific themselves.
- Full suite (88 tests after this feature) must stay green throughout.

## 11. CODEBASE.md sections to update

- Section 1 (test count, 72 → 88)
- Section 5 (key bindings tables: Ctrl+L, Ctrl+Y row, Enter/Left-Right rows,
  `promptGoto` row)
- Section 6 (`hlStyles` type, new `styleSpan` type doc, `promptKind` enum)
- Section 7 (new "Highlighting memory" paragraph)
- Changelog table (new row)
