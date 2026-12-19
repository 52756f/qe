# Review backlog
> Started on 2026-09-05 via vibe-init.
> Updated 2026-09-05 after baseline review (`vibe/reviews/phase-1-review.md`).

## Outstanding P1 issues

(Baseline-review P1s tracked in `vibe/TASKS.md` § Active work — RFX-P1-001,
RFX-P1-002, both done. Clipboard-scoped review P1s below — also both done, see
`vibe/TASKS.md` and D-006 in `vibe/DECISIONS.md`.)

None outstanding.

## Outstanding P2 issues

### RFX-P2-001 — Save failures silently swallowed
- **File:** main.go:448, 536, 555
- **Issue:** `e.saveFile()`'s returned error is discarded at all three call sites
  (Ctrl+S, save-then-exit, Save As). On failure, `e.dirty` stays true (the only
  signal to the user) but no explicit error message is shown, and the
  save-then-exit path will still quit even if the save failed.
- **Fix:** Check the error at all three call sites; show it in the bottom status
  bar and abort `exitAfterSave` on failure.

### RFX-P2-002 — Middle-click paste reads clipboard twice
- **File:** main.go:502-510 (mouse dispatch), main.go:766-773 (KeyCtrlV handler)
- **Issue:** Middle-click reads the OS clipboard to decide whether to synthesize
  a KeyCtrlV event, then the KeyCtrlV handler reads it again — two external
  process invocations for one paste.
- **Fix:** Pass the already-read content through, or call the paste logic
  directly instead of round-tripping through a synthetic event.

## Outstanding P3 issues

### RFX-P3-001 — pushUndo() runs on no-op edits
- **File:** main.go:637-639 (Backspace), 659-661 (Delete), 801-803 (F8)
- **Issue:** Backspace at buffer start, Delete at buffer end, and F8 on an
  already-empty line all deep-copy the entire buffer via `pushUndo()` even
  though nothing will change — wastes memory/CPU and burns undo-stack slots.
- **Fix:** Check the no-op condition before calling `pushUndo()`.

### RFX-P3-002 — HandleEvent is a large single switch
- **File:** main.go:607-849 (~243 lines)
- **Issue:** Not a violation at current scale, but the function most likely to
  eventually cross the 500-line SRP threshold as key bindings are added.
- **Fix:** No action needed now — revisit if/when new bindings are added.

### Follow-up (not severity-scored)
- `govulncheck` is not installed in this environment — dependency vulnerability
  scanning has never been run on this project. Run `govulncheck ./...` before
  the next release.

## Resolved issues

- **RFX-CB-001** (P1, large copies over SSH silently fail) — fixed 2026-09-05,
  `writeClipboard` now shows a status-bar message on total failure. See D-006.
- **RFX-CB-002** (P1, QE_CLIPBOARD_SOCKET missing from working tree) — restored
  2026-09-05 as the highest-priority path in `writeClipboard`, additive to `glippy`.
  Flagged for the project owner to confirm this matches intent. See D-006.
- **RFX-CB-003** (P2, glippy method info discarded) — fixed 2026-09-05, switched to
  `glippy.SetWithMethod`, OSC52 use now surfaces a status-bar note. See D-006.
- **RFX-CB-004** (P3, tmux passthrough undocumented) — fixed 2026-09-05, documented
  in README.md's new "Clipboard over SSH" section. See D-006.
