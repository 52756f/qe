# FEATURE_PLAN — Horizontal scrolling

## 1. Impact map
Modify only: `main.go`, `main_test.go`, `CLAUDE.md` (Notes section),
`vibe/SPEC_INDEX.md` (Not-implemented list), `vibe/SPEC.md` (Line numbers +
scrolling section), `vibe/CODEBASE.md`. No new files.

## 2. Files explicitly out of scope
Everything not touching rendering/scroll/mouse-click: clipboard, search, undo/redo,
syntax highlighting internals, file I/O.

## 3-5. DB / backend / frontend
n/a.

## 6. The actual change (main.go)
1. **`Editor` struct**: add `scrollX int` next to `scrollY` (main.go:81).
2. **`Draw()`** (main.go:1435):
   - Move `gw := calcGutterWidth(len(e.lines))` up to right after
     `textHeight := height - statusBars`, before the vertical scroll clamp — needed
     so `textWidth := width - gw` is available for the new horizontal clamp. The
     later, now-redundant `gw := calcGutterWidth(...)` right before "Textinhalt
     zeichnen" is removed (same value, computed once).
   - After the existing vertical clamp, add the horizontal mirror:
     ```go
     cursorCol := cellColumnAt(e.lines[e.cursorY], e.cursorX)
     if cursorCol < e.scrollX {
         e.scrollX = cursorCol
     }
     if cursorCol >= e.scrollX+textWidth {
         e.scrollX = cursorCol - textWidth + 1
     }
     ```
   - Cursor positioning (`default` case): `cx := gw + cursorCol - e.scrollX` (reusing
     the `cursorCol` just computed instead of calling `cellColumnAt` a second time);
     visibility check gains a lower bound: `cx >= gw && cx < width` (was `cx < width`
     only — `cx >= gw` is guaranteed true by the clamp just above, kept anyway for
     the same defensive-symmetry reason the vertical check is kept).
3. **`drawLine`** (main.go:1406): rewritten to compute each grapheme's absolute
   `cellCol` as today, but derive `screenCol := cellCol - e.scrollX` and:
   - `screenCol < 0` → cluster starts left of the visible window → skip drawing
     (still advance `cellCol`/`runeIdx`), continue.
   - `screenCol + w > textWidth` → cluster doesn't fully fit on the right → `break`
     (identical rule to today's right-edge check, now phrased in `screenCol` terms).
   - Otherwise → draw at `gw+screenCol` instead of `gw+cellCol` (both the
     `cluster` `Put` and the tab `SetContent` loop).
   - When `e.scrollX == 0`, `screenCol == cellCol` for every cluster — today's exact
     behaviour, unchanged.
4. **Mouse click** (main.go:963, inside the `Button1` branch): `x :=
   runeIndexAtCell(editor.lines[y], col-gw+editor.scrollX)` (was `col-gw`).

## 7. Conventions to follow
- `camelCase` field, no new exported surface, pointer-receiver mutation — matches
  `vibe/ARCHITECTURE.md` exactly.
- German doc comments on every changed block, matching project convention.
- Mirrors `scrollY`'s existing cursor-follow pattern deliberately — no new scrolling
  *model* introduced, just the same one applied to the other axis.

## 8. Task breakdown
1. Regression tests (RED) — `drawLine`/`Draw` via `tcell.SimulationScreen` with a
   line longer than the test screen's width; cursor-follow scrolls right then left;
   mouse-click mapping with `scrollX > 0`; zero-scroll-unchanged check against the
   existing short-line tests.
2. Implementation (GREEN) — exactly §6.
3. Verify — full suite green, `go vet` clean.
4. Docs — `CLAUDE.md` Notes, `vibe/SPEC_INDEX.md`, `vibe/SPEC.md`, `vibe/CODEBASE.md`.

## 9. Rollback plan
Single self-contained commit; `git revert` it.

## 10. Testing strategy
New: `SimulationScreen`-based tests (same style as the three existing `TestDraw*`
tests) for the scrolling behaviour itself, plus a pure-function test for the mouse
click's rune-mapping offset. Existing suite (69 tests) must stay green unchanged —
in particular `TestDrawWideRuneUsesTwoCells`, `TestDrawExpandsTabs`,
`TestDrawCombiningCluster`, which never trigger scrolling (`scrollX` stays at its
zero value throughout) and must render identically to before.

## 11. CODEBASE.md sections to update
Section 8 ("Line numbers + vertical scrolling" functional group, if present under
that name) gains the horizontal counterpart; section 6 (`Editor` fields table) gains
`scrollX`.
