# Audit-Bericht — qe

**Grundlage:** Research-Ergebnisse R0 und R1 (Code-Audit von `main.go`, v0.4.0, ~960 Zeilen, `package main`). Dieser Bericht verwendet ausschließlich die in R0/R1 dokumentierten Befunde, Schweregrade und Fundstellen.

## 1. Executive Summary

Der qe-Terminal-Editor ist in der Basis solide bis stark. Positiv dokumentiert sind: saubere, idiomatische Go-Fehlerbehandlung (Statusleisten-Meldungen, atomares Speichern mit aufgeräumten Temp-Dateien, getestete Exit-Abbrüche bei Save-Fehlern), korrektes Grapheme-Cluster-Rendering inkl. Wide-Runen und Tab-Expansion, ein durchdachtes Clipboard mit OSC-52/tmux-Passthrough/Socket/glippy/shell-Fallbacks sowie ~50 qualitativ hochwertige Tests mit Review-Bezug. Die gezielte Panic-Suche (leerer Puffer, Unicode, lange Zeilen, Dateiende ohne Newline) fand keine Absturzpfade; die Risiken liegen woanders.

Vier schwerwiegende bis kritische Befunde dominieren:
1. **Kritisch (Datenverlust):** Nicht-UTF-8-Dateien werden still und irreversibel über U+FFFD beschädigt (`loadFile`/`saveFile`).
2. **Schwerwiegend:** Mausrad-Events werden verworfen, obwohl `EnableMouse()` das Terminal-Scrollback blockiert.
3. **Schwerwiegend:** Kein horizontales Scrollen — der Cursor verschwindet bei Zeilen über Terminalbreite.
4. **Schwerwiegend:** Kein Redo — Undo ist endgültig.

Mittlere Befunde betreffen u.a. blockierende Clipboard-Lesezugriffe in der Event-Loop, Undo-Voll-Snapshots gegen das 64MB-Budget, die Speicher-/CPU-Kosten von `buildHighlights` (per-Rune-Stilraster + Voll-Retokenisierung), eingefrorenes `hadFinalNewline`, Tab, das eine Auswahl löscht statt einzurücken, SaveAs ohne Überschreib-Rückfrage, nicht-atomare Permission-Fallbacks, fehlende Warnung bei externer Dateiänderung, fehlende Tests für `buildHighlights` sowie veraltete Agent-Dokumentation.

Funktionsvergleich mit nano/micro/vim ergab 21 priorisierte fehlende Funktionen; die wichtigsten sind Redo (Prio 1), Mausrad-Scrollen (Prio 2), horizontales Scrollen (Prio 3), Auto-Einrückung (Prio 4), Wortbewegung (Prio 5) und Gehe zu Zeile (Prio 6).

## 2. Code-Qualitätsbefunde

### 2.1 Kritisch

| Nr. | Ort / Fundstelle | Beschreibung | Schweregrad |
|-----|------------------|--------------|-------------|
| 1 | `main.go`: `loadFile`, `saveFile` | `os.ReadFile` → `string(data)` → `[]rune(l)` ersetzt ungültige UTF-8-Bytes still durch U+FFFD; beim Speichern wird UTF-8 geschrieben. Latin-1-Dateien oder UTF-16-BOM-Dateien werden beim normalen Öffnen+Speichern irreversibel verändert, ohne Warnung. Verbesserung: `utf8.Valid(data)` prüfen und vor dem Laden warnen bzw. die Datei read-only öffnen; BOM-Varianten erkennen. | kritisch (Datenverlust) |

### 2.2 Schwerwiegend

| Nr. | Ort / Fundstelle | Beschreibung | Schweregrad |
|-----|------------------|--------------|-------------|
| 2 | `main.go`: `main()` EventMouse-Dispatch; `screen.EnableMouse()` | Der Switch prüft nur Button1/Button2/Button3; `tcell.ButtonWheelUp/Down` fallen durch alle Zweige und werden verworfen. Da `EnableMouse()` das Mouse-Capture aktiviert, blockiert qe gleichzeitig das native Terminal-Scrollback — das Rad ist komplett funktionslos. Verbesserung: WheelUp/Down-Cases ergänzen (scrollY um 2-3 Zeilen verschieben, Cursor ggf. mitziehen). | schwerwiegend |
| 3 | `main.go`: `Draw`, `drawLine` | Es existiert nur `scrollY`; Zeichen jenseits der Terminalbreite werden geclippt, und wenn der Cursor (cx >= width) außerhalb liegt, wird `HideCursor()` aufgerufen. Bei Zeilen länger als der Bildschirm editiert der Nutzer blind und sieht weder Text noch Cursor. Verbesserung: `scrollX`-Offset einführen, `drawLine` und Cursor-Mapping (`cellColumnAt`/`runeIndexAtCell`) darauf beziehen, bei Cursorbewegung nachführen. | schwerwiegend |
| 4 | `main.go`: `pushUndo`/`applyUndo` | Es gibt nur einen Undo-Stack; `applyUndo` poppt den Snapshot und verwirft ihn — ein Redo-Stack fehlt komplett. Nach Ctrl+Z ist der wiederhergestellte Zustand bei der nächsten Editierung endgültig verloren. Verbesserung: parallelen `redoStack` führen; bei `applyUndo` den gepoppten Zustand dorthin schieben, bei jedem neuen Edit (`pushUndo`) `redoStack` leeren; Tasten z.B. Ctrl+Y. | schwerwiegend |
| 5 | `main.go`: `buildHighlights` (`hlStyles`-Allokation) | `hlStyles` ist als `[][]tcell.Style` pro Rune des gesamten Puffers angelegt. `tcell.Style` ist eine mehrwortige Struktur (grob 16-24 Bytes); bei einer 1-Mio-Zeichen-Datei kommen so ~16-24 MB zusätzlich zum Puffer hinzu, bei 10 Mio Zeichen grob 160-240 MB. Der Speicher wird unabhängig vom sichtbaren Ausschnitt für den ganzen Puffer gehalten. Verbesserung: Stile als Token-Spannen (Start/Ende/Stil) pro Zeile speichern statt pro Rune, oder nur den sichtbaren Bereich highlighten. | schwerwiegend (bei großen Dateien) |

### 2.3 Mittel bis schwerwiegend

| Nr. | Ort / Fundstelle | Beschreibung | Schweregrad |
|-----|------------------|--------------|-------------|
| 6 | `main.go`: `readClipboard`, `readGlippyClipboard`, `main()` Button2, `HandleEvent` KeyCtrlV | `glippy.Get` läuft in einer Goroutine mit 500ms-Timeout, danach `wl-paste`/`xclip`/`xsel` im selben 500ms-Context — alles synchron im Event-Loop. Im Worst Case friert die UI ~0,5-1,5s pro Paste ein. Verbesserung: asynchrones Lesen mit Callback-Event (analog `redrawEvent`) oder zumindest Mittelklick denselben Synced-Check wie Ctrl+V verwenden. | mittel bis schwerwiegend |
| 7 | `main.go`: `pushUndo`, `undoStateSize`, `maxUndoBytes`/`maxUndoStates` | Jeder Undo-Schritt deep-copiert den gesamten Puffer; `maxUndoBytes=64MB`. Bei einer 10MB-Datei bleiben dadurch nur ~6 Undo-Schritte übrig, obwohl `maxUndoStates=1000` suggeriert wird — die Undo-Tiefe sinkt bei großen Dateien drastisch und unbemerkt. Verbesserung: Copy-on-Write-Zeilensharing (unveränderte Zeilen-Slices teilen) oder Reverse-Deltas; alternativ Budget-Hinweis in der Statuszeile. | mittel bis schwerwiegend (größenabhängig) |

### 2.4 Mittel

| Nr. | Ort / Fundstelle | Beschreibung | Schweregrad |
|-----|------------------|--------------|-------------|
| 8 | `main.go`: `buildHighlights`, `Draw`, `markChanged`, `scheduleRedraw` | `Draw` prüft `hlDirty && time.Since(hlDebounce) >= 100ms`; `markChanged` setzt `hlDebounce` und plant via `scheduleRedraw(highlightDebounce+10ms)` ein `redrawEvent`. Rebuild frühestens 100ms nach der letzten Taste, maximal einmal pro 100ms-Fenster — aber immer über den GESAMTEN Puffer (String-Build O(n), chroma-Tokenise O(n), Neuallokation von `[][]tcell.Style`). Bei 1MB+ Dateien kostet ein Rebuild spürbare Zehner- bis Hundertermilliseconds und wiederholt sich nach jeder Tipp-Pause. Verbesserung: viewport-basiertes oder zeilenweises inkrementelles Highlighting; Styles als kompakteren Typ speichern. | mittel |
| 9 | `main.go`: `loadFile`/`saveFile`/`HandleEvent` (KeyEnter) | `hadFinalNewline` wird nur beim Laden gesetzt und spiegelt nicht nach: Enter am Pufferende erzeugt eine leere Schlusszeile, aber `hadFinalNewline=false` lässt das finale Newline beim Speichern weg — die leere Zeile 'verschwindet' beim Reload. Umgekehrt bleibt `hadFinalNewline=true` erhalten, wenn der Nutzer die letzte Zeile löscht. Verbesserung: Flag beim Editieren ableiten (Puffer endet auf leerer Zeile ⇒ finales Newline) oder wie vim ein explizites noeol-Flag mit Statusanzeige. | mittel |
| 10 | `main.go`: `HandleEvent` KeyTab | Bei `selActive` wird zuerst `deleteSelection()` ausgeführt — Tab löscht also die Auswahl, statt sie einzurücken. Verbesserung: bei aktiver nicht-leerer Auswahl alle betroffenen Zeilen um `tabWidth` einrücken (mit Undo-Snapshot) statt zu löschen. | mittel (UX) |
| 11 | `main.go`: `HandlePrompt` `promptSaveAs`, `saveFile` | Enter übernimmt den Dateinamen und speichert sofort; existiert die Datei bereits, wird sie kommentarlos überschrieben (auch Dateien, die nicht der aktuelle Buffer sind). Verbesserung: bei existierendem Ziel nachfragen (überschreiben J/N) oder zumindest die Größe/mtime anzeigen. | mittel |
| 12 | `main.go`: `writeFileAtomic` | Sowohl bei CreateTemp-ErrPermission als auch bei Rename-ErrPermission wird auf direktes `os.WriteFile(target)` zurückgefallen — dann ohne temp+rename, d.h. ein Abbruch/Absturz mittendrin kann die Originaldatei beschädigen. Verbesserung: im Fallback wenigstens die Schreibgröße minimieren oder den Nutzer per Statusmeldung über den nicht-atomaren Pfad informieren. | mittel |
| 13 | `main.go`: `loadFile`, `saveFile` | Wird die Datei während der qe-Sitzung extern geändert (anderer Editor, git checkout), überschreibt `saveFile` sie still. Es gibt keinen mtime/Größen-Vergleich seit dem Laden. Verbesserung: mtime+size beim Laden merken und vor dem Speichern abgleichen; bei Abweichung nachfragen. | mittel |
| 14 | `main_test.go` (Abwesenheit); `main.go`: `buildHighlights`, `tokenStyle` | Für das Kernfeature Syntax-Highlighting existiert kein Test: Token→Zellen-Mapping, Multiline-Tokens (row/col-Weiterzählung), Coalesce, Fehlerpfad Tokenise, Lexerauswahl per Dateiname sind ungetestet. Verbesserung: SimulationScreen-Tests mit bekanntem Go-Snippet und erwarteten Stilen an Schlüsselpositionen. | mittel |
| 15 | `AGENTS.md`, `CLAUDE.md`, `vibe/CODEBASE.md` vs. `main_test.go` | AGENTS.md behauptet 'Currently there are no tests in this project', CLAUDE.md 'There are no tests yet', vibe/CODEBASE.md zählt '19 tests' und 'Integration tests: absent'. Tatsächlich enthält main_test.go ~50 Tests inkl. dreier `tcell.SimulationScreen`-Draw-Tests. Verbesserung: alle drei Dateien aktualisieren; CLAUDE.md/AGENTS.md-Testabschnitte streichen oder generisch formulieren. | mittel (Prozess) |
| 16 | `main.go`: `HandleEvent` KeyTab vs. `graphemeCellWidth`/`cellColumnAt` | Tab-Stopps werden aus `cursorX` (Rune-Index) berechnet; `cursorX` zählt Runen, nicht Anzeige-Spalten. Stehen vor dem Cursor Tabs oder Breitzeichen, landet die eingefügte Tab-Leerrung nicht am visuellen Tab-Stopp, den `drawLine`/`graphemeCellWidth` anzeigen. Verbesserung: `cellColumnAt(line, cursorX)` als Basis für die Tab-Stopp-Berechnung verwenden. | mittel |
| 17 | `main.go`: `loadFile` | Dateien werden vollständig in den Speicher geladen mit mehrfacher Konvertierungskette (os.ReadFile-Bytes + string + Split + []rune pro Zeile ≈ 2-4x Dateigröße als Spitze); kein Streaming und keine Obergrenze mit Warnung. Eine 100MB-Datei belegt temporär mehrere hundert MB. Verbesserung: zeilenweises Einlesen per bufio.Scanner oder eine Größenwarnung vor dem Laden. | mittel |
| 18 | `main_test.go`, `main.go`: `HandlePrompt` (`promptSearch`), `EventMouse`, `HandleEvent` PgUp/PgDn | Ungetestet: der komplette promptSearch-Zweig, `n`/`N` und unbekannte Tasten in `promptSaveExit`, der gesamte Maus-Dispatch (Logik in `main()` statt in Editor-Methode) sowie PgUp/PgDn, obwohl SimulationScreen verfügbar wäre. Verbesserung: Maus-Dispatch in eine Editor-Methode extrahieren und Sim-Screen-Tests für PgUp/PgDn ergänzen. | mittel |
| 19 | `vibe/reviews/backlog.md` | Das Backlog listet RFX-P2-001 (Save-Fehler verschluckt), RFX-P2-002 (doppeltes Clipboard-Lesen beim Mittelklick) und RFX-P3-001 (pushUndo bei No-Op-Edits) als outstanding, aber alle drei sind im aktuellen Code nachweislich behoben. Verbesserung: Backlog-Einträge als resolved markieren. | mittel (Prozess-Doku) |
| 20 | `main.go`: `readGlippyClipboard` | Pro Aufruf wird eine Goroutine gestartet, die `glippy.Get` aufruft; bei blockierendem `glippy.Get` bleibt diese Goroutine bis zum Prozessende hängen; wiederholtes Pasten akkumuliert hängende Goroutines. Verbesserung: Ergebnis prozessweit cachen oder Blockierung durch einmalige Initialisierung begrenzen. | mittel (R1); R0: gering |
| 21 | `main.go`: `cellColumnAt`, `runeIndexAtCell`, `Draw` | Beide Funktionen konvertieren pro Draw-Frame die gesamte Zeile von `[]rune` nach string (`uniseg.NewGraphemes(string(line))`), auch wenn nur der sichtbare Prefix gezeichnet wird. Bei einer sehr langen Zeile bedeutet das pro Draw eine große Allokation plus vollständige Grapheme-Iteration bis zum Cursor. Verbesserung: Zellbreiten pro Zeile cachen (invalidieren bei Edit) oder Iteration mit frühem Abbruch über eine vorberechnete Spaltenmap. | mittel (R0); R1: gering (nur bei pathologisch langen Zeilen) |
| 22 | `main.go` gesamt | Alles in einer Datei (~960 Zeilen) und `HandleEvent` (~243 Zeilen Switch) plus untestbarer `main()`-Dispatch — bei geplantem Funktionszuwachs wird die Ein-Datei-Struktur zum Bremsklotz. Verbesserung: Aufteilung in editor.go, clipboard.go, highlight.go, input.go im selben Package (`package main`). | mittel (strategisch) |

### 2.5 Gering

| Nr. | Ort / Fundstelle | Beschreibung | Schweregrad |
|-----|------------------|--------------|-------------|
| 23 | `main.go`: `HandleEvent` KeyBackspace/KeyDelete vs. `drawLine`/`uniseg` | Rendering und Cursor-Mapping behandeln Grapheme korrekt, aber Backspace/Delete entfernen einzelne Runen: Emoji-ZWJ-Sequenzen oder Combining-Folgen brauchen mehrere Backspaces und zerfallen visuell zwischendurch. Verbesserung: beim Backspace rückwärts die Cluster-Grenze via uniseg bestimmen und bis dorthin löschen. | gering-mittel |
| 24 | `main.go`: `markChanged`/`Draw` | Da `hlDebounce` bei jeder Taste neu gestempelt wird, läuft `buildHighlights` erst nach einer 100ms-Pause; bei zügigem Dauer-Tippen bleibt der Text beliebig lange unhighlighted. Verbesserung: zusätzliches Max-Alter (z.B. Zwangs-Rebuild nach 500ms unabhängig vom Debounce). | gering |
| 25 | `main.go`: `dropOldestUndo`, `pushUndo` | `e.undoStack = e.undoStack[1:]` verschiebt nur den Startzeiger; die entfernten Snapshots bleiben im zugrunde liegenden Array referenziert, bis ein append reallokiert. Der `undoBytes`-Zähler meldet Speicher als freigegeben, der tatsächlich noch resident ist. Verbesserung: Element explizit nullen und per copy() vorwärts schieben oder Ringpuffer verwenden. | gering |
| 26 | `main.go`: `applyUndo`, `bufferHash` | Wenn `savedSet` true ist, wird nach jedem Ctrl+Z der komplette Puffer gehasht, um das dirty-Flag zu bestimmen. Verbesserung: dirty-Vergleich gegen den wiederhergestellten Snapshot statt Vollhash (Hash im Snapshot mitspeichern). | gering |
| 27 | `main.go`: `writeClipboard` (Socket-Zweig) | `net.Dial` auf dem Unix-Socket und `conn.Write` laufen ohne Timeout/Deadline; ein blockierender Socket-Server friert die UI beim Kopieren ein. Der Read-Pfad hat dagegen ein 500ms-Context. Verbesserung: `net.DialTimeout` + `conn.SetWriteDeadline` (z.B. 500ms analog `clipboardTimeout`). | gering |
| 28 | `main.go`: `writeClipboard` vs. `readClipboard` | Die Write-Fallback-Kommandos (`wl-copy`/`xclip`/`xsel` per `cmd.Run()`) haben keinen Timeout; ein hängendes Tool blockiert die Event-Loop unbegrenzt. Verbesserung: `CommandContext` auch hier verwenden. | gering |
| 29 | `main.go`: `main()` EventMouse | Bei aktivem `promptSearch`/`promptSaveAs` verschieben Klicks trotzdem Cursor und Auswahl, während `Draw` den Cursor in die Prompt-Zeile zeichnet. Verbesserung: Maus-Events bei `prompt != promptNone` verwerfen oder Prompt abbrechen. | gering |
| 30 | `main.go`: `main()` EventMouse (Button1-Drag) | Die Auswahl endet am sichtbaren Rand; Drag über den Rand scrollt nicht. Verbesserung: bei Drag mit Zeile 1 bzw. height-2 `scrollY` anpassen. | gering |
| 31 | `main.go`: `main()` vs. `writeFileAtomic` | `main()` nutzt `os.IsNotExist(err)`, `writeFileAtomic` nutzt `errors.Is(err, fs.ErrNotExist)`. Verbesserung: auf `errors.Is` vereinheitlichen. | gering |
| 32 | `main.go`: `main()` KeyCtrlZ | tcell fängt Ctrl+Z ab, SIGTSTP (Terminal-Suspend) ist nicht erreichbar; kein alternativer Suspend-Bind. Verbesserung: dokumentieren oder Suspend auf eine andere Taste legen. | gering |
| 33 | `main.go`: `HandlePrompt` `promptSaveExit` | Nur j/J/y/Y, n/N und Esc sind behandelt; Enter tut nichts. Verbesserung: Enter wie j behandeln. | gering |
| 34 | `main.go`: `loadFile`, `graphemeCellWidth` | CR-only-Dateien (klassisches Mac) werden nicht erkannt; lone CR bleibt als Rune in der Zeile und rendert als Müllzelle. Außerdem normalisiert `crlf` global über `strings.Contains`: gemischte LF-/CRLF-Dateien werden komplett nach CRLF normalisiert. Verbesserung: reines CR wie LF behandeln oder warnen; Zeilenenden pro Zeile speichern oder crlf nur bei einheitlichem Vorkommen setzen. | gering |
| 35 | `main.go`: `pasteClipboard` | Bei `emptySingle` mit aktiver nicht-leerer Auswahl wird `pushUndo` + `deleteSelection` ausgeführt und dann ohne Einfügen zurückgekehrt — die Auswahl ist weg, obwohl nichts eingefügt wurde. Verbesserung: `emptySingle` generell als No-Op behandeln. | gering |
| 36 | `main.go`: `main()` EventKey-Switch; `main_test.go` | Ctrl+A/Ctrl+Z/Ctrl+S/Ctrl+W/Ctrl+F/Ctrl+G werden inline im Event-Loop behandelt statt in Editor-Methoden — dadurch hat z.B. der Ctrl+A-Handler null Testabdeckung. Verbesserung: Handler in Methoden auslagern (analog HandleEvent). | gering |
| 37 | `main.go`: `main()` EventKey, `HandleEvent` | Beide setzen `lastWasRune=false` bei Nicht-Rune-Keys. Verbesserung: an einer Stelle (HandleEvent) konzentrieren. | gering |
| 38 | `AGENTS.md` | AGENTS.md listet unter Dependencies nur tcell und chroma (glippy fehlt) und beschreibt den Clipboard-Pfad ohne glippy/OSC52. Key-Bindings-Abschnitte sind unvollständig. Verbesserung: AGENTS.md an CODEBASE.md angleichen. | gering |
| 39 | `main.go`: `writeClipboard` (Socket-Zweig) | Fehler beim Dial und beim Write auf dem Unix-Socket werden still ignoriert (Fehler → einfach weiter zum nächsten Fallback). Verbesserung: Socket-Fehlerursache in die Statusmeldung aufnehmen, wenn nachfolgende Pfade ebenfalls scheitern. | gering |
| 40 | `main.go`: `main()` Button2 vs. `HandleEvent` KeyCtrlV | Ctrl+V fällt bei leerer/unerreichbarer System-Zwischenablage auf die interne Clipboard zurück, der Mittelklick jedoch nicht — `readClipboard` liefert nil und `pasteClipboard(nil)` tut still nichts. Verbesserung: Mittelklick auf dieselbe Fallback-Logik wie Ctrl+V führen. | gering |
| 41 | `main.go`: `drawLine`, `cellColumnAt` | Beide konvertieren pro Draw-Frame die gesamte Zeile von `[]rune` nach string. Verbesserung: Konvertierung cachen (pro Zeile mit Dirty-Flag). | gering |
| 42 | `main.go`: `Draw` | Bei degeneriert kleiner Terminalhöhe (height <= statusBars=2) wird textHeight <= 0; die Scroll-Anpassung produziert scrollY-Werte jenseits des Puffers, Top- und Bottom-Bar fallen auf dieselbe Zeile. Verbesserung: Mindestgröße abfangen und textHeight auf >= 1 klemmen. | gering |
| 43 | `main.go`: `writeOSC52Clipboard` vs. README.md/CLAUDE.md | `GLIPPY_DISABLE_OSC52` wird abgefragt, ist aber nicht dokumentiert. Verbesserung: in die README-Clipboard-Sektion aufnehmen. | gering |
| 44 | `main.go`: `HandlePrompt` `promptSaveAs` | Bei Enter mit leerem `promptInput` passiert nichts: kein Speichern, keine Meldung, der Prompt bleibt offen. Verbesserung: kurze Statusmeldung oder Prompt schließen. | gering |
| 45 | `main.go`: `HandlePrompt` `promptSaveAs` | Nach der Dateinamensübernahme werden `hlDirty=true` und `hlDebounce=now` gesetzt, aber kein `scheduleRedraw` aufgerufen; der Rebuild läuft erst bei der nächsten Nutzeraktion. Verbesserung: `scheduleRedraw(highlightDebounce+10ms)` ergänzen. | gering |
| 46 | `main.go`: `buildHighlights` | Ein Tokenise-Fehler von chroma wird still geschluckt; das Highlighting verschwindet kommentarlos. Verbesserung: `setStatusMsg` mit Hinweis. | gering |
| 47 | `main.go`: `writeFileAtomic` | fsync't die temporäre Datei, aber nicht das übergeordnete Verzeichnis nach dem Rename; ein SIGKILL hinterlässt versteckte Temp-Dateien (`.name.qe-*`) dauerhaft, da kein Aufräumen beim Programmstart. Verbesserung: Verzeichnis-fsync nach Rename; verwaiste .qe-*-Dateien beim Start entfernen. | gering |
| 48 | `main.go`: Signal-Goroutine | Die Goroutine, die auf `sigCh` wartet, blockiert nach Editor-Exit dauernd; da der Prozess endet, rein kosmetisch. Alle anderen Ressourcenpfade sauber (screen.Fini via defer, removeTemp in allen Fehlerpfaden, keine FD-Lecks). | gering/Info |
| 49 | `vibe/ARCHITECTURE.md`, `vibe/CODEBASE.md`, `vibe/TASKS.md`, `vibe/SPEC.md` | Kleinere Veraltungen: ARCHITECTURE.md führt uniseg als indirect (direkte require in go.mod); CODEBASE.md nennt 19 Tests (real ~50) und einen Import-Block ohne glippy/uniseg; TASKS.md nennt 19 Tests und offene .gitignore-Fragen; SPEC.md Undo-Sektion nennt nur den 1000-States-Cap, nicht das 64MB-Byte-Budget. Verbesserung: bei der nächsten Doku-Pflege angleichen. | gering |
| 50 | `main.go`: `main()` Key-Bindings | qe folgt gemischt Windows/Notepad-Konventionen (Ctrl+A/F/W/Z) statt nano/Pico-Konventionen; Ctrl+Z kann nicht suspendieren. Alles in README dokumentiert. Verbesserung: optionalen Suspend-Key anbieten und Konventionswahl prominent erklären. | gering/Info |
| 51 | `main.go`: `HandleEvent`/`Draw` | Ergonomie-Sammelbefund: Left/Right wechseln am Zeilenanfang/-ende nicht in die Nachbarzeile; Up/Down merken sich keine gewünschte Spalte; kein Shift+Tab; kein Maus-Autoscroll; kein Doppelklick/Dreifachklick; Prompt-Eingaben ohne Pfeiltasten; Save-As ohne Pfad-Vervollständigung; Statuszeile ohne Spaltennummer/Prozentposition; keine Erkennung externer Dateiänderungen. | gering |

### 2.6 Positiv-Befunde (Auszug)

- **Keine Panic-Pfade gefunden:** Die Invariante 'lines hat immer mindestens eine (ggf. leere) Zeile' wird durchgängig gehalten (loadFile, deleteSelection, F8, pasteClipboard); Randfälle (leerer Puffer, Unicode-Offsets, Dateiende ohne Newline, Ctrl+G ohne Suche, Mausklick jenseits Zeilenende) sind abgesichert und größtenteils testabgedeckt.
- **Atomares Speichern:** `writeFileAtomic` erhält Symlinks (EvalSymlinks) und Dateimode (Chmod), schreibt über Temp+Rename mit fsync, hat einen dokumentierten Nicht-Atomar-Fallback und räumt in allen Fehlerpfaden auf; `saveWithStatus` meldet Fehler an allen drei Call-Sites und bricht `exitAfterSave` bei Fehler ab (RFX-P2-001 behoben).
- **OSC-52-Clipboard-Kette:** Korrektes tmux-DCS-Passthrough mit ESC-Verdopplung, Größenlimit (`osc52MaxBytes=74994`) mit Fehlermeldung, `GLIPPY_DISABLE_OSC52`-Respekt und `/dev/tty`-Schreibung; Fallback-Kette vollständig; RFX-CB-001 bis RFX-CB-004 im Code nachweislich behoben.
- **Testfundament:** ~50 Tests decken Auswahl/SelBounds, Suche (inkl. Unicode-Byte-Offset-Regression), Laden/Speichern (BOM, CRLF, Trailing-Newline, Mode, Symlink, keine Temp-Reste), Undo (Gruppierung, Cap, Byte-Budget, Dirty-Restore), Clipboard-Socket, OSC52-Sequenz/Größenlimit, Paste und Grapheme-Rendering (SimulationScreen) ab.

## 3. Priorisierte Liste fehlender Funktionen

> Hinweis: R1 verwendet teilweise eine abweichende Prioritätsnummerierung (z.B. Auto-Einrückung als Priorität 3, horizontales Scrollen als Priorität 6); die Inhalte sind identisch. Die folgende Nummerierung folgt der vollständigen Liste aus R0.

### 3.1 Übersicht

| Prio | Funktion | Aufwand | Nutzerwert |
|------|----------|---------|------------|
| 1 | Redo | gering | sehr hoch |
| 2 | Mausrad-Scrollen | gering | hoch |
| 3 | Horizontales Scrollen | mittel | hoch |
| 4 | Auto-Einrückung bei Enter | gering | hoch |
| 5 | Wortbewegung (Ctrl+Left/Right) | gering | hoch |
| 6 | Gehe zu Zeile | gering | mittel-hoch |
| 7 | Ersetzen (Suchen & Ersetzen) | mittel | hoch |
| 8 | Soft-Wrap (Zeilenumbruch) | mittel bis schwer | hoch |
| 9 | Einrücken/Ausrücken von Auswahl (Tab/Shift+Tab) | gering-mittel | mittel-hoch |
| 10 | Spaltenanzeige in der Statuszeile | sehr gering | mittel |
| 11 | Zeilennummern-Toggle | sehr gering | gering-mittel |
| 12 | Rückwärtssuche und Suchoptionen | gering | mittel |
| 13 | Syntax-Highlighting-Auswahl per Sprache | gering | mittel |
| 14 | Doppelklick = Wortauswahl, Dreifachklick = Zeilenauswahl | gering-mittel | mittel |
| 15 | Konfigurationsdatei | mittel | mittel-hoch |
| 16 | Mehrere Dateien/Buffer | hoch | mittel-hoch |
| 17 | Befehlspalette | hoch | mittel |
| 18 | Multi-Cursor | sehr hoch | mittel |
| 19 | Makro-Aufzeichnung | hoch | gering |
| 20 | Statuszeilen-Anpassung | gering-mittel | gering |
| 21 | Hilfe-Screen | gering | gering-mittel |

### 3.2 Details (Prio 1-10)

#### Prio 1 — Redo
- **Vergleich:** nano (M-E), micro (Ctrl+Y), vim (Ctrl+R) — qe hat nichts.
- **Begründung:** Undo ohne Redo ist die größte funktionale Abweichung von jedem etablierten Editor; nach versehentlichem Mehrfach-Ctrl+Z sind Eingaben verloren.
- **Aufwand / Nutzerwert:** gering (~40-60 Zeilen) / sehr hoch.
- **Implementierungshinweis:** parallelen `redoStack` führen; bei `applyUndo` den gepoppten Zustand dorthin schieben, bei jedem neuen Edit (`pushUndo`) `redoStack` leeren; Tasten z.B. Ctrl+Y; Tests ergänzen.

#### Prio 2 — Mausrad-Scrollen
- **Vergleich:** nano (-m), micro, vim (mouse=a) scrollen per Rad.
- **Begründung:** Maus ist bereits aktiviert und blockiert Terminal-Scrollback — ohne Wheel-Handling ist das ein Nettoverlust.
- **Aufwand / Nutzerwert:** gering (zwei Cases im EventMouse-Switch, scrollY ±2-3, Cursor-Clamping) / hoch.
- **Implementierungshinweis:** `tcell.ButtonWheelUp/Down`-Cases im `main()` EventMouse-Switch ergänzen, `scrollY` um 2-3 Zeilen verschieben, Cursor ggf. mitziehen.

#### Prio 3 — Horizontales Scrollen
- **Vergleich:** nano/micro/vim scrollen horizontal nach, wenn der Cursor die Zeile verlässt.
- **Begründung:** Ohne es verschwindet der Cursor bei langen Zeilen (Korrektheit).
- **Aufwand / Nutzerwert:** mittel (scrollX-Status, drawLine-Offset, Cursor-Mapping, Maus-Klick-Umrechnung, Tests) / hoch.
- **Implementierungshinweis:** `scrollX`-Offset einführen, `drawLine` und Cursor-Mapping (`cellColumnAt`/`runeIndexAtCell`) darauf beziehen, bei Cursorbewegung nachführen.

#### Prio 4 — Auto-Einrückung bei Enter
- **Vergleich:** nano (autoindent default), micro, vim (autoindent).
- **Begründung:** qe ist ein Code-Editor mit Syntax-Highlighting; ohne Einrückungsübernahme ist jede Codezeile manuell einzurücken.
- **Aufwand / Nutzerwert:** gering (~15-20 Zeilen) / hoch.
- **Implementierungshinweis:** führende Whitespace der aktuellen Zeile in die neue Zeile kopieren, Undo-Gruppierung beachten.

#### Prio 5 — Wortbewegung (Ctrl+Left/Right)
- **Vergleich:** nano (M-Space), micro (Alt+Pfeile), vim (w/b/e).
- **Begründung:** Zeichenweise navigieren ist bei längeren Zeilen der häufigste Friction-Punkt; qe hat nicht mal Left/Right-Wrap über Zeilengrenzen.
- **Aufwand / Nutzerwert:** gering (~30-40 Zeilen) / hoch.
- **Implementierungshinweis:** Wortgrenzen-Scan in `[]rune` (Unicode via uniseg), Shift-Variante für Auswahl.

#### Prio 6 — Gehe zu Zeile
- **Vergleich:** nano ^_/^T, micro, vim :n.
- **Begründung:** Bei Log-Dateien und Compiler-Meldungen ist das die schnellste Navigation; qe zeigt Zeilennummern an, kann aber nicht dorthin springen.
- **Aufwand / Nutzerwert:** gering (vierter promptKind + Ziffern-Validierung + Cursor/scrollY-Setzung; Prompt-Infrastruktur existiert schon) / mittel-hoch.
- **Implementierungshinweis:** vorhandene Prompt-Maschinerie wiederverwenden (analog promptSaveAs).

#### Prio 7 — Ersetzen (Suchen & Ersetzen)
- **Vergleich:** nano ^\, micro (search+replace), vim :s.
- **Begründung:** qe hat nur Vorwärtssuche; Ersetzen ist eine der häufigsten Editor-Operationen überhaupt.
- **Aufwand / Nutzerwert:** mittel (Ersetzen-Prompt mit Bestätigung pro Treffer/Alle, Undo-Snapshots pro Ersetzung, Auswahl-Interaktion) / hoch.
- **Implementierungshinweis:** auf `searchFrom`/`HandlePrompt` aufbauen.

#### Prio 8 — Soft-Wrap (Zeilenumbruch)
- **Vergleich:** nano -W/$, micro (wrap default), vim :set wrap.
- **Begründung:** Aktuell werden lange Zeilen hart geclippt — unbrauchbar für Prosa, Markdown, Logs.
- **Aufwand / Nutzerwert:** mittel bis schwer (Rendering mehrerer Screen-Zeilen pro Pufferzeile, Cursor-Mapping, Auswahl, Suche und Maus anpassen) / hoch.
- **Implementierungshinweis:** nach horizontalem Scrollen bewerten.

#### Prio 9 — Einrücken/Ausrücken von Auswahl (Tab/Shift+Tab)
- **Vergleich:** nano/micro/vim rücken markierte Zeilen mit Tab ein.
- **Begründung:** qe löscht bei Tab die Auswahl — doppelt schmerzhaft, weil Code-Blöcke häufig verschoben werden.
- **Aufwand / Nutzerwert:** gering-mittel (zeilenweise Spaces einfügen/entfernen im Auswahlbereich, ein Undo-Snapshot) / mittel-hoch.
- **Implementierungshinweis:** korrigiert zugleich das konventionelle Fehlverhalten aus Befund 10.

#### Prio 10 — Spaltenanzeige in der Statuszeile
- **Vergleich:** nano zeigt 'Lin,Col', micro Position, vim ruler.
- **Begründung:** qe zeigt nur 'Line X/Y' — die Spalte fehlt, obwohl cursorX vorhanden ist; für Code-Style-Guides (Spalte 80/100) unverzichtbar.
- **Aufwand / Nutzerwert:** sehr gering (ein fmt.Sprintf-Feld in Draw) / mittel.

### 3.3 Weitere fehlende Funktionen (Prio 11-21)

| Prio | Funktion | Begründung | Implementierungshinweis | Aufwand | Nutzerwert |
|------|----------|------------|-------------------------|---------|------------|
| 11 | Zeilennummern-Toggle | Der Gutter (2-8 Spalten) ist fix und frisst bei schmalen Terminals Editierfläche. | Bool-Flag + gw=0-Pfad in Draw und Maus-Dispatch; Maus-Klick-Berechnung muss gw=0 korrekt behandeln. | sehr gering | gering-mittel |
| 12 | Rückwärtssuche und Suchoptionen | qe kann nur vorwärts case-sensitiv suchen; Treffer werden nicht hervorgehoben. | `searchFrom` mit Richtungsparameter; Highlight des Treffers in Draw. | gering | mittel |
| 13 | Syntax-Highlighting-Auswahl per Sprache | Lexer wird nur per Dateiname gewählt; neue Dateien ohne Namen und falsche Extensionen bekommen kein Highlighting. | chroma lexers.Get/Analyse + Auswahl-Prompt; `hlDirty`-Neuberechnung existiert schon. | gering | mittel |
| 14 | Doppelklick = Wortauswahl, Dreifachklick = Zeilenauswahl | qe hat Drag-Auswahl, aber keine Worterkennung per Doppelklick. | tcell liefert keine Click-Count-Events direkt; Zeitfenster selbst tracken. | gering-mittel | mittel |
| 15 | Konfigurationsdatei | tabWidth, Farben, Tasten, Maus, Statuszeile sind alle hartkodiert; QE_*-Env-Variablen sind die einzige Konfiguration. | Formatwahl z.B. JSON/TOML, Parser, Optionen-Struktur, Defaults. | mittel | mittel-hoch |
| 16 | Mehrere Dateien/Buffer | qe kann genau eine Datei; zusätzliche CLI-Argumente werden still ignoriert. | Buffer-Liste, Bufferwechsel-UI, per-Buffer-Zustand inkl. Undo/Clipboard/Selection. | hoch | mittel-hoch |
| 17 | Befehlspalette | Mit wachsender Funktionenzahl wird eine entdeckbare Kommando-Schicht wertvoller; Statusleiste ist an ihrer Grenze (Hinweise werden abgeschnitten). | fuzzy-Suche über Befehle, UI-Overlay, Dispatch-Tabelle; löst zugleich das Statusleisten-Überlaufproblem. | hoch | mittel |
| 18 | Multi-Cursor | Power-Feature für strukturierte Edits; das gesamte Modell (ein cursorX/Y, ein Anker, isInSelection) ist auf einen Cursor ausgelegt. | Cursor-Liste, alle HandleEvent-Pfade, Auswahl, Rendering. | sehr hoch | mittel |
| 19 | Makro-Aufzeichnung | Für repetitive Edits nützlich, aber qe hat weder Redo noch Befehlspalette — Makros wären verfrüht. | Event-Aufzeichnung/-Wiedergabe, Rekursionsschutz. | hoch | gering |
| 20 | Statuszeilen-Anpassung | qe hat eine fixe Statuszeile; ohne Konfigurationsdatei (Prio 15) ist Anpassung ohnehin nicht haltbar. | Template-Mechanik in Draw. | gering-mittel | gering |
| 21 | Hilfe-Screen | Bindings werden nur in der überfüllten unteren Statuszeile dokumentiert, die bei schmalen Terminals abgeschnitten wird; es gibt keinen Hilfe-Aufruf. | statischer Screen mit Key-Bindings, ein Binding. | gering | gering-mittel |

## 4. Empfehlungen für nächste Schritte

1. **Doku-Divergenzen zuerst bereinigen** (kleiner, risikoarmer Schritt, verhindert fehlgeleitetes Agent-Onboarding): `vibe/reviews/backlog.md` (behobene Issues als resolved markieren), `AGENTS.md`/`CLAUDE.md` (Test-Realität ~50 Tests statt 'keine'/'19', Clipboard-Kette inkl. glippy/OSC52, Dependencies), `vibe/CODEBASE.md` (Testanzahl, Import-Block), `vibe/SPEC.md` (Undo-Byte-Budget).
2. **Die vier Korrektheits-/Datenintegritätslücken schließen:**
   - UTF-8-Prüfung/Warnung in `loadFile` (read-only öffnen, BOM-Varianten erkennen) — kritisch, Datenverlust.
   - Mausrad-Scrollen (Prio 2, geringer Aufwand).
   - Horizontales Scrollen (Prio 3, mittlerer Aufwand).
   - Redo (Prio 1, ~40-60 Zeilen + Tests).
3. **Günstige Navigations-/Editier-Features** als risikoarme Folgeschritte: Auto-Einrückung (Prio 4), Wortbewegung (Prio 5), Gehe zu Zeile (Prio 6), Spaltenanzeige (Prio 10), Zeilennummern-Toggle (Prio 11).
4. **Undo-Architektur und Highlight-Speicher angehen**, bevor weitere Features auf dem teuren Snapshot-/Full-Rescan-Fundament aufgebaut werden: delta-basierte Undo-Einträge oder Copy-on-Write-Zeilensharing; Token-Spannen oder viewport-basiertes Highlighting statt per-Rune-`hlStyles`.
5. **Mittlere Korrektheits-/UX-Befunde abarbeiten:** `hadFinalNewline` beim Editieren ableiten, Tab mit Auswahl einrücken statt löschen, SaveAs-Überschreib-Rückfrage, Statusmeldung für nicht-atomare `writeFileAtomic`-Fallbacks, Warnung bei externer Dateiänderung.
6. **Testlücken gezielt schließen:** `buildHighlights` (SimulationScreen-Tests mit Go-Snippet), Maus-Dispatch in eine Editor-Methode extrahieren und testen, PgUp/PgDn mit SimulationScreen, `promptSearch`-Zweig.
7. **Größere Architekturarbeiten** (Soft-Wrap, Konfigurationsdatei, Multi-Buffer) erst nach Stabilisierung der Kernfeatures und der Performance-Grundlagen (Undo, Highlighting) angehen.
