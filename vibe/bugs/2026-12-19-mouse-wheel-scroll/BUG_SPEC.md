# BUG_SPEC — Mouse wheel scrolling does nothing

## 1. Bug summary
Mouse wheel events are silently discarded by qe's mouse dispatch, and
`screen.EnableMouse()` simultaneously blocks the terminal's own native
scrollback — so the wheel has no effect at all, in either direction.

## 2. Files involved
- `main.go` — `main()`'s `*tcell.EventMouse` dispatch (lines 889-927)
- `main.go` — `scrollY` field on `Editor` (line 80)
- `main.go` — `statusBars` / const block (lines 27-37)
- `main.go` — existing scroll-clamp precedent: `KeyPgUp`/`KeyPgDn` (lines 1131-1152),
  `Draw()`'s own clamp (lines 1375-1382)

## 3. Root cause hypothesis
The mouse-event `if`/`else if` chain only matches `ev.Buttons() == tcell.Button1`,
`== tcell.Button2`, `== tcell.Button3` (main.go:893,918,921), falling through to
`else if editor.dragActive` otherwise. `tcell.WheelUp`/`tcell.WheelDown` (confirmed
exact constant names from `tcell/v2@v2.13.9/mouse.go:94-95` — the audit's
"ButtonWheelUp/Down" naming was approximate) match none of these branches and are
dropped.

## 4. Confidence level
Very high. Read the exact dispatch chain in `main.go` and the exact `ButtonMask`
constants in the vendored `tcell` source directly — not inferred from the audit text
alone. Nothing would change this short of the dispatch code being different from
what was just read.

## 5. Blast radius
Isolated to the `*tcell.EventMouse` case. Does not touch `HandleEvent` (keyboard),
`Button1`/`Button2`/`Button3` branches, undo, clipboard, or horizontal scrolling
(separate, out-of-scope audit finding #3). It must cooperate with `Draw()`'s existing
cursor-follows-view clamp (lines 1375-1382) so that clamp doesn't silently cancel the
wheel's effect on the very next frame — see Fix approach.

## 6. Fix approach
Add two branches to the existing `if`/`else if` chain:
`ev.Buttons() == tcell.WheelUp` / `== tcell.WheelDown`, each calling a new method
`(e *Editor) scrollWheel(delta, textHeight int)`:
- Moves `scrollY` by `delta` (new const `wheelScrollLines = 3`, signed ±3).
- Clamps `scrollY` to `[0, max(0, len(lines)-1)]`.
- If `cursorY` now falls outside `[scrollY, scrollY+textHeight-1]`, pulls it to the
  nearer edge of that range (mirrors `Draw()`'s own clamp arithmetic, computed here
  so `Draw()` doesn't override the scroll back to the old position next frame), then
  re-clamps `cursorX` to the new line's length — same pattern `KeyPgUp`/`KeyPgDn`
  already use for `cursorX`.
`textHeight` is passed in by the caller (`height - statusBars`, read via
`screen.Size()`), not read from `e.screen` inside the method — keeps `scrollWheel`
a pure state-mutation function, directly unit-testable with `newTestEditor()` and no
screen at all (same shape as other near-pure `Editor` methods per
`vibe/CODEBASE.md` section 10's test pattern).

## 7. What NOT to change
- `Button1`/`Button2`/`Button3` branches and their click/selection/paste logic
- `Draw()`'s own scroll-clamp (main.go:1375-1382) — still needed for keyboard-driven
  cursor movement
- `KeyPgUp`/`KeyPgDn` in `HandleEvent`
- Horizontal scrolling (not implemented at all; separate finding, separate fix)

## 8. Verification plan
- New test(s) call `scrollWheel` directly on a `newTestEditor()` fixture — no real or
  simulated `tcell.Screen` needed, since `textHeight` is a parameter. Unlike `Draw()`,
  which needs `tcell.SimulationScreen` to test, this is pure buffer-state logic.
- `go build`, `go vet ./...`, full `go test ./...` must stay green.
- Real wheel-event delivery from an actual mouse can't be verified headlessly in this
  session (no interactive terminal here) — the human should confirm scrolling feels
  right in a real terminal after the release build.

## 9. Regression test
`TestScrollWheelMovesViewportAndClampsCursor` (new, in `main_test.go`): build a
20-line buffer, cursor on a line inside the visible window, call
`e.scrollWheel(-3, textHeight)` and `e.scrollWheel(+3, textHeight)`, assert `scrollY`
moves by exactly 3 each time and clamps at the buffer's start/end; separately assert
that scrolling far enough to push the cursor out of `[scrollY, scrollY+textHeight)`
pulls `cursorY` (and clamps `cursorX`) to the new visible edge instead of leaving it
off-screen.
