# TASKS — qe
> Onboarded via vibe-init on 2026-09-05.
> This project was not built using the vibe-* framework.
> TASKS.md starts here. All future work tracked from this point forward.

## What we're working with

A minimal terminal text editor written in Go (single `main.go`, ~960 lines), built on
`tcell` for terminal I/O and `chroma` for syntax highlighting. Supports file editing,
visual selection, undo, search, and OS clipboard integration. No tests, no CI, one
developer, distributed via `go install`.

## Active work

✅ Clipboard-Lesen blockiert Event-Loop nicht mehr — fixed 2026-12-19 (5/5 ✅)
   Quelle: AUDIT_REPORT.md Befund Nr. 6 (mittel bis schwerwiegend)

✅ hadFinalNewline-Ableitung, Tab rückt Auswahl ein, Statusmeldung bei nicht-atomarem Speichern, Warnung bei externer Dateiänderung — fixed 2026-12-19 (4/4 ✅)
   Quelle: AUDIT_REPORT.md Befunde Nr. 9, 10, 12, 13 (alle mittel) — Empfehlung 5 aus Abschnitt 4

✅ SaveAs-Überschreib-Rückfrage — fixed 2026-12-19 (3/3 ✅)
   Quelle: AUDIT_REPORT.md Befund Nr. 11 (mittel)

✅ Auto-Einrückung, Wortbewegung, Gehe zu Zeile, buildHighlights-Speicher — fixed 2026-12-19 (4/4 ✅)
   Quelle: AUDIT_REPORT.md Prio 4/5/6 (fehlende Funktionen) + Befund Nr. 5 (schwerwiegend bei großen Dateien)
   → Full specs: vibe/features/2026-12-19-navigation-and-highlight-memory/

✅ Horizontales Scrollen — fixed 2026-12-19 (4/4 ✅)
   Quelle: AUDIT_REPORT.md Befund Nr. 3 (schwerwiegend)
   → Full specs: vibe/features/2026-12-19-horizontal-scroll/

✅ Redo (Ctrl+Y) — fixed 2026-12-19 (4/4 ✅)
   Quelle: AUDIT_REPORT.md Befund Nr. 4 (schwerwiegend) / Top-1 fehlende Funktion
   → Full specs: vibe/features/2026-12-19-redo/

✅ Mausrad-Scrollen fehlt — fixed 2026-12-19 (4/4 ✅)
   Quelle: AUDIT_REPORT.md Befund Nr. 2 (schwerwiegend) / Top-2 fehlende Funktion

✅ UTF-8-Datenverlust beim Öffnen/Speichern nicht-UTF-8-Dateien — fixed 2026-12-19 (3/3 ✅)
   Quelle: AUDIT_REPORT.md Befund Nr. 1 (kritisch, Datenverlust)

🔶 Review fixes recommended — baseline review (1/2, non-blocking — 0 P0 issues found)
   No phase gate is blocked (this project has no phase structure), but these are real
   bugs found during the 2026-09-05 baseline review:
   - [x] RFX-P1-001 · Tab breaks undo grouping — merges with preceding rune-run
                       File: main.go:817-820 (now unconditional `pushUndo()`) ·
                       Fixed 2026-09-05 — `go vet`/`go build` clean after fix.
   - [x] RFX-P1-002 · No automated test suite exists
                       Fixed 2026-09-05 — added main_test.go: 19 tests covering
                       selBounds, isInSelection, searchFrom, loadFile round-trip
                       (BOM/CRLF/trailing-newline), saveFile round-trip, undo
                       grouping, undo-stack cap, and a regression test for
                       RFX-P1-001 (verified it fails against the buggy code).
   → Full report: vibe/reviews/phase-1-review.md

🔶 Clipboard scoped review (2026-09-05) — all fixed and confirmed:
   - [x] RFX-CB-002 · Restored `QE_CLIPBOARD_SOCKET` as the highest-priority path in
                       `writeClipboard`, ahead of `glippy` — confirmed intentional by
                       the project owner 2026-09-05.
   - [x] RFX-CB-001 · Fixed — `writeClipboard` now shows a status-bar message when
                       every fallback (socket, glippy, wl-copy/xclip/xsel) fails, so a
                       failed >75KB copy over SSH is no longer silent.
   - [x] RFX-CB-003 · Fixed — switched to `glippy.SetWithMethod`; when the OSC 52 path
                       is used (fire-and-forget, per glippy's own docs), a status-bar
                       note tells the user to verify their terminal received it.
   - [x] RFX-CB-004 · Fixed — added a "Clipboard over SSH" section to README.md
                       documenting the tmux `allow-passthrough` requirement, the ~75KB
                       cap, and the copy/paste asymmetry.
   Added tests: TestWriteClipboardUsesSocketWhenSet (regression guard for the
   restored socket priority), TestSetStatusMsg.
   → Full report: vibe/reviews/2026-09-05-clipboard-remote-copy-review.md

## Completed

(prior work not tracked — project onboarded on 2026-09-05; see `git log` for full
history back to the initial commit and the select-all feature's own
`docs/superpowers/specs/` + `docs/superpowers/plans/` docs)

## Phase gates

Not applicable in the Phase 1/2/3 sense — project pre-dates the vibe-* framework.
Baseline review ran 2026-09-05 instead (see `vibe/reviews/phase-1-review.md`):
✅ reviewed, 0 P0, 2 P1 (RFX tasks above), 4 P2/P3 logged to `vibe/reviews/backlog.md`.

## What just happened

✅ Befund Nr. 6 (mittel bis schwerwiegend) behoben: Zwischenablage-Lesen beim
Einfügen (Ctrl+V, Mittelklick) blockierte bisher synchron im Event-Loop —
`glippy.Get` (500ms-Timeout über interne Goroutine+select) und danach ggf.
noch `wl-paste`/`xclip`/`xsel` (nochmal bis zu 500ms über context.WithTimeout)
liefen direkt in `HandleEvent` bzw. im Maus-Dispatch, sodass die UI im
Extremfall bis zu ~1-1,5s eingefroren ist (kein Tastendruck, keine
Neuzeichnung). Fix: neuer `pasteReadyEvent`-Typ (gleiches Muster wie
`redrawEvent`) plus zwei neue Editor-Methoden:
- `requestClipboardPaste(fallback [][]rune)` startet `readClipboard()` in
  einer eigenen Goroutine und postet das Ergebnis als `pasteReadyEvent`
  zurück in den Event-Loop.
- `handleClipboardPasteReady(ev pasteReadyEvent)` fügt `ev.lines` ein, oder
  `ev.fallback`, falls die Systemzwischenablage leer blieb.

Ctrl+V nutzt den internen Zwischenablage-Stand weiterhin sofort und synchron,
wenn er aktuell ist (`clipboardSynced == false`) — der asynchrone Pfad läuft
nur, wenn tatsächlich die Systemzwischenablage gelesen werden muss, mit dem
internen Stand als Fallback. Mittelklick geht immer über den asynchronen Pfad,
ohne internen Fallback (unverändertes Verhalten). Der Mittelklick-Dispatch
selbst bleibt in `main()` (nicht in eine Editor-Methode extrahiert) — das ist
Befund Nr. 18, bewusst nicht Teil dieses Fixes.

5 neue Tests (112 insgesamt), alle grün, `go vet` sauber. README/SPEC.md/
SPEC_INDEX.md/CODEBASE.md/CLAUDE.md/DECISIONS.md (D-016) aktualisiert.

✅ Vier weitere "mittel"-Befunde aus AUDIT_REPORT.md auf einmal umgesetzt
(Abschnitt 4, Empfehlung 5 — bewusst zusammen committet statt einzeln):
1. **hadFinalNewline-Ableitung** (Befund Nr. 9): Enter genau am Pufferende
   erzeugt eine neue leere letzte Zeile; ohne Fix ging diese beim nächsten
   Laden wieder verloren, weil `hadFinalNewline` sonst nur beim Laden gesetzt
   wurde. Fix: in `KeyEnter` wird `hadFinalNewline` auf `true` gesetzt, sobald
   die neue aktuelle Zeile sowohl leer als auch die letzte im Puffer ist.
2. **Tab rückt Auswahl ein statt zu löschen** (Befund Nr. 10): eine aktive,
   nicht-leere Auswahl wird bei Tab zeilenweise um 4 Leerzeichen eingerückt
   (Auswahl bleibt aktiv, mehrfaches Tab rückt weiter ein) statt gelöscht zu
   werden; eine leere (nulldimensionale) Auswahl fällt weiterhin auf normales
   Tab-Einfügen zurück. Shift+Tab-Ausrücken bewusst nicht mitgebaut (eigene,
   zurückgestellte Funktion).
3. **Statusmeldung bei nicht-atomarem Speichern** (Befund Nr. 12):
   `writeFileAtomic` meldet jetzt zusätzlich per `bool`, ob auf den direkten
   (nicht-atomaren) Schreibpfad zurückgefallen wurde (schreibgeschütztes
   Verzeichnis, Datei selbst aber beschreibbar); `saveFile` zeigt dann eine
   Statusleisten-Meldung statt still zu speichern.
4. **Warnung bei externer Dateiänderung** (Befund Nr. 13): neuer
   `promptExternalChangeConfirm`-Prompt plus `trySave`/`externallyModified`
   — vor dem Überschreiben der bereits offenen Datei (Ctrl+S, Speichern-und-
   Beenden) wird mtime/Größe gegen den beim Laden/letzten Speichern gemerkten
   Stand geprüft; bei Abweichung fragt qe nach, statt still zu überschreiben.
   Bewusst nicht für Speichern-unter auf ein anderes Ziel verdrahtet — das
   deckt die Überschreib-Rückfrage (Befund Nr. 11) bereits ab.

14 neue Tests, alle 107 Tests grün, Build/`go vet` sauber. README/SPEC.md/
SPEC_INDEX.md/CODEBASE.md/CLAUDE.md aktualisiert. Noch **nicht committet** —
soll laut Anweisung zusammen mit der SaveAs-Überschreib-Rückfrage (Befund
Nr. 11, siehe unten) in einem gemeinsamen Commit landen.

✅ Bug fixed: Save As überschrieb ein bereits existierendes Ziel kommentarlos,
auch wenn es nicht die aktuell geöffnete Datei war (AUDIT_REPORT.md, Befund
Nr. 11, mittel). Neuer Prompt-Typ `promptSaveAsOverwrite`: wenn der eingegebene
Pfad existiert *und* vom aktuell offenen `filename` abweicht, fragt qe vor dem
Schreiben nach (J=überschreiben, N=zurück zum Dateinamen-Prompt mit
beibehaltenem Text, Esc=abbrechen). Neuer Helper `performSaveAs` fasst den
eigentlichen Speichervorgang zusammen, von beiden Prompts aus aufgerufen. Das
erneute Speichern der bereits geöffneten Datei (normales Ctrl+S-Verhalten über
Ctrl+W) fragt weiterhin nicht nach. 5 neue Tests, alle 93 Tests grün, Build/
`go vet` sauber. README/SPEC.md/SPEC_INDEX.md/CODEBASE.md aktualisiert.

✅ Vier Features/Fixes auf einmal umgesetzt (AUDIT_REPORT.md-Empfehlung, Abschnitt 4):
1. **Auto-Einrückung bei Enter** (Prio 4): neue Zeile übernimmt die führende
   Einrückung (Leerzeichen/Tabs) des Textes vor dem Cursor, nicht der ganzen
   Zeile — Splitten mitten in der Einrückung dupliziert nur den Teil vor dem
   Cursor. Neuer Helper `leadingWhitespace`.
2. **Wortbewegung Ctrl+Left/Right** (Prio 5): neue Helper `nextWordBoundary`/
   `prevWordBoundary` (whitespace-getrennt, zeilenlokal), in `KeyLeft`/
   `KeyRight` per `ev.Modifiers()&tcell.ModCtrl` verdrahtet, mit Shift
   kombinierbar für Auswahl.
3. **Gehe zu Zeile Ctrl+L** (Prio 6): neuer `promptGoto`-Prompttyp, nur
   Ziffern-Eingabe, Enter validiert Bereich 1..Zeilenzahl, bei ungültiger
   Eingabe Statusmeldung statt Sprung.
4. **buildHighlights-Speicher** (Befund Nr. 5, schwerwiegend bei großen
   Dateien): `hlStyles` von `[][]tcell.Style` (ein Eintrag pro Rune) auf
   `[][]styleSpan` (zusammenhängende Lauflängen pro Zeile) umgestellt; neue
   Methode `styleAt` sucht per `sort.Search` binär statt direktem Index.
   Verhalten unverändert, nur die Speicherform.

16 neue Tests, alle 88 Tests grün, Build/`go vet` sauber. README/SPEC.md/
SPEC_INDEX.md/CODEBASE.md aktualisiert (Testanzahl 72 → 88).

✅ Feature shipped: Horizontales Scrollen. `Draw()` hatte bisher nur `scrollY`;
Zeichen jenseits der Terminalbreite wurden hart geclippt, ein Cursor dort
wurde nur per `HideCursor()` unsichtbar (AUDIT_REPORT.md, Befund Nr. 3). Neues
`scrollX`, folgt dem Cursor exakt wie `scrollY` — kein eigener Scroll-Key.
`drawLine` zeichnet relativ zu `scrollX`; ein Grapheme-Cluster, das an einem
Rand nicht ganz reinpasst, wird komplett übersprungen statt halb gezeichnet
(gleiche Regel wie bisher schon am rechten Rand, jetzt auch links). Mausklick-
Mapping um `scrollX` ergänzt. 3 neue Tests, alle 72 Tests grün, Build/`go vet`
sauber. README/SPEC.md/SPEC_INDEX.md/CODEBASE.md/CLAUDE.md aktualisiert.

✅ Feature shipped: Redo (Ctrl+Y). Undo hatte bisher nur einen einzigen Stack —
`applyUndo` verwarf den gepoppten Zustand endgültig (AUDIT_REPORT.md, Befund
Nr. 4). Neuer `redoStack`; `applyUndo` sichert den aktuellen Zustand dort,
bevor er überschrieben wird, `applyRedo` schiebt ihn unter Einhaltung des
bestehenden Undo-Caps zurück. Jeder neue Edit leert den Redo-Stack. 5 neue
Tests, alle 69 Tests grün, Build/`go vet` sauber. README/SPEC.md/
SPEC_INDEX.md/CODEBASE.md aktualisiert (inkl. der seit September veralteten
Testanzahl, 19 → 69).

✅ Bug fixed: Mausrad hatte keinerlei Wirkung — die Mouse-Dispatch-Kette in
`main()` kannte nur `Button1`/`2`/`3`, `tcell.WheelUp`/`WheelDown` fielen
durch und wurden verworfen, während `EnableMouse()` gleichzeitig das native
Terminal-Scrollback blockierte (AUDIT_REPORT.md, Befund Nr. 2). Neue Methode
`scrollWheel(delta, textHeight)` verschiebt `scrollY` um ±3 Zeilen, klemmt an
den Puffergrenzen und zieht den Cursor nur mit, wenn er sonst den sichtbaren
Bereich verlassen würde. 3 neue Tests, alle 64 Tests grün, Build/`go vet`
sauber. README-Maustabelle ergänzt.

✅ Bug fixed (2026-12-19): Nicht-UTF-8-Dateien (z.B. Latin-1, UTF-16) wurden
beim Öffnen still über U+FFFD-Ersatzzeichen beschädigt und beim Speichern
irreversibel in diesem Zustand zurückgeschrieben (AUDIT_REPORT.md, Befund
Nr. 1). `loadFile` prüft jetzt `utf8.Valid(data)` und bricht mit Fehler ab,
statt zu laden — main()'s bestehender fatal-load-error-Pfad (main.go:790-793)
fängt das unverändert ab, kein neuer Code dafür nötig. Regression test
`TestLoadFileRejectsInvalidUTF8`, alle 61 Tests grün, Build/`go vet` sauber.

## What's next

Things worth resolving next:
1. Whether the compiled `qe` binary and the two unrelated scratch files (`neu.txt`,
   `resumeclaude`) should be gitignored/removed from the working tree.
2. Combined commit + release build + push for the accumulated, currently
   uncommitted work: Befund Nr. 11 (SaveAs-Überschreib-Rückfrage) and Befunde
   Nr. 9/10/12/13 (hadFinalNewline, Tab-Einrücken, non-atomare Statusmeldung,
   externe Dateiänderung) — pending user confirmation.
3. Remaining AUDIT_REPORT.md findings not yet started: #6 (clipboard blocking
   reads), #7 (undo full-snapshot budget), #8 (buildHighlights full-rebuild
   cost), #14-#22 (various minor/strategic) — only on explicit request.
