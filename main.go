package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/f1bonacc1/glippy"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

const (
	version           = "0.4.0"
	tabWidth          = 4
	highlightDebounce = 100 * time.Millisecond
	maxUndoStates     = 1000
	defaultFileMode   = 0644
	statusBars        = 2 // obere und untere Statusleiste
	wheelScrollLines  = 3 // Zeilen pro Mausrad-Schritt
	statusMsgDuration = 3 * time.Second
	clipboardTimeout  = 500 * time.Millisecond
	osc52MaxBytes     = 74994
)

// buildNumber wird beim Bauen per
// -ldflags "-X main.buildNumber=N" gesetzt.
var buildNumber = ""

// maxUndoBytes begrenzt den geschätzten Speicherbedarf der Undo-Historie.
var maxUndoBytes = 64 << 20

// styleSpan beschreibt einen zusammenhängenden Rune-Bereich [start, end)
// einer Zeile mit einheitlichem Highlighting-Stil. Spart gegenüber einem
// Stil pro Rune Speicher, weil mehrere Zeichen desselben Tokens sich
// einen Eintrag teilen statt je einen eigenen zu belegen.
type styleSpan struct {
	start int
	end   int
	style tcell.Style
}

type undoState struct {
	lines   [][]rune
	cursorX int
	cursorY int
}

type promptKind int

// redrawEvent löst ein Neuzeichnen ohne Tastatureingabe aus (Debounce/Status).
type redrawEvent struct{}

func (redrawEvent) When() time.Time { return time.Now() }

// pasteReadyEvent trägt das Ergebnis eines asynchronen Zwischenablage-Lesens
// zurück in den Event-Loop. fallback wird verwendet, wenn lines leer ist
// (z.B. kein Clipboard-Manager erreichbar) — bei Ctrl+V der interne Stand,
// bei Mittelklick nil (kein Fallback, siehe AUDIT_REPORT.md Befund Nr. 6).
type pasteReadyEvent struct {
	lines    [][]rune
	fallback [][]rune
}

func (pasteReadyEvent) When() time.Time { return time.Now() }

// versionLabel liefert die Versionszeile inklusive Build-Nummer.
func versionLabel() string {
	if buildNumber == "" {
		return version
	}
	return version + " (build " + buildNumber + ")"
}

const (
	promptNone                  promptKind = iota
	promptSaveExit                         // Strg+X mit ungespeichertem Inhalt
	promptSearch                           // Strg+F Suche
	promptSaveAs                           // Strg+W Speichern unter
	promptGoto                             // Strg+L Gehe zu Zeile
	promptSaveAsOverwrite                  // Rückfrage: Speichern-unter-Ziel existiert bereits
	promptExternalChangeConfirm            // Rückfrage: Datei wurde extern verändert
)

// Editor repräsentiert den Zustand unseres Texteditors
type Editor struct {
	screen          tcell.Screen
	lines           [][]rune // Der Text, gespeichert als Slice von Zeilen (Runen)
	cursorX         int      // Aktuelle Cursor-Spalte
	cursorY         int      // Aktuelle Cursor-Zeile
	scrollY         int      // Erste sichtbare Zeile (vertikales Scrollen)
	scrollX         int      // Erste sichtbare Bildschirmspalte (horizontales Scrollen)
	filename        string   // Geöffnete Datei (leer wenn keine)
	dirty           bool     // Ungespeicherte Änderungen vorhanden
	hadFinalNewline bool     // Datei endete mit Zeilenumbruch
	crlf            bool     // Datei verwendet CRLF-Zeilenenden
	newFile         bool     // Puffer wurde noch nie gespeichert
	clipboard       [][]rune // Kopierte Zeilen
	clipboardSynced bool     // Zwischenablage wurde ins System geschrieben
	selActive       bool     // Auswahl aktiv
	selAnchorX      int      // Auswahl-Anker Spalte
	selAnchorY      int      // Auswahl-Anker Zeile
	dragActive      bool     // Maus-Auswahl läuft
	searchTerm      string   // Letzter Suchbegriff
	prompt          promptKind
	promptInput     []rune
	exitAfterSave   bool
	hlStyles        [][]styleSpan // Syntax-Highlighting-Stile als Spannen pro Zeile
	hlDirty         bool          // Highlighting muss neu berechnet werden
	hlDebounce      time.Time     // Zeitstempel der letzten Änderung (für Debounce)
	undoStack       []undoState
	redoStack       []undoState // Zustände, die durch Undo verworfen werden könnten; bei jedem neuen Edit geleert
	undoBytes       int         // geschätzter Speicherbedarf der Undo-Historie
	savedHash       uint64      // Hash des zuletzt gespeicherten Puffers
	savedSet        bool        // savedHash wurde bereits gesetzt
	diskModTime     time.Time   // mtime der Datei direkt nach Laden/Speichern
	diskSize        int64       // Größe der Datei direkt nach Laden/Speichern
	diskStatOK      bool        // ob diskModTime/diskSize verlässlich sind (os.Stat erfolgreich)
	lastWasRune     bool        // letzter Edit war Zeicheneingabe (für Undo-Gruppierung)
	statusMsg       string      // vorübergehende Meldung in der unteren Statusleiste
	statusMsgTime   time.Time   // Zeitpunkt, zu dem statusMsg gesetzt wurde
}

// setStatusMsg zeigt eine vorübergehende Meldung in der unteren Statusleiste an
func (e *Editor) setStatusMsg(msg string) {
	e.statusMsg = msg
	e.statusMsgTime = time.Now()
	e.scheduleRedraw(statusMsgDuration + 50*time.Millisecond)
}

// tokenStyle bildet chroma-Tokentypen auf tcell-Stile ab
func tokenStyle(tt chroma.TokenType) tcell.Style {
	s := tcell.StyleDefault
	switch {
	case tt.InCategory(chroma.Keyword):
		return s.Foreground(tcell.ColorBlue).Bold(true)
	case tt.InCategory(chroma.LiteralString):
		return s.Foreground(tcell.ColorGreen)
	case tt.InCategory(chroma.Comment):
		return s.Foreground(tcell.ColorGray)
	case tt.InCategory(chroma.LiteralNumber):
		return s.Foreground(tcell.ColorYellow)
	case tt.InCategory(chroma.NameFunction):
		return s.Foreground(tcell.ColorAqua)
	case tt.InCategory(chroma.NameBuiltin):
		return s.Foreground(tcell.ColorFuchsia)
	default:
		return s
	}
}

// buildHighlights tokenisiert den gesamten Puffer und baut pro Zeile eine
// Liste zusammenhängender Stil-Spannen auf (Token-Spannen statt eines
// Stils pro Rune — siehe styleSpan).
func (e *Editor) buildHighlights() {
	e.hlDirty = false

	e.hlStyles = make([][]styleSpan, len(e.lines))

	if e.filename == "" {
		return
	}
	lexer := lexers.Match(e.filename)
	if lexer == nil {
		return
	}
	lexer = chroma.Coalesce(lexer)

	var sb strings.Builder
	for i, line := range e.lines {
		sb.WriteString(string(line))
		if i < len(e.lines)-1 {
			sb.WriteByte('\n')
		}
	}

	iterator, err := lexer.Tokenise(nil, sb.String())
	if err != nil {
		return
	}

	row, col := 0, 0
	spanOpen := false
	var spanStart int
	var spanStyle tcell.Style

	// flush schließt eine offene Spanne bis zur aktuellen Spalte ab.
	flush := func() {
		if spanOpen && col > spanStart && row < len(e.hlStyles) {
			e.hlStyles[row] = append(e.hlStyles[row], styleSpan{spanStart, col, spanStyle})
		}
		spanOpen = false
	}

	for tok := iterator(); tok != chroma.EOF; tok = iterator() {
		style := tokenStyle(tok.Type)
		for _, ch := range tok.Value {
			if ch == '\n' {
				flush()
				row++
				col = 0
				continue
			}
			if !spanOpen {
				spanStart = col
				spanStyle = style
				spanOpen = true
			} else if style != spanStyle {
				flush()
				spanStart = col
				spanStyle = style
				spanOpen = true
			}
			col++
		}
	}
	flush()
}

// styleAt liefert den Highlighting-Stil für ein Zeichen per binärer Suche
// über die (nach start aufsteigend sortierten, nicht überlappenden)
// Spannen der Zeile. Außerhalb jeder Spanne gilt der Default-Stil.
func (e *Editor) styleAt(lineIdx, runeIdx int) tcell.Style {
	if e.hlStyles == nil || lineIdx < 0 || lineIdx >= len(e.hlStyles) {
		return tcell.StyleDefault
	}
	spans := e.hlStyles[lineIdx]
	i := sort.Search(len(spans), func(i int) bool { return spans[i].end > runeIdx })
	if i < len(spans) && spans[i].start <= runeIdx {
		return spans[i].style
	}
	return tcell.StyleDefault
}

// saveFile schreibt den Puffer in die geöffnete Datei
func (e *Editor) saveFile() error {
	if e.filename == "" {
		return fmt.Errorf("kein Dateiname gesetzt")
	}
	sep := "\n"
	if e.crlf {
		sep = "\r\n"
	}
	var sb strings.Builder
	for i, line := range e.lines {
		sb.WriteString(string(line))
		if i < len(e.lines)-1 {
			sb.WriteString(sep)
		}
	}
	// Eine nie gespeicherte, leere Datei bleibt leer statt nur einen
	// Zeilenumbruch zu enthalten.
	if e.hadFinalNewline && !(e.newFile && e.bufferEmpty()) {
		sb.WriteString(sep)
	}
	nonAtomic, err := writeFileAtomic(e.filename, []byte(sb.String()), defaultFileMode)
	if err != nil {
		return err
	}
	e.markSaved()
	e.newFile = false
	e.lastWasRune = false
	if nonAtomic {
		e.setStatusMsg("Gespeichert (nicht atomar — Verzeichnis ohne Schreibrecht)")
	}
	return nil
}

// bufferEmpty meldet, ob der Puffer nur aus einer leeren Zeile besteht
func (e *Editor) bufferEmpty() bool {
	return len(e.lines) == 1 && len(e.lines[0]) == 0
}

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

// writeFileAtomic schreibt über eine temporäre Datei und ersetzt das Ziel
// anschließend per Rename. Bei einem Abbruch bleibt die Originaldatei intakt.
// nonAtomic meldet, ob stattdessen auf einen direkten Schreibpfad zurück-
// gefallen wurde, weil eine bestehende Datei ohne Verzeichnis-Schreibrecht
// ersetzt werden musste — dort kann ein Abbruch mittendrin die
// Originaldatei beschädigen (siehe D-014).
func writeFileAtomic(filename string, data []byte, perm os.FileMode) (nonAtomic bool, err error) {
	target := filename
	if resolved, err := filepath.EvalSymlinks(filename); err == nil {
		target = resolved
	}
	info, err := os.Stat(target)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// Neue Datei: direkt schreiben, damit die Umask berücksichtigt wird.
			return false, os.WriteFile(target, data, perm)
		}
		return false, err
	}
	mode := info.Mode().Perm()
	dir := filepath.Dir(target)
	f, err := os.CreateTemp(dir, "."+filepath.Base(target)+".qe-*")
	if err != nil {
		// Fallback für Verzeichnisse ohne Schreibrecht, in denen die Datei
		// selbst aber beschreibbar ist (z.B. /etc/hosts).
		if errors.Is(err, fs.ErrPermission) {
			return true, os.WriteFile(target, data, mode)
		}
		return false, err
	}
	tmpName := f.Name()
	removeTemp := func() {
		f.Close()
		os.Remove(tmpName)
	}
	if _, err := f.Write(data); err != nil {
		removeTemp()
		return false, err
	}
	if err := f.Chmod(mode); err != nil {
		removeTemp()
		return false, err
	}
	if err := f.Sync(); err != nil {
		removeTemp()
		return false, err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpName)
		return false, err
	}
	if err := os.Rename(tmpName, target); err != nil {
		os.Remove(tmpName)
		if errors.Is(err, fs.ErrPermission) {
			return true, os.WriteFile(target, data, mode)
		}
		return false, err
	}
	return false, nil
}

// saveWithStatus speichert den Puffer und meldet Fehler in der Statusleiste
func (e *Editor) saveWithStatus() error {
	err := e.saveFile()
	if err != nil {
		e.setStatusMsg("Speichern fehlgeschlagen: " + err.Error())
	}
	return err
}

func calcGutterWidth(lineCount int) int {
	return len(fmt.Sprintf("%d", lineCount)) + 1
}

// markChanged markiert den Puffer als geändert und merkt den Zeitstempel
// für das Highlighting-Debounce
func (e *Editor) markChanged() {
	e.dirty = true
	e.hlDirty = true
	e.hlDebounce = time.Now()
	e.scheduleRedraw(highlightDebounce + 10*time.Millisecond)
}

// scheduleRedraw postet nach delay ein redrawEvent in die Event-Queue.
func (e *Editor) scheduleRedraw(delay time.Duration) {
	if e.screen == nil {
		return
	}
	screen := e.screen
	time.AfterFunc(delay, func() {
		screen.PostEvent(redrawEvent{})
	})
}

// snapshotState erstellt eine Tiefenkopie des aktuellen Puffers samt Cursor.
func (e *Editor) snapshotState() undoState {
	cp := make([][]rune, len(e.lines))
	for i, line := range e.lines {
		cp[i] = append([]rune{}, line...)
	}
	return undoState{lines: cp, cursorX: e.cursorX, cursorY: e.cursorY}
}

// pushUndoState legt einen fertigen Snapshot auf den Undo-Stack, unter
// Einhaltung von Cap/Budget — ohne den Redo-Stack anzufassen. Baustein für
// pushUndo (neuer Edit) und applyRedo (Redo schiebt den Vor-Redo-Zustand
// zurück auf den Undo-Stack, darf den Redo-Stack dabei aber nicht leeren).
func (e *Editor) pushUndoState(state undoState) {
	size := undoStateSize(state)
	if len(e.undoStack) >= maxUndoStates {
		e.dropOldestUndo()
	}
	e.undoStack = append(e.undoStack, state)
	e.undoBytes += size
	for e.undoBytes > maxUndoBytes && len(e.undoStack) > 1 {
		e.dropOldestUndo()
	}
}

func (e *Editor) pushUndo() {
	e.pushUndoState(e.snapshotState())
	// Jeder neue Edit macht die bisherige Redo-Historie ungültig.
	e.redoStack = nil
}

// undoStateSize schätzt den Speicherbedarf eines Undo-Snapshots.
func undoStateSize(s undoState) int {
	size := 32
	for _, line := range s.lines {
		size += 24 + len(line)*4
	}
	return size
}

func (e *Editor) dropOldestUndo() {
	if len(e.undoStack) == 0 {
		return
	}
	e.undoBytes -= undoStateSize(e.undoStack[0])
	if e.undoBytes < 0 {
		e.undoBytes = 0
	}
	e.undoStack = e.undoStack[1:]
}

func (e *Editor) applyUndo() {
	if len(e.undoStack) == 0 {
		return
	}
	// Aktuellen Zustand für ein späteres Redo sichern, bevor er überschrieben wird.
	e.redoStack = append(e.redoStack, e.snapshotState())
	s := e.undoStack[len(e.undoStack)-1]
	e.undoStack = e.undoStack[:len(e.undoStack)-1]
	e.undoBytes -= undoStateSize(s)
	if e.undoBytes < 0 {
		e.undoBytes = 0
	}
	e.lines = s.lines
	e.cursorX = s.cursorX
	e.cursorY = s.cursorY
	e.markChanged()
	if e.savedSet {
		e.dirty = e.bufferHash() != e.savedHash
	} else {
		e.dirty = !e.bufferEmpty()
	}
	e.selActive = false
	e.lastWasRune = false
}

// applyRedo macht ein applyUndo rückgängig, sofern noch ein Redo-Zustand
// vorliegt. Schiebt den aktuellen (Vor-Redo-)Zustand unter Einhaltung des
// Undo-Caps zurück auf den Undo-Stack, ohne dabei den Redo-Stack zu leeren.
func (e *Editor) applyRedo() {
	if len(e.redoStack) == 0 {
		return
	}
	e.pushUndoState(e.snapshotState())
	s := e.redoStack[len(e.redoStack)-1]
	e.redoStack = e.redoStack[:len(e.redoStack)-1]
	e.lines = s.lines
	e.cursorX = s.cursorX
	e.cursorY = s.cursorY
	e.markChanged()
	if e.savedSet {
		e.dirty = e.bufferHash() != e.savedHash
	} else {
		e.dirty = !e.bufferEmpty()
	}
	e.selActive = false
	e.lastWasRune = false
}

// bufferHash berechnet einen Inhalts-Hash für den Dirty-Vergleich.
func (e *Editor) bufferHash() uint64 {
	h := fnv.New64a()
	for i, line := range e.lines {
		if i > 0 {
			h.Write([]byte{'\n'})
		}
		h.Write([]byte(string(line)))
	}
	return h.Sum64()
}

// markSaved merkt sich den aktuellen Puffer als gespeicherten Stand.
func (e *Editor) markSaved() {
	e.dirty = false
	e.savedHash = e.bufferHash()
	e.savedSet = true
	if info, err := os.Stat(e.filename); err == nil {
		e.diskModTime = info.ModTime()
		e.diskSize = info.Size()
		e.diskStatOK = true
	} else {
		e.diskStatOK = false
	}
}

// externallyModified meldet, ob die geöffnete Datei auf der Platte seit dem
// letzten Laden/Speichern verändert wurde (anderer Editor, git checkout, …).
func (e *Editor) externallyModified() bool {
	if e.filename == "" || !e.diskStatOK {
		return false
	}
	info, err := os.Stat(e.filename)
	if err != nil {
		return false
	}
	return !info.ModTime().Equal(e.diskModTime) || info.Size() != e.diskSize
}

// trySave speichert die bereits geöffnete Datei — außer sie wurde seit dem
// letzten Laden/Speichern extern verändert; dann wird stattdessen die
// Überschreib-Rückfrage (promptExternalChangeConfirm) angezeigt. Gibt true
// zurück, wenn der Editor danach beendet werden soll (nur wenn exitAfterSave
// vom Aufrufer vorher gesetzt wurde).
func (e *Editor) trySave() bool {
	if e.externallyModified() {
		e.prompt = promptExternalChangeConfirm
		return false
	}
	e.prompt = promptNone
	if err := e.saveWithStatus(); err != nil {
		e.exitAfterSave = false
		return false
	}
	if e.exitAfterSave {
		e.exitAfterSave = false
		return true
	}
	return false
}

// loadFile liest eine Datei und gibt den Inhalt als Zeilen zurück.
// trailingNL ist true, wenn die Datei mit einem Zeilenumbruch endete,
// crlf ist true, wenn sie CRLF-Zeilenenden verwendet.
func loadFile(filename string) (lines [][]rune, trailingNL, crlf bool, err error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, false, false, err
	}
	if !utf8.Valid(data) {
		// []rune(l) weiter unten würde jedes ungültige Byte durch U+FFFD
		// ersetzen; ein anschließendes Speichern würde das irreversibel
		// zurückschreiben. Lieber gar nicht erst laden.
		return nil, false, false, fmt.Errorf("%s ist keine gültige UTF-8-Textdatei", filename)
	}
	// UTF-8 BOM entfernen, falls vorhanden
	s := strings.TrimPrefix(string(data), "\uFEFF")
	trailingNL = strings.HasSuffix(s, "\n")
	crlf = strings.Contains(s, "\r\n")
	raw := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if trailingNL && len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	lines = make([][]rune, len(raw))
	for i, l := range raw {
		lines[i] = []rune(l)
	}
	if len(lines) == 0 {
		lines = [][]rune{{}}
	}
	return lines, trailingNL, crlf, nil
}

// searchFrom sucht term ab (startY, startX) vorwärts mit Wraparound.
func (e *Editor) searchFrom(term string, startY, startX int) bool {
	n := len(e.lines)
	for i := 0; i < n; i++ {
		y := (startY + i) % n
		line := e.lines[y]
		sx := 0
		if i == 0 {
			if startX > len(line) {
				startX = len(line)
			}
			if startX < 0 {
				startX = 0
			}
			sx = startX
		}
		// strings.Index liefert einen Byte-Offset; cursorX zählt Runen.
		sub := string(line[sx:])
		if idx := strings.Index(sub, term); idx >= 0 {
			e.cursorY = y
			e.cursorX = sx + utf8.RuneCountInString(sub[:idx])
			return true
		}
	}
	return false
}

// selBounds gibt Start und Ende der Auswahl in Pufferkoordinaten zurück
func (e *Editor) selBounds() (startY, startX, endY, endX int) {
	ay, ax := e.selAnchorY, e.selAnchorX
	cy, cx := e.cursorY, e.cursorX
	if ay < cy || (ay == cy && ax <= cx) {
		return ay, ax, cy, cx
	}
	return cy, cx, ay, ax
}

// selectionEmpty meldet, ob die aktive Auswahl keine Zeichen umfasst
func (e *Editor) selectionEmpty() bool {
	sy, sx, ey, ex := e.selBounds()
	return sy == ey && sx == ex
}

// isInSelection prüft ob Position (y,x) innerhalb der Auswahl liegt
func (e *Editor) isInSelection(y, x int) bool {
	sy, sx, ey, ex := e.selBounds()
	if y < sy || y > ey {
		return false
	}
	if y == sy && x < sx {
		return false
	}
	if y == ey && x >= ex {
		return false
	}
	return true
}

// deleteSelection löscht den ausgewählten Text und setzt den Cursor an den Auswahlstart
func (e *Editor) deleteSelection() {
	sy, sx, ey, ex := e.selBounds()
	if sy == ey && sx == ex {
		e.selActive = false
		return
	}
	suffix := append([]rune{}, e.lines[ey][ex:]...)
	e.lines[sy] = append(e.lines[sy][:sx], suffix...)
	e.lines = append(e.lines[:sy+1], e.lines[ey+1:]...)
	if len(e.lines) == 0 {
		e.lines = [][]rune{{}}
	}
	e.cursorY = sy
	e.cursorX = sx
	e.selActive = false
	e.markChanged()
}

// selectedText gibt den ausgewählten Text als Slice von Zeilen zurück
func (e *Editor) selectedText() [][]rune {
	sy, sx, ey, ex := e.selBounds()
	if sy == ey {
		return [][]rune{append([]rune{}, e.lines[sy][sx:ex]...)}
	}
	result := make([][]rune, 0, ey-sy+1)
	result = append(result, append([]rune{}, e.lines[sy][sx:]...))
	for y := sy + 1; y < ey; y++ {
		result = append(result, append([]rune{}, e.lines[y]...))
	}
	result = append(result, append([]rune{}, e.lines[ey][:ex]...))
	return result
}

// extendSel setzt den Anker beim ersten Shift-Tastendruck und aktiviert die Auswahl
func (e *Editor) extendSel() {
	if !e.selActive {
		e.selAnchorX = e.cursorX
		e.selAnchorY = e.cursorY
		e.selActive = true
	}
}

// pasteClipboard fügt Zeilen am Cursor ein und ersetzt eine aktive Auswahl
func (e *Editor) pasteClipboard(clipboard [][]rune) {
	if clipboard == nil {
		return
	}
	emptySingle := len(clipboard) == 1 && len(clipboard[0]) == 0
	if emptySingle && (!e.selActive || e.selectionEmpty()) {
		e.selActive = false
		return
	}
	e.pushUndo()
	e.lastWasRune = false
	if e.selActive {
		e.deleteSelection()
	}
	if emptySingle {
		return
	}
	if len(clipboard) == 1 {
		line := e.lines[e.cursorY]
		newLine := append([]rune{}, line[:e.cursorX]...)
		newLine = append(newLine, clipboard[0]...)
		newLine = append(newLine, line[e.cursorX:]...)
		e.lines[e.cursorY] = newLine
		e.cursorX += len(clipboard[0])
	} else {
		n := len(clipboard)
		curLine := e.lines[e.cursorY]
		before := append([]rune{}, curLine[:e.cursorX]...)
		after := append([]rune{}, curLine[e.cursorX:]...)
		newLines := make([][]rune, n)
		newLines[0] = append(before, clipboard[0]...)
		for i := 1; i < n-1; i++ {
			newLines[i] = append([]rune{}, clipboard[i]...)
		}
		newLines[n-1] = append(append([]rune{}, clipboard[n-1]...), after...)
		rest := append([][]rune{}, e.lines[e.cursorY+1:]...)
		e.lines = append(e.lines[:e.cursorY], append(newLines, rest...)...)
		e.cursorY += n - 1
		e.cursorX = len(clipboard[n-1])
	}
	e.markChanged()
}

// copyToClipboard kopiert die Auswahl oder die aktuelle Zeile.
// clearSelection steuert, ob die Auswahl danach aufgehoben wird.
func (e *Editor) copyToClipboard(clearSelection bool) {
	if e.selActive && !e.selectionEmpty() {
		e.clipboard = e.selectedText()
	} else {
		e.clipboard = [][]rune{append([]rune{}, e.lines[e.cursorY]...)}
	}
	if clearSelection {
		e.selActive = false
	}
	e.writeClipboard()
}

// finishMouseSelection beendet eine Maus-Auswahl und kopiert sie automatisch.
func (e *Editor) finishMouseSelection() {
	e.dragActive = false
	if e.cursorY == e.selAnchorY && e.cursorX == e.selAnchorX {
		e.selActive = false
		return
	}
	if e.selActive {
		e.copyToClipboard(false)
	}
}

// isRemoteSession meldet, ob qe über SSH läuft.
func isRemoteSession() bool {
	return os.Getenv("SSH_CONNECTION") != "" ||
		os.Getenv("SSH_CLIENT") != "" ||
		os.Getenv("SSH_TTY") != ""
}

// preferOSC52 entscheidet, ob OSC 52 vor den nativen Clipboard-Wegen
// verwendet wird. QE_CLIPBOARD_MODE kann "osc52" oder "native" erzwingen.
func preferOSC52() bool {
	switch os.Getenv("QE_CLIPBOARD_MODE") {
	case "osc52":
		return true
	case "native":
		return false
	default:
		return isRemoteSession()
	}
}

// osc52Sequence baut die OSC-52-Sequenz, inklusive tmux-Passthrough.
func osc52Sequence(text string, tmux bool) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	seq := "\x1b]52;c;" + encoded + "\x07"
	if tmux {
		// tmux DCS-Passthrough: jedes ESC im Payload muss verdoppelt werden.
		return "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	return seq
}

// writeOSC52Clipboard schreibt den Text direkt auf das Terminal.
func writeOSC52Clipboard(text string) error {
	if os.Getenv("GLIPPY_DISABLE_OSC52") != "" {
		return fmt.Errorf("OSC 52 deaktiviert")
	}
	if len(text) > osc52MaxBytes {
		return fmt.Errorf("Auswahl zu groß für OSC 52 (%d Bytes, max %d)", len(text), osc52MaxBytes)
	}
	f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(osc52Sequence(text, os.Getenv("TMUX") != ""))
	return err
}

// writeClipboard schreibt den Inhalt der Zwischenablage in die Systemzwischenablage
func (e *Editor) writeClipboard() {
	e.clipboardSynced = false
	if len(e.clipboard) == 0 {
		return
	}
	var sb strings.Builder
	for i, line := range e.clipboard {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(string(line))
	}
	text := sb.String()

	// Über SSH erreicht OSC 52 die lokale Zwischenablage, unabhängig davon,
	// ob auf dem Remote-Host X11/Wayland verfügbar ist.
	if preferOSC52() {
		if err := writeOSC52Clipboard(text); err == nil {
			// OSC 52 ist fire-and-forget: Das Terminal muss die Sequenz
			// tatsächlich unterstützen.
			e.setStatusMsg("Kopiert per OSC 52 — lokales Terminal muss dies unterstützen")
			return
		}
	}

	// gtk3x-Terminal: Text via Unix-Socket übergeben (Perl/VTE-Einbettung)
	if socketPath := os.Getenv("QE_CLIPBOARD_SOCKET"); socketPath != "" {
		if conn, err := net.Dial("unix", socketPath); err == nil {
			_, writeErr := conn.Write([]byte(text))
			conn.Close()
			if writeErr == nil {
				e.clipboardSynced = true
				e.setStatusMsg("Kopiert")
				return
			}
		}
	}

	if method, err := glippy.SetWithMethod(text); err == nil {
		if method == glippy.MethodOSC52 {
			// OSC 52 ist "fire-and-forget" — ein nil-Fehler bedeutet nur, dass die
			// Sequenz geschrieben wurde, nicht dass das lokale Terminal sie
			// tatsächlich übernommen hat.
			e.setStatusMsg("Kopiert per OSC 52 — lokales Terminal muss dies unterstützen")
		} else {
			e.clipboardSynced = true
			e.setStatusMsg("Kopiert")
		}
		return
	}

	// Fallback: wl-copy (Wayland), xclip oder xsel (X11)
	for _, args := range [][]string{
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if cmd.Run() == nil {
			e.clipboardSynced = true
			e.setStatusMsg("Kopiert")
			return
		}
	}

	e.setStatusMsg("Kopieren fehlgeschlagen — keine Zwischenablage erreichbar")
}

// requestClipboardPaste liest die Systemzwischenablage in einer eigenen
// Goroutine (kann bis zu ~1s blockieren, siehe readClipboard) und postet das
// Ergebnis als pasteReadyEvent zurück, statt den Event-Loop zu blockieren
// (AUDIT_REPORT.md Befund Nr. 6). fallback wird eingefügt, falls das Lesen
// nichts liefert (nil für "kein Fallback", z.B. Mittelklick).
func (e *Editor) requestClipboardPaste(fallback [][]rune) {
	screen := e.screen
	go func() {
		lines := e.readClipboard()
		screen.PostEvent(pasteReadyEvent{lines: lines, fallback: fallback})
	}()
}

// handleClipboardPasteReady fügt das Ergebnis eines pasteReadyEvent ein,
// mit fallback auf den internen Stand, falls die Systemzwischenablage leer war.
func (e *Editor) handleClipboardPasteReady(ev pasteReadyEvent) {
	clipboard := ev.lines
	if clipboard == nil {
		clipboard = ev.fallback
	}
	e.pasteClipboard(clipboard)
}

// readClipboard versucht, den Inhalt der Systemzwischenablage zu lesen
func (e *Editor) readClipboard() [][]rune {
	var text string

	// glippy.Get kann auf X11 ohne Antwort des Selection-Owners blockieren.
	// Deshalb in einer Goroutine mit Timeout ausführen.
	text = readGlippyClipboard()

	// Fallback: wl-paste (Wayland), xclip oder xsel (X11)
	if text == "" {
		ctx, cancel := context.WithTimeout(context.Background(), clipboardTimeout)
		defer cancel()
		for _, args := range [][]string{
			{"wl-paste"},
			{"xclip", "-selection", "clipboard", "-o"},
			{"xsel", "--clipboard", "--output"},
		} {
			cmd := exec.CommandContext(ctx, args[0], args[1:]...)
			out, err := cmd.Output()
			if err == nil {
				text = string(out)
				break
			}
			if ctx.Err() != nil {
				break
			}
		}
	}

	if text == "" {
		return nil
	}

	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	lines := make([][]rune, len(raw))
	for i, l := range raw {
		lines[i] = []rune(l)
	}
	if len(lines) == 0 {
		lines = [][]rune{{}}
	}
	return lines
}

// readGlippyClipboard liest die Systemzwischenablage mit Timeout.
func readGlippyClipboard() string {
	ch := make(chan string, 1)
	go func() {
		if s, err := glippy.Get(); err == nil {
			ch <- s
			return
		}
		ch <- ""
	}()
	select {
	case s := <-ch:
		return s
	case <-time.After(clipboardTimeout):
		return ""
	}
}

func main() {
	editor := &Editor{
		lines:           [][]rune{{}},
		hadFinalNewline: true,
		newFile:         true,
		hlDirty:         true,
	}

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "--version":
			fmt.Println("qe " + versionLabel())
			return
		case "-h", "--help":
			fmt.Println("Verwendung: qe [-v|--version] [Datei]")
			return
		}
	}

	if len(os.Args) > 1 {
		editor.filename = os.Args[1]
		lines, hadNL, crlf, err := loadFile(editor.filename)
		if err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "Fehler beim Öffnen der Datei: %v\n", err)
			os.Exit(1)
		}
		if err == nil {
			editor.lines = lines
			editor.hadFinalNewline = hadNL
			editor.crlf = crlf
			editor.newFile = false
			editor.markSaved()
		}
	}

	screen, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Erstellen des Screens: %v\n", err)
		os.Exit(1)
	}
	if err := screen.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "Fehler beim Initialisieren des Terminals: %v\n", err)
		os.Exit(1)
	}
	editor.screen = screen
	defer screen.Fini()
	mouseEnabled := os.Getenv("QE_DISABLE_MOUSE") == ""
	if mouseEnabled {
		screen.EnableMouse()
		defer screen.DisableMouse()
	}

	// Signale in die Event-Queue umleiten, damit defer screen.Fini() läuft.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigCh)
	go func() {
		if _, ok := <-sigCh; ok {
			screen.PostEvent(tcell.NewEventInterrupt(nil))
		}
	}()

	for {
		editor.Draw()
		screen.Show()

		ev := screen.PollEvent()

		switch ev := ev.(type) {
		case *tcell.EventKey:
			if ev.Key() != tcell.KeyRune {
				editor.lastWasRune = false
			}
			if editor.prompt != promptNone {
				editor.lastWasRune = false
				if editor.HandlePrompt(ev) {
					return
				}
				continue
			}
			switch ev.Key() {
			case tcell.KeyCtrlX:
				if editor.dirty {
					editor.prompt = promptSaveExit
				} else {
					return
				}
			case tcell.KeyCtrlS:
				if editor.filename == "" {
					editor.prompt = promptSaveAs
					editor.promptInput = nil
				} else {
					editor.trySave()
				}
			case tcell.KeyCtrlW:
				editor.prompt = promptSaveAs
				editor.promptInput = []rune(editor.filename)
			case tcell.KeyCtrlF:
				editor.prompt = promptSearch
				editor.promptInput = []rune(editor.searchTerm)
			case tcell.KeyCtrlG:
				if editor.searchTerm != "" {
					editor.searchFrom(editor.searchTerm, editor.cursorY, editor.cursorX+1)
				}
			case tcell.KeyCtrlA:
				editor.selActive = true
				editor.selAnchorX = 0
				editor.selAnchorY = 0
				editor.cursorY = len(editor.lines) - 1
				editor.cursorX = len(editor.lines[editor.cursorY])
			case tcell.KeyCtrlZ:
				editor.applyUndo()
			case tcell.KeyCtrlY:
				editor.applyRedo()
			case tcell.KeyCtrlL:
				editor.prompt = promptGoto
				editor.promptInput = nil
			default:
				editor.HandleEvent(ev)
			}
		case *tcell.EventMouse:
			editor.lastWasRune = false
			col, row := ev.Position()
			_, height := screen.Size()
			if ev.Buttons() == tcell.Button1 {
				gw := calcGutterWidth(len(editor.lines))
				if row >= 1 && row < height-1 && col >= gw {
					y := row - 1 + editor.scrollY
					if y >= len(editor.lines) {
						y = len(editor.lines) - 1
					}
					x := runeIndexAtCell(editor.lines[y], col-gw+editor.scrollX)
					if ev.Modifiers()&tcell.ModShift != 0 {
						// Shift+Klick: Auswahl vom Cursor zum Klickpunkt aufspannen
						if !editor.selActive {
							editor.selAnchorY = editor.cursorY
							editor.selAnchorX = editor.cursorX
							editor.selActive = true
						}
						editor.dragActive = true
					} else if !editor.dragActive {
						editor.selAnchorY = y
						editor.selAnchorX = x
						editor.selActive = true
						editor.dragActive = true
					}
					editor.cursorY = y
					editor.cursorX = x
				}
			} else if ev.Buttons() == tcell.Button2 {
				// Mittelklick: System-Zwischenablage asynchron lesen und einfügen —
				// blockiert den Event-Loop nicht mehr (Befund Nr. 6)
				editor.requestClipboardPaste(nil)
			} else if ev.Buttons() == tcell.Button3 {
				// Rechtsklick: Auswahl (oder aktuelle Zeile) kopieren
				editor.dragActive = false
				editor.copyToClipboard(false)
			} else if ev.Buttons() == tcell.WheelUp {
				editor.scrollWheel(-wheelScrollLines, height-statusBars)
			} else if ev.Buttons() == tcell.WheelDown {
				editor.scrollWheel(wheelScrollLines, height-statusBars)
			} else if editor.dragActive {
				editor.finishMouseSelection()
			}
		case *tcell.EventResize:
			screen.Sync()
		case *tcell.EventInterrupt:
			return
		case pasteReadyEvent:
			editor.handleClipboardPasteReady(ev)
		}
	}
}

// performSaveAs übernimmt path als neuen Dateinamen und speichert sofort —
// gemeinsamer Endpunkt für den direkten Save-As-Pfad (Ziel existiert nicht
// oder ist die bereits geöffnete Datei) und die Überschreib-Bestätigung.
// Gibt true zurück, wenn der Editor danach beendet werden soll.
func (e *Editor) performSaveAs(path string) bool {
	e.filename = path
	e.promptInput = nil
	e.prompt = promptNone
	e.hlDirty = true
	e.hlDebounce = time.Now()
	if err := e.saveWithStatus(); err != nil {
		e.exitAfterSave = false
		return false
	}
	if e.exitAfterSave {
		e.exitAfterSave = false
		return true
	}
	return false
}

// HandlePrompt verarbeitet Eingaben während ein Prompt aktiv ist.
// Gibt true zurück wenn der Editor beendet werden soll.
func (e *Editor) HandlePrompt(ev *tcell.EventKey) bool {
	switch e.prompt {
	case promptSaveExit:
		switch ev.Key() {
		case tcell.KeyRune:
			switch ev.Rune() {
			case 'j', 'J', 'y', 'Y':
				if e.filename == "" {
					e.prompt = promptSaveAs
					e.exitAfterSave = true
				} else {
					e.exitAfterSave = true
					if e.trySave() {
						return true
					}
				}
			case 'n', 'N':
				return true
			}
		case tcell.KeyEscape:
			e.prompt = promptNone
		}

	case promptSaveAs:
		switch ev.Key() {
		case tcell.KeyEnter:
			if len(e.promptInput) > 0 {
				path := string(e.promptInput)
				if path != e.filename {
					if _, err := os.Stat(path); err == nil {
						// Ziel existiert und ist nicht die bereits geöffnete Datei —
						// vor dem Überschreiben nachfragen.
						e.prompt = promptSaveAsOverwrite
						return false
					}
				}
				return e.performSaveAs(path)
			}
		case tcell.KeyEscape:
			e.promptInput = nil
			e.prompt = promptNone
			e.exitAfterSave = false
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if len(e.promptInput) > 0 {
				e.promptInput = e.promptInput[:len(e.promptInput)-1]
			}
		case tcell.KeyRune:
			e.promptInput = append(e.promptInput, ev.Rune())
		}

	case promptSaveAsOverwrite:
		switch ev.Key() {
		case tcell.KeyRune:
			switch ev.Rune() {
			case 'j', 'J', 'y', 'Y':
				return e.performSaveAs(string(e.promptInput))
			case 'n', 'N':
				e.prompt = promptSaveAs
			}
		case tcell.KeyEscape:
			e.promptInput = nil
			e.prompt = promptNone
			e.exitAfterSave = false
		}

	case promptExternalChangeConfirm:
		switch ev.Key() {
		case tcell.KeyRune:
			switch ev.Rune() {
			case 'j', 'J', 'y', 'Y':
				e.prompt = promptNone
				if err := e.saveWithStatus(); err != nil {
					e.exitAfterSave = false
					return false
				}
				if e.exitAfterSave {
					e.exitAfterSave = false
					return true
				}
			case 'n', 'N':
				e.prompt = promptNone
				e.exitAfterSave = false
			}
		case tcell.KeyEscape:
			e.prompt = promptNone
			e.exitAfterSave = false
		}

	case promptSearch:
		switch ev.Key() {
		case tcell.KeyEnter:
			term := string(e.promptInput)
			if term == "" {
				term = e.searchTerm
			}
			if term != "" {
				startX := e.cursorX
				if term == e.searchTerm {
					startX = e.cursorX + 1
				}
				e.searchTerm = term
				e.searchFrom(term, e.cursorY, startX)
			}
			e.promptInput = nil
			e.prompt = promptNone
			e.selActive = false
		case tcell.KeyEscape:
			e.promptInput = nil
			e.prompt = promptNone
			e.selActive = false
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if len(e.promptInput) > 0 {
				e.promptInput = e.promptInput[:len(e.promptInput)-1]
			}
		case tcell.KeyRune:
			e.promptInput = append(e.promptInput, ev.Rune())
		}

	case promptGoto:
		switch ev.Key() {
		case tcell.KeyEnter:
			n, err := strconv.Atoi(string(e.promptInput))
			if err == nil && n >= 1 && n <= len(e.lines) {
				e.cursorY = n - 1
				if e.cursorX > len(e.lines[e.cursorY]) {
					e.cursorX = len(e.lines[e.cursorY])
				}
			} else {
				e.setStatusMsg("Ungültige Zeilennummer")
			}
			e.promptInput = nil
			e.prompt = promptNone
		case tcell.KeyEscape:
			e.promptInput = nil
			e.prompt = promptNone
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if len(e.promptInput) > 0 {
				e.promptInput = e.promptInput[:len(e.promptInput)-1]
			}
		case tcell.KeyRune:
			if ev.Rune() >= '0' && ev.Rune() <= '9' {
				e.promptInput = append(e.promptInput, ev.Rune())
			}
		}
	}
	return false
}

// HandleEvent verarbeitet Tasteneingaben und ändert den Textpuffer
func (e *Editor) HandleEvent(ev *tcell.EventKey) {
	// Jede Nicht-Rune-Aktion beendet eine Undo-Gruppe (z.B. Cursorbewegung).
	if ev.Key() != tcell.KeyRune {
		e.lastWasRune = false
	}
	if e.selActive {
		switch ev.Key() {
		case tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete, tcell.KeyRune, tcell.KeyEnter, tcell.KeyCtrlC, tcell.KeyTab,
			tcell.KeyCtrlV, tcell.KeyF8,
			tcell.KeyLeft, tcell.KeyRight, tcell.KeyUp, tcell.KeyDown,
			tcell.KeyHome, tcell.KeyEnd:
			// diese Tasten verwalten die Auswahl selbst
		default:
			e.selActive = false
		}
	}

	switch ev.Key() {
	case tcell.KeyEnter:
		e.pushUndo()
		e.lastWasRune = false
		if e.selActive {
			e.deleteSelection()
		}
		currentLine := e.lines[e.cursorY]
		leftPart := append([]rune{}, currentLine[:e.cursorX]...)
		rightPart := append([]rune{}, currentLine[e.cursorX:]...)
		indent := leadingWhitespace(leftPart)
		e.lines[e.cursorY] = leftPart
		e.lines = append(e.lines, nil)
		copy(e.lines[e.cursorY+2:], e.lines[e.cursorY+1:])
		e.lines[e.cursorY+1] = append(indent, rightPart...)
		e.cursorY++
		e.cursorX = len(indent)
		if e.cursorY == len(e.lines)-1 && len(e.lines[e.cursorY]) == 0 {
			// Eine neue, echte Leerzeile am Pufferende entsteht nur, wenn das
			// finale Newline beim Speichern mitgeschrieben wird — sonst
			// kollabiert sie beim nächsten Laden wieder (siehe D-013).
			e.hadFinalNewline = true
		}
		e.markChanged()

	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if e.selActive {
			if e.selectionEmpty() {
				e.selActive = false
				return
			}
			e.pushUndo()
			e.deleteSelection()
			return
		}
		if e.cursorX == 0 && e.cursorY == 0 {
			return
		}
		e.pushUndo()
		if e.cursorX > 0 {
			line := e.lines[e.cursorY]
			e.lines[e.cursorY] = append(line[:e.cursorX-1], line[e.cursorX:]...)
			e.cursorX--
			e.markChanged()
		} else if e.cursorY > 0 {
			prevLine := e.lines[e.cursorY-1]
			currentLine := e.lines[e.cursorY]
			e.cursorX = len(prevLine)
			e.cursorY--
			e.lines[e.cursorY] = append(prevLine, currentLine...)
			e.lines = append(e.lines[:e.cursorY+1], e.lines[e.cursorY+2:]...)
			e.markChanged()
		}

	case tcell.KeyDelete:
		if e.selActive {
			if e.selectionEmpty() {
				e.selActive = false
				return
			}
			e.pushUndo()
			e.deleteSelection()
			return
		}
		line := e.lines[e.cursorY]
		if e.cursorX >= len(line) && e.cursorY == len(e.lines)-1 {
			return
		}
		e.pushUndo()
		if e.cursorX < len(line) {
			e.lines[e.cursorY] = append(line[:e.cursorX], line[e.cursorX+1:]...)
			e.markChanged()
		} else if e.cursorY < len(e.lines)-1 {
			next := e.lines[e.cursorY+1]
			e.lines[e.cursorY] = append(line, next...)
			e.lines = append(e.lines[:e.cursorY+1], e.lines[e.cursorY+2:]...)
			e.markChanged()
		}

	case tcell.KeyHome:
		if ev.Modifiers()&tcell.ModShift != 0 {
			e.extendSel()
		} else {
			e.selActive = false
		}
		e.cursorX = 0
	case tcell.KeyEnd:
		if ev.Modifiers()&tcell.ModShift != 0 {
			e.extendSel()
		} else {
			e.selActive = false
		}
		e.cursorX = len(e.lines[e.cursorY])

	case tcell.KeyPgUp:
		_, height := e.screen.Size()
		textHeight := height - statusBars
		e.cursorY -= textHeight
		if e.cursorY < 0 {
			e.cursorY = 0
		}
		if e.cursorX > len(e.lines[e.cursorY]) {
			e.cursorX = len(e.lines[e.cursorY])
		}

	case tcell.KeyPgDn:
		_, height := e.screen.Size()
		textHeight := height - statusBars
		e.cursorY += textHeight
		if e.cursorY >= len(e.lines) {
			e.cursorY = len(e.lines) - 1
		}
		if e.cursorX > len(e.lines[e.cursorY]) {
			e.cursorX = len(e.lines[e.cursorY])
		}

	case tcell.KeyLeft:
		if ev.Modifiers()&tcell.ModShift != 0 {
			e.extendSel()
		} else {
			e.selActive = false
		}
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			e.cursorX = prevWordBoundary(e.lines[e.cursorY], e.cursorX)
		} else if e.cursorX > 0 {
			e.cursorX--
		}
	case tcell.KeyRight:
		if ev.Modifiers()&tcell.ModShift != 0 {
			e.extendSel()
		} else {
			e.selActive = false
		}
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			e.cursorX = nextWordBoundary(e.lines[e.cursorY], e.cursorX)
		} else if e.cursorX < len(e.lines[e.cursorY]) {
			e.cursorX++
		}
	case tcell.KeyUp:
		if ev.Modifiers()&tcell.ModShift != 0 {
			e.extendSel()
		} else {
			e.selActive = false
		}
		if e.cursorY > 0 {
			e.cursorY--
			if e.cursorX > len(e.lines[e.cursorY]) {
				e.cursorX = len(e.lines[e.cursorY])
			}
		}
	case tcell.KeyDown:
		if ev.Modifiers()&tcell.ModShift != 0 {
			e.extendSel()
		} else {
			e.selActive = false
		}
		if e.cursorY < len(e.lines)-1 {
			e.cursorY++
			if e.cursorX > len(e.lines[e.cursorY]) {
				e.cursorX = len(e.lines[e.cursorY])
			}
		}

	case tcell.KeyCtrlC:
		e.copyToClipboard(true)

	case tcell.KeyCtrlV:
		if e.clipboard != nil && !e.clipboardSynced {
			// Interner Stand ist aktuell — sofort und synchron einfügen,
			// kein Systemzwischenablage-Zugriff nötig.
			e.pasteClipboard(e.clipboard)
		} else {
			// Systemzwischenablage-Lesen kann blockieren — asynchron, mit dem
			// internen Stand als Fallback (siehe AUDIT_REPORT.md Befund Nr. 6).
			e.requestClipboardPaste(e.clipboard)
		}

	case tcell.KeyF8:
		if e.selActive {
			if e.selectionEmpty() {
				e.selActive = false
				return
			}
			e.pushUndo()
			e.deleteSelection()
			return
		}
		if len(e.lines) == 1 && len(e.lines[0]) == 0 {
			return
		}
		e.pushUndo()
		if len(e.lines) == 1 {
			e.lines[0] = []rune{}
		} else {
			e.lines = append(e.lines[:e.cursorY], e.lines[e.cursorY+1:]...)
			if e.cursorY >= len(e.lines) {
				e.cursorY = len(e.lines) - 1
			}
		}
		if e.cursorX > len(e.lines[e.cursorY]) {
			e.cursorX = len(e.lines[e.cursorY])
		}
		e.markChanged()

	case tcell.KeyTab:
		e.lastWasRune = false
		if e.selActive && !e.selectionEmpty() {
			// Eine aktive, nicht-leere Auswahl wird zeilenweise eingerückt statt
			// gelöscht (AUDIT_REPORT.md Befund Nr. 10) — die Auswahl bleibt dabei
			// aktiv, damit mehrfaches Tab weiter einrücken kann.
			e.pushUndo()
			sy, _, ey, _ := e.selBounds()
			indent := make([]rune, tabWidth)
			for i := range indent {
				indent[i] = ' '
			}
			for y := sy; y <= ey; y++ {
				e.lines[y] = append(append([]rune{}, indent...), e.lines[y]...)
			}
			e.cursorX += tabWidth
			e.selAnchorX += tabWidth
			e.markChanged()
			return
		}
		e.selActive = false
		e.pushUndo()
		spaces := tabWidth - (e.cursorX % tabWidth)
		ins := make([]rune, spaces)
		for i := range ins {
			ins[i] = ' '
		}
		line := e.lines[e.cursorY]
		e.lines[e.cursorY] = append(line[:e.cursorX], append(ins, line[e.cursorX:]...)...)
		e.cursorX += spaces
		e.markChanged()

	case tcell.KeyRune:
		if !e.lastWasRune {
			e.pushUndo()
		}
		e.lastWasRune = true
		if e.selActive {
			e.deleteSelection()
		}
		ch := ev.Rune()
		line := e.lines[e.cursorY]
		e.lines[e.cursorY] = append(line[:e.cursorX], append([]rune{ch}, line[e.cursorX:]...)...)
		e.cursorX++
		e.markChanged()
	}
}

// isWordSpace meldet, ob r als Worttrenner für die Wortbewegung gilt.
func isWordSpace(r rune) bool {
	return r == ' ' || r == '\t'
}

// nextWordBoundary findet die nächste Wortgrenze rechts von x in line
// (Ctrl+Right): überspringt zunächst Leerraum, dann das folgende Wort.
func nextWordBoundary(line []rune, x int) int {
	n := len(line)
	if x >= n {
		return n
	}
	i := x
	for i < n && !isWordSpace(line[i]) {
		i++
	}
	for i < n && isWordSpace(line[i]) {
		i++
	}
	return i
}

// prevWordBoundary findet die vorige Wortgrenze links von x in line
// (Ctrl+Left): überspringt zunächst Leerraum, dann das vorige Wort.
func prevWordBoundary(line []rune, x int) int {
	if x <= 0 {
		return 0
	}
	i := x
	for i > 0 && isWordSpace(line[i-1]) {
		i--
	}
	for i > 0 && !isWordSpace(line[i-1]) {
		i--
	}
	return i
}

// leadingWhitespace gibt eine Kopie der führenden Leerzeichen/Tabs von line
// zurück — Basis für die Einrückungsübernahme bei Enter (Auto-Indent).
func leadingWhitespace(line []rune) []rune {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return append([]rune{}, line[:i]...)
}

// graphemeCellWidth liefert die Anzeigebreite eines Graphem-Clusters.
// Tabs werden bis zur nächsten Tab-Position erweitert.
func graphemeCellWidth(cluster string, col int) int {
	if cluster == "\t" {
		return tabWidth - (col % tabWidth)
	}
	w := uniseg.StringWidth(cluster)
	if w <= 0 {
		w = 1
	}
	return w
}

// cellColumnAt rechnet eine Runen-Position in eine Bildschirmspalte um.
func cellColumnAt(line []rune, runeIdx int) int {
	if runeIdx <= 0 {
		return 0
	}
	if runeIdx > len(line) {
		runeIdx = len(line)
	}
	col, consumed := 0, 0
	g := uniseg.NewGraphemes(string(line))
	for g.Next() {
		cluster := g.Str()
		n := utf8.RuneCountInString(cluster)
		if consumed+n > runeIdx {
			break
		}
		col += graphemeCellWidth(cluster, col)
		consumed += n
		if consumed == runeIdx {
			break
		}
	}
	return col
}

// runeIndexAtCell rechnet eine Bildschirmspalte in eine Runen-Position um.
func runeIndexAtCell(line []rune, target int) int {
	if target <= 0 {
		return 0
	}
	col, idx := 0, 0
	g := uniseg.NewGraphemes(string(line))
	for g.Next() {
		cluster := g.Str()
		w := graphemeCellWidth(cluster, col)
		if target < col+w {
			return idx
		}
		col += w
		idx += utf8.RuneCountInString(cluster)
		if target == col {
			return idx
		}
	}
	return len(line)
}

// textCellWidth liefert die Anzeigebreite einer Zeichenkette.
func textCellWidth(s string) int {
	col := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		col += graphemeCellWidth(g.Str(), col)
	}
	return col
}

// drawLine zeichnet eine Pufferzeile unter Berücksichtigung von
// Graphem-Clustern, doppelbreiten Zeichen und Tab-Erweiterung.
func (e *Editor) drawLine(lineIdx, screenY, gw, width int) {
	cellCol, runeIdx := 0, 0
	textWidth := width - gw
	g := uniseg.NewGraphemes(string(e.lines[lineIdx]))
	for g.Next() {
		cluster := g.Str()
		w := graphemeCellWidth(cluster, cellCol)
		screenCol := cellCol - e.scrollX
		// Ein Cluster, das den linken oder rechten Scrollrand nicht komplett
		// im sichtbaren Bereich hat, wird ganz übersprungen statt halb gezeichnet.
		if screenCol >= 0 {
			if screenCol+w > textWidth {
				break
			}
			style := e.styleAt(lineIdx, runeIdx)
			if e.selActive && e.isInSelection(lineIdx, runeIdx) {
				style = style.Reverse(true)
			}
			if cluster == "\t" {
				for i := 0; i < w; i++ {
					e.screen.SetContent(gw+screenCol+i, screenY, ' ', nil, style)
				}
			} else {
				e.screen.Put(gw+screenCol, screenY, cluster, style)
			}
		}
		cellCol += w
		runeIdx += utf8.RuneCountInString(cluster)
	}
}

// Draw zeichnet den Text und den Cursor auf den Bildschirm
func (e *Editor) Draw() {
	if e.hlDirty && time.Since(e.hlDebounce) >= highlightDebounce {
		e.buildHighlights()
	}

	e.screen.Clear()
	width, height := e.screen.Size()
	textHeight := height - statusBars
	gw := calcGutterWidth(len(e.lines))
	textWidth := width - gw

	// Scrollposition anpassen (vertikal)
	if e.cursorY < e.scrollY {
		e.scrollY = e.cursorY
	}
	if e.cursorY >= e.scrollY+textHeight {
		e.scrollY = e.cursorY - textHeight + 1
	}

	// Scrollposition anpassen (horizontal) — folgt dem Cursor genauso wie scrollY
	cursorCol := cellColumnAt(e.lines[e.cursorY], e.cursorX)
	if cursorCol < e.scrollX {
		e.scrollX = cursorCol
	}
	if cursorCol >= e.scrollX+textWidth {
		e.scrollX = cursorCol - textWidth + 1
	}

	barStyle := tcell.StyleDefault.Reverse(true)

	// Obere Statusleiste
	name := e.filename
	if name == "" {
		name = "Neue Datei"
	}
	if e.dirty {
		name += " *"
	}
	topMsg := fmt.Sprintf(" qe %s  %s  Line %d/%d ", versionLabel(), name, e.cursorY+1, len(e.lines))
	drawBar(e.screen, 0, width, topMsg, barStyle)

	// Untere Leiste
	var bottomMsg string
	switch e.prompt {
	case promptSaveExit:
		bottomMsg = " Änderungen speichern? [J=Ja  N=Nein  Esc=Abbrechen] "
	case promptSaveAs:
		bottomMsg = " Speichern unter: " + string(e.promptInput)
	case promptSaveAsOverwrite:
		bottomMsg = " '" + string(e.promptInput) + "' existiert bereits. Überschreiben? [J=Ja  N=Nein  Esc=Abbrechen] "
	case promptExternalChangeConfirm:
		bottomMsg = " Datei wurde extern geändert. Trotzdem überschreiben? [J=Ja  N=Nein  Esc=Abbrechen] "
	case promptSearch:
		bottomMsg = " Suchen: " + string(e.promptInput)
	case promptGoto:
		bottomMsg = " Gehe zu Zeile: " + string(e.promptInput)
	default:
		if e.statusMsg != "" && time.Since(e.statusMsgTime) < statusMsgDuration {
			bottomMsg = " " + e.statusMsg + " "
		} else {
			bottomMsg = " ^S Speichern   ^W Speichern unter   ^X Beenden   ^Z Rückgängig   ^F Suchen   ^G Weitersuchen   ^A Alles auswählen   ^C Kopieren   ^V Einfügen   F8 Zeile löschen "
		}
	}
	drawBar(e.screen, height-1, width, bottomMsg, barStyle)

	// Textinhalt zeichnen
	gutterStyle := tcell.StyleDefault.Foreground(tcell.ColorGray)
	for i := 0; i < textHeight; i++ {
		lineIdx := e.scrollY + i
		if lineIdx >= len(e.lines) {
			break
		}
		screenY := i + 1
		numStr := fmt.Sprintf("%*d ", gw-1, lineIdx+1)
		for j, ch := range numStr {
			e.screen.SetContent(j, screenY, ch, nil, gutterStyle)
		}
		e.drawLine(lineIdx, screenY, gw, width)
	}

	// Cursor positionieren
	switch e.prompt {
	case promptSaveAs:
		cx := textCellWidth(" Speichern unter: " + string(e.promptInput))
		if cx < width {
			e.screen.ShowCursor(cx, height-1)
		} else {
			e.screen.HideCursor()
		}
	case promptSearch:
		cx := textCellWidth(" Suchen: " + string(e.promptInput))
		if cx < width {
			e.screen.ShowCursor(cx, height-1)
		} else {
			e.screen.HideCursor()
		}
	case promptGoto:
		cx := textCellWidth(" Gehe zu Zeile: " + string(e.promptInput))
		if cx < width {
			e.screen.ShowCursor(cx, height-1)
		} else {
			e.screen.HideCursor()
		}
	default:
		cx := gw + cursorCol - e.scrollX
		screenCursorY := e.cursorY - e.scrollY + 1
		if cx >= gw && cx < width && screenCursorY >= 1 && screenCursorY <= textHeight {
			e.screen.ShowCursor(cx, screenCursorY)
		} else {
			e.screen.HideCursor()
		}
	}
}

// drawBar füllt eine horizontale Zeile mit msg (aufgefüllt bis width)
func drawBar(screen tcell.Screen, y, width int, msg string, style tcell.Style) {
	col := 0
	g := uniseg.NewGraphemes(msg)
	for g.Next() && col < width {
		cluster := g.Str()
		w := graphemeCellWidth(cluster, col)
		if col+w > width {
			break
		}
		if cluster == "\t" {
			for i := 0; i < w; i++ {
				screen.SetContent(col+i, y, ' ', nil, style)
			}
		} else {
			screen.Put(col, y, cluster, style)
		}
		col += w
	}
	for ; col < width; col++ {
		screen.SetContent(col, y, ' ', nil, style)
	}
}
