# FEATURE_SPEC — Horizontal scrolling

> Note: qe has no DB, no API, no UI framework beyond the TUI itself — sections of
> the standard template that don't apply here are marked n/a.

## 1. Feature overview
Lines longer than the terminal width are hard-clipped today; a cursor past the right
edge just vanishes (`HideCursor()`). This adds a `scrollX` offset, following the
cursor exactly the way `scrollY` already does, so long lines become editable instead
of silently inaccessible. From AUDIT_REPORT.md Befund Nr. 3 (schwerwiegend);
confirmed as a known gap in `CLAUDE.md`'s Notes and `vibe/SPEC_INDEX.md`'s "Not
implemented" list.

## 2. User stories
- As a qe user editing a line longer than my terminal width, moving the cursor past
  the right edge scrolls the view right so I can keep typing/seeing it, exactly like
  moving past the bottom edge already scrolls down.
- As a qe user, moving back left (Home, Left, or just typing earlier in the line)
  scrolls the view back, same symmetry as vertical scrolling.
- As a qe user, clicking with the mouse on a horizontally-scrolled line places the
  cursor at the character I actually clicked on, not at the wrong column.

## 3. Acceptance criteria
- [ ] A line longer than the terminal's text width: moving the cursor right past the
      visible edge scrolls the view so the cursor stays visible.
- [ ] Moving back left (including Home/jumping to column 0) scrolls back to `scrollX = 0`.
- [ ] No existing (short-line, no-scroll) behaviour changes: with `scrollX` at its
      zero value, rendering and cursor placement are pixel-for-pixel identical to today.
- [ ] A left-click on a horizontally-scrolled line maps to the correct rune position
      (accounts for `scrollX`, not just the gutter width).
- [ ] A grapheme cluster (wide rune, tab, combining sequence) that doesn't fully fit
      at either the left or right edge of the visible window is not partially drawn —
      it's skipped entirely at that edge, same "whole cluster or nothing" rule the
      code already applies at the right edge today.

## 4. Scope boundaries
**Included:** `scrollX` state, cursor-follow in `Draw()`, `drawLine` rendering
relative to `scrollX`, mouse-click column mapping.
**Explicitly deferred:** no dedicated horizontal-scroll key or mouse-wheel-shift
binding (the audit's own fix suggestion only asks for cursor-follow, matching how
vertical scrolling has no dedicated key either — PgUp/PgDn move the cursor, not the
view directly); no visual horizontal-scroll indicator/minimap; no smooth/animated
scrolling.

## 5. Integration points
All in `main.go` (qe's only source file):
- `Editor` struct — new `scrollX` field, next to `scrollY`
- `Draw()` (main.go:1435) — horizontal scroll-follow clamp, cursor positioning
- `drawLine` (main.go:1406) — render relative to `scrollX`
- `main()`'s `Button1` mouse handler (main.go:963) — click-to-rune mapping

## 6. New data model changes
n/a — no DB. In-memory only: new `Editor.scrollX int` field.

## 7. New API endpoints
n/a.

## 8. Edge cases and error states
- Terminal narrower than the gutter (`width <= gw`): already a pre-existing
  degenerate case for vertical scrolling too (not newly introduced or worsened).
- A wide/tab/combining cluster straddling the left or right visible edge: handled by
  the "skip the whole cluster" rule (see §3) — same simplification the existing
  right-edge code already makes, now applied symmetrically to the left edge too.
- Selection highlighting and syntax-highlight styles must still apply correctly to
  whatever portion of the line is actually visible after scrolling.

## 9. Non-functional requirements
None beyond what `Draw()`/`drawLine` already cost per frame — no new allocations,
`scrollX` is a single int following the existing `scrollY` pattern exactly.

## 10. Conformance checklist
- [ ] All acceptance criteria in §3 met
- [ ] New tests pass; full existing suite (69 tests) still green, including the three
      existing `SimulationScreen` `Draw()` tests (which never trigger scrolling and
      must render identically)
- [ ] `go vet ./...` clean
- [ ] `CLAUDE.md`'s "Notes" section and `vibe/SPEC_INDEX.md`'s "Not implemented" list
      updated — horizontal scrolling is no longer absent
