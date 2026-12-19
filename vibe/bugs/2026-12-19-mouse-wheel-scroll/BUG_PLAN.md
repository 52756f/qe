# BUG_PLAN — Mouse wheel scrolling does nothing

## 1. Exact files to modify
- `main.go` only.

## 2. Exact files NOT to touch
- Everything else, specifically: `main_test.go` (gets a new test, but no existing
  test is edited), `README.md`, `AGENTS.md`, `vibe/ARCHITECTURE.md`, `go.mod`/`go.sum`
  (no new dependency — `tcell.WheelUp`/`WheelDown` already come from the existing
  `tcell/v2` import).

## 3. Change description
In `main.go`:
1. Const block (lines 27-37): add `wheelScrollLines = 3 // Zeilen pro Mausrad-Schritt`
   next to `statusBars`.
2. New method, placed near the other small `Editor` scroll/cursor helpers (next to
   `KeyPgUp`/`KeyPgDn`'s logic or right above `Draw()`):
   ```go
   // scrollWheel verschiebt die sichtbare Ansicht um delta Zeilen (Mausrad) und
   // zieht den Cursor nur mit, wenn er sonst den sichtbaren Bereich verlassen würde.
   func (e *Editor) scrollWheel(delta, textHeight int) {
       e.scrollY += delta
       if e.scrollY < 0 {
           e.scrollY = 0
       }
       if maxScroll := len(e.lines) - 1; e.scrollY > maxScroll {
           e.scrollY = maxScroll
       }
       if e.cursorY < e.scrollY {
           e.cursorY = e.scrollY
       } else if e.cursorY >= e.scrollY+textHeight {
           e.cursorY = e.scrollY + textHeight - 1
       }
       if e.cursorX > len(e.lines[e.cursorY]) {
           e.cursorX = len(e.lines[e.cursorY])
       }
   }
   ```
   (`len(e.lines)` is always ≥ 1 per the `Editor` invariant already documented in
   `vibe/CODEBASE.md` section 6, so `maxScroll` is never negative and indexing
   `e.lines[e.cursorY]` is always safe.)
3. `main()`'s `*tcell.EventMouse` dispatch (after the existing `Button3` branch, before
   `else if editor.dragActive`):
   ```go
   } else if ev.Buttons() == tcell.WheelUp {
       _, height := screen.Size()
       editor.scrollWheel(-wheelScrollLines, height-statusBars)
   } else if ev.Buttons() == tcell.WheelDown {
       _, height := screen.Size()
       editor.scrollWheel(wheelScrollLines, height-statusBars)
   }
   ```

## 4. Conventions to follow
- `camelCase` for the new const, `PascalCase`-free (unexported) method name
  `scrollWheel`, pointer receiver, direct mutation — matches `ARCHITECTURE.md`'s
  "State management" section exactly.
- German doc comment on the new method and const, matching project-wide convention.
- `textHeight := height - statusBars` read via `screen.Size()` at the call site, same
  as `KeyPgUp`/`KeyPgDn` — no new pattern for reading screen size.

## 5. Side effects check
- Only fires on `tcell.WheelUp`/`WheelDown`, which no existing branch matches today —
  zero chance of intercepting a click that used to reach `Button1`/`2`/`3`.
- `dragActive` is untouched by the new branches, so an in-progress drag-selection
  continues to resolve normally on the next matching event (wheel events don't carry
  a button release).
- Clamping cursor/scroll mirrors `Draw()`'s own clamp math (lines 1375-1382), so no
  new invariant is introduced — just computed one frame earlier, for the wheel case.

## 6. Test plan
- New: `TestScrollWheelMovesViewportAndClampsCursor` (see BUG_SPEC.md section 9).
- Existing suite (61 tests as of the last fix) must stay green, in particular the
  `Draw()` `SimulationScreen` tests (scroll-clamp is unchanged) and anything touching
  `cursorY`/`scrollY`.

## 7. Rollback plan
Single self-contained commit; `git revert` it. No migration, no data involved.

## 8. CODEBASE.md update needed?
No — `scrollWheel` is an internal helper, not a new "service" grouping in section 8's
sense; the existing "Selection"/"Undo" style groupings don't need a new entry for one
small helper method. (If this later grows into fuller mouse-scroll handling, revisit.)

## 9. ARCHITECTURE.md update needed?
No — follows existing patterns exactly (pointer-receiver mutation, const block,
screen-size-at-call-site), introduces nothing new to document.
