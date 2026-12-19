package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func newTestEditor() *Editor {
	return &Editor{
		lines:           [][]rune{{}},
		hadFinalNewline: true,
	}
}

func linesToStrings(lines [][]rune) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = string(l)
	}
	return out
}

func setLines(e *Editor, lines ...string) {
	e.lines = make([][]rune, len(lines))
	for i, l := range lines {
		e.lines[i] = []rune(l)
	}
}

func assertLines(t *testing.T, e *Editor, want ...string) {
	t.Helper()
	got := linesToStrings(e.lines)
	if len(got) != len(want) {
		t.Fatalf("line count = %d, want %d (got %#v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %q, want %q (all lines: %#v)", i, got[i], want[i], got)
		}
	}
}

func keyEvent(key tcell.Key, r rune) *tcell.EventKey {
	return tcell.NewEventKey(key, r, tcell.ModNone)
}

func keyEventMod(key tcell.Key, mod tcell.ModMask) *tcell.EventKey {
	return tcell.NewEventKey(key, 0, mod)
}

// --- selBounds / isInSelection ---

func TestSelBoundsAnchorBeforeCursor(t *testing.T) {
	e := newTestEditor()
	e.selAnchorY, e.selAnchorX = 0, 0
	e.cursorY, e.cursorX = 0, 5
	sy, sx, ey, ex := e.selBounds()
	if sy != 0 || sx != 0 || ey != 0 || ex != 5 {
		t.Fatalf("selBounds() = (%d,%d,%d,%d), want (0,0,0,5)", sy, sx, ey, ex)
	}
}

func TestSelBoundsAnchorAfterCursor(t *testing.T) {
	e := newTestEditor()
	e.selAnchorY, e.selAnchorX = 1, 2
	e.cursorY, e.cursorX = 0, 5
	sy, sx, ey, ex := e.selBounds()
	if sy != 0 || sx != 5 || ey != 1 || ex != 2 {
		t.Fatalf("selBounds() = (%d,%d,%d,%d), want (0,5,1,2) — cursor should become start when it precedes the anchor", sy, sx, ey, ex)
	}
}

func TestSelBoundsSameLineAnchorAfterCursor(t *testing.T) {
	e := newTestEditor()
	e.selAnchorY, e.selAnchorX = 0, 5
	e.cursorY, e.cursorX = 0, 2
	sy, sx, ey, ex := e.selBounds()
	if sy != 0 || sx != 2 || ey != 0 || ex != 5 {
		t.Fatalf("selBounds() = (%d,%d,%d,%d), want (0,2,0,5)", sy, sx, ey, ex)
	}
}

func TestSelBoundsDegenerate(t *testing.T) {
	e := newTestEditor()
	e.selAnchorY, e.selAnchorX = 3, 4
	e.cursorY, e.cursorX = 3, 4
	sy, sx, ey, ex := e.selBounds()
	if sy != 3 || sx != 4 || ey != 3 || ex != 4 {
		t.Fatalf("selBounds() = (%d,%d,%d,%d), want (3,4,3,4) for a zero-width selection", sy, sx, ey, ex)
	}
}

func TestIsInSelectionMultiLine(t *testing.T) {
	e := newTestEditor()
	// Selection spans (0,3) to (2,1)
	e.selAnchorY, e.selAnchorX = 0, 3
	e.cursorY, e.cursorX = 2, 1

	cases := []struct {
		y, x int
		want bool
		desc string
	}{
		{0, 2, false, "before start column on start line"},
		{0, 3, true, "exactly at start (inclusive)"},
		{0, 100, true, "past start column, still on start line"},
		{1, 0, true, "middle line, any column"},
		{1, 9999, true, "middle line, far column"},
		{2, 0, true, "before end column on end line"},
		{2, 1, false, "exactly at end column (exclusive)"},
		{2, 2, false, "past end column on end line"},
		{3, 0, false, "line beyond selection"},
		{-1, 0, false, "line before selection"},
	}
	for _, c := range cases {
		got := e.isInSelection(c.y, c.x)
		if got != c.want {
			t.Errorf("isInSelection(%d,%d) = %v, want %v (%s)", c.y, c.x, got, c.want, c.desc)
		}
	}
}

// --- searchFrom ---

func TestSearchFromForwardMatch(t *testing.T) {
	e := newTestEditor()
	setLines(e, "hello world", "goodbye world", "hello again")
	ok := e.searchFrom("world", 0, 0)
	if !ok {
		t.Fatal("searchFrom() = false, want true")
	}
	if e.cursorY != 0 || e.cursorX != 6 {
		t.Fatalf("cursor = (%d,%d), want (0,6)", e.cursorY, e.cursorX)
	}
}

func TestSearchFromWrapsAround(t *testing.T) {
	e := newTestEditor()
	setLines(e, "hello world", "goodbye world", "nothing here")
	// Start searching from the last line — the only matches are on lines 0 and 1,
	// both before the start point, so this must wrap around.
	ok := e.searchFrom("world", 2, 0)
	if !ok {
		t.Fatal("searchFrom() = false, want true (should wrap around to line 0)")
	}
	if e.cursorY != 0 || e.cursorX != 6 {
		t.Fatalf("cursor = (%d,%d), want (0,6) after wraparound", e.cursorY, e.cursorX)
	}
}

func TestSearchFromNoMatch(t *testing.T) {
	e := newTestEditor()
	setLines(e, "hello world", "goodbye world")
	startY, startX := 0, 0
	e.cursorY, e.cursorX = startY, startX
	ok := e.searchFrom("nonexistent", startY, startX)
	if ok {
		t.Fatal("searchFrom() = true, want false for a term that doesn't exist")
	}
	if e.cursorY != startY || e.cursorX != startX {
		t.Fatalf("cursor moved to (%d,%d) despite no match — should stay put", e.cursorY, e.cursorX)
	}
}

func TestSearchFromAdvancesPastCurrentMatch(t *testing.T) {
	e := newTestEditor()
	setLines(e, "aa aa aa")
	// Searching from just after the first match's start should find the second.
	ok := e.searchFrom("aa", 0, 1)
	if !ok {
		t.Fatal("searchFrom() = false, want true")
	}
	if e.cursorX != 3 {
		t.Fatalf("cursorX = %d, want 3 (second occurrence)", e.cursorX)
	}
}

// --- loadFile ---

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.txt")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}
	return path
}

func TestLoadFileTrailingNewline(t *testing.T) {
	path := writeTempFile(t, "line1\nline2\n")
	lines, trailingNL, _, err := loadFile(path)
	if err != nil {
		t.Fatalf("loadFile() error = %v", err)
	}
	if !trailingNL {
		t.Error("trailingNL = false, want true")
	}
	if got := linesToStrings(lines); len(got) != 2 || got[0] != "line1" || got[1] != "line2" {
		t.Fatalf("lines = %#v, want [line1 line2]", got)
	}
}

func TestLoadFileNoTrailingNewline(t *testing.T) {
	path := writeTempFile(t, "line1\nline2")
	lines, trailingNL, _, err := loadFile(path)
	if err != nil {
		t.Fatalf("loadFile() error = %v", err)
	}
	if trailingNL {
		t.Error("trailingNL = true, want false")
	}
	if got := linesToStrings(lines); len(got) != 2 || got[0] != "line1" || got[1] != "line2" {
		t.Fatalf("lines = %#v, want [line1 line2]", got)
	}
}

func TestLoadFileStripsBOM(t *testing.T) {
	path := writeTempFile(t, "\ufeffhello\n")
	lines, trailingNL, _, err := loadFile(path)
	if err != nil {
		t.Fatalf("loadFile() error = %v", err)
	}
	if !trailingNL {
		t.Error("trailingNL = false, want true")
	}
	if got := linesToStrings(lines); len(got) != 1 || got[0] != "hello" {
		t.Fatalf("lines = %#v, want [hello] (BOM should be stripped)", got)
	}
}

func TestLoadFileNormalizesCRLF(t *testing.T) {
	path := writeTempFile(t, "line1\r\nline2\r\n")
	lines, trailingNL, crlf, err := loadFile(path)
	if err != nil {
		t.Fatalf("loadFile() error = %v", err)
	}
	if !trailingNL {
		t.Error("trailingNL = false, want true")
	}
	if !crlf {
		t.Error("crlf = false, want true")
	}
	if got := linesToStrings(lines); len(got) != 2 || got[0] != "line1" || got[1] != "line2" {
		t.Fatalf("lines = %#v, want [line1 line2] (CRLF should normalize to LF)", got)
	}
}

func TestLoadFileRejectsInvalidUTF8(t *testing.T) {
	// "café" Latin-1-kodiert: 0xE9 ist kein gültiges UTF-8-Folgebyte.
	path := writeTempFile(t, "caf\xe9\n")
	_, _, _, err := loadFile(path)
	if err == nil {
		t.Fatal("loadFile() error = nil, want an error for a non-UTF-8 file (must not silently corrupt it via U+FFFD)")
	}
	if os.IsNotExist(err) {
		t.Fatalf("loadFile() error = %v, want an encoding error, not 'file not found'", err)
	}
}

func TestLoadFileEmptyFile(t *testing.T) {
	path := writeTempFile(t, "")
	lines, trailingNL, _, err := loadFile(path)
	if err != nil {
		t.Fatalf("loadFile() error = %v", err)
	}
	if trailingNL {
		t.Error("trailingNL = true, want false for an empty file")
	}
	if len(lines) != 1 || len(lines[0]) != 0 {
		t.Fatalf("lines = %#v, want a single empty line", linesToStrings(lines))
	}
}

// --- saveFile round trip ---

func TestSaveFilePreservesTrailingNewline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	e := newTestEditor()
	e.filename = path
	setLines(e, "a", "b")
	e.hadFinalNewline = true
	if err := e.saveFile(); err != nil {
		t.Fatalf("saveFile() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read back saved file: %v", err)
	}
	if string(data) != "a\nb\n" {
		t.Fatalf("saved content = %q, want %q", data, "a\nb\n")
	}
}

func TestSaveFileOmitsTrailingNewlineWhenAbsentOnLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	e := newTestEditor()
	e.filename = path
	setLines(e, "a", "b")
	e.hadFinalNewline = false
	if err := e.saveFile(); err != nil {
		t.Fatalf("saveFile() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read back saved file: %v", err)
	}
	if string(data) != "a\nb" {
		t.Fatalf("saved content = %q, want %q", data, "a\nb")
	}
}

// --- undo grouping (regression test for RFX-P1-001 / D-003) ---

func TestUndoGroupsConsecutiveRunesIntoOneStep(t *testing.T) {
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'c'))
	assertLines(t, e, "abc")

	if len(e.undoStack) != 1 {
		t.Fatalf("undoStack has %d entries after 3 consecutive runes, want 1 (they should share one snapshot)", len(e.undoStack))
	}

	e.applyUndo()
	assertLines(t, e, "")
}

func TestTabAfterTypingGetsItsOwnUndoStep(t *testing.T) {
	// Regression test for RFX-P1-001 / D-003: Tab must not be folded into the
	// undo snapshot of the immediately preceding rune-insert run.
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'c'))
	e.HandleEvent(keyEvent(tcell.KeyTab, ' '))

	if len(e.undoStack) != 2 {
		t.Fatalf("undoStack has %d entries after runes+Tab, want 2 (one for the rune run, one for Tab)", len(e.undoStack))
	}

	// Undoing once should revert only the Tab, leaving "abc" — not revert
	// the runes as well.
	e.applyUndo()
	assertLines(t, e, "abc")

	// A second undo should revert the rune run, leaving an empty buffer.
	e.applyUndo()
	assertLines(t, e, "")
}

// --- Tab mit aktiver Auswahl rückt ein statt zu löschen ---

func TestTabIndentsSingleLineSelectionInsteadOfDeletingIt(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abcdef")
	e.selAnchorY, e.selAnchorX = 0, 1
	e.cursorY, e.cursorX = 0, 4
	e.selActive = true

	e.HandleEvent(keyEvent(tcell.KeyTab, ' '))

	assertLines(t, e, "    abcdef")
	if !e.selActive {
		t.Fatal("selActive = false, want selection to stay active after indenting")
	}
	if e.cursorX != 8 {
		t.Fatalf("cursorX = %d, want 8 (4 + tabWidth)", e.cursorX)
	}
	if e.selAnchorX != 5 {
		t.Fatalf("selAnchorX = %d, want 5 (1 + tabWidth)", e.selAnchorX)
	}
}

func TestTabIndentsEveryLineTouchedByMultiLineSelection(t *testing.T) {
	e := newTestEditor()
	setLines(e, "one", "two", "three")
	e.selAnchorY, e.selAnchorX = 0, 1
	e.cursorY, e.cursorX = 2, 2
	e.selActive = true

	e.HandleEvent(keyEvent(tcell.KeyTab, ' '))

	assertLines(t, e, "    one", "    two", "    three")
	if !e.selActive {
		t.Fatal("selActive = false, want selection to stay active after indenting")
	}
}

func TestTabIndentPushesExactlyOneUndoStep(t *testing.T) {
	e := newTestEditor()
	setLines(e, "one", "two")
	e.selAnchorY, e.selAnchorX = 0, 0
	e.cursorY, e.cursorX = 1, 3
	e.selActive = true

	e.HandleEvent(keyEvent(tcell.KeyTab, ' '))
	if len(e.undoStack) != 1 {
		t.Fatalf("undoStack has %d entries, want 1", len(e.undoStack))
	}
	e.applyUndo()
	assertLines(t, e, "one", "two")
}

func TestTabWithEmptySelectionInsertsNormalTabInstead(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abcdef")
	e.selAnchorY, e.selAnchorX = 0, 2
	e.cursorY, e.cursorX = 0, 2 // Anker == Cursor: Auswahl ohne Ausdehnung
	e.selActive = true

	e.HandleEvent(keyEvent(tcell.KeyTab, ' '))

	if e.selActive {
		t.Fatal("selActive = true, want false — an empty selection resolves to a normal Tab")
	}
	assertLines(t, e, "ab  cdef") // nächster Tab-Stop nach Spalte 2 ist Spalte 4 (2 Leerzeichen)
	if e.cursorX != 4 {
		t.Fatalf("cursorX = %d, want 4", e.cursorX)
	}
}

func TestUndoStackCapped(t *testing.T) {
	e := newTestEditor()
	for i := 0; i < maxUndoStates+50; i++ {
		e.HandleEvent(keyEvent(tcell.KeyTab, ' '))
	}
	if len(e.undoStack) != maxUndoStates {
		t.Fatalf("undoStack has %d entries, want it capped at %d", len(e.undoStack), maxUndoStates)
	}
}

// --- clipboard: QE_CLIPBOARD_SOCKET regression test (RFX-CB-002 / D-005) ---

func TestWriteClipboardUsesSocketWhenSet(t *testing.T) {
	// Regression test for RFX-CB-002: the Perl/VTE Unix-socket clipboard bridge
	// (present in git history, briefly dropped from an uncommitted refactor that
	// introduced glippy) must take priority over glippy and the shell fallbacks.
	_, received := startClipboardSocket(t)

	e := newTestEditor()
	e.clipboard = [][]rune{[]rune("hello via socket")}
	e.writeClipboard()

	select {
	case got := <-received:
		if got != "hello via socket" {
			t.Fatalf("socket received %q, want %q", got, "hello via socket")
		}
		if !e.clipboardSynced {
			t.Fatal("clipboardSynced = false after a successful socket write")
		}
		if e.statusMsg != "Kopiert" {
			t.Fatalf("statusMsg = %q, want %q", e.statusMsg, "Kopiert")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for writeClipboard to write to QE_CLIPBOARD_SOCKET")
	}
}

func startClipboardSocket(t *testing.T) (string, <-chan string) {
	t.Helper()
	sockPath := filepath.Join(t.TempDir(), "qe-clip.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("failed to listen on unix socket: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	received := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 64*1024)
		n, _ := conn.Read(buf)
		received <- string(buf[:n])
	}()

	t.Setenv("QE_CLIPBOARD_MODE", "native")
	t.Setenv("QE_CLIPBOARD_SOCKET", sockPath)
	return sockPath, received
}

func TestCopyToClipboardSelectionKeepsSelection(t *testing.T) {
	_, received := startClipboardSocket(t)
	e := newTestEditor()
	setLines(e, "abcd", "ef")
	e.selActive = true
	e.selAnchorX, e.selAnchorY = 1, 0
	e.cursorX, e.cursorY = 2, 1

	e.copyToClipboard(false)

	select {
	case got := <-received:
		if got != "bcd\nef" {
			t.Fatalf("socket received %q, want %q", got, "bcd\nef")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for copied selection")
	}
	if !e.selActive {
		t.Fatal("selActive = false, want the selection to stay highlighted")
	}
}

func TestFinishMouseSelectionCopies(t *testing.T) {
	_, received := startClipboardSocket(t)
	e := newTestEditor()
	setLines(e, "abc")
	e.selActive = true
	e.selAnchorX, e.selAnchorY = 0, 0
	e.cursorX, e.cursorY = 2, 0
	e.dragActive = true

	e.finishMouseSelection()

	select {
	case got := <-received:
		if got != "ab" {
			t.Fatalf("socket received %q, want %q", got, "ab")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for mouse selection copy")
	}
	if e.dragActive {
		t.Fatal("dragActive = true after finishing the selection")
	}
	if !e.selActive {
		t.Fatal("selActive = false, want the selection to stay highlighted")
	}
}

func TestFinishMouseSelectionClickClearsSelection(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abc")
	e.selActive = true
	e.selAnchorX, e.selAnchorY = 1, 0
	e.cursorX, e.cursorY = 1, 0
	e.dragActive = true

	e.finishMouseSelection()
	if e.selActive {
		t.Fatal("selActive = true after a click without dragging")
	}
}

func TestOSC52Sequence(t *testing.T) {
	if got, want := osc52Sequence("hi", false), "\x1b]52;c;aGk=\x07"; got != want {
		t.Fatalf("osc52Sequence(no tmux) = %q, want %q", got, want)
	}
	if got, want := osc52Sequence("hi", true), "\x1bPtmux;\x1b\x1b]52;c;aGk=\x07\x1b\\"; got != want {
		t.Fatalf("osc52Sequence(tmux) = %q, want %q", got, want)
	}
}

func TestPreferOSC52(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_CLIENT", "")
	t.Setenv("SSH_TTY", "")
	t.Setenv("QE_CLIPBOARD_MODE", "")
	if preferOSC52() {
		t.Fatal("preferOSC52() = true for a local session")
	}

	t.Setenv("SSH_CONNECTION", "10.0.0.1 1234 10.0.0.2 22")
	if !preferOSC52() {
		t.Fatal("preferOSC52() = false for an SSH session")
	}

	t.Setenv("QE_CLIPBOARD_MODE", "native")
	if preferOSC52() {
		t.Fatal("preferOSC52() = true despite QE_CLIPBOARD_MODE=native")
	}

	t.Setenv("QE_CLIPBOARD_MODE", "osc52")
	if !preferOSC52() {
		t.Fatal("preferOSC52() = false despite QE_CLIPBOARD_MODE=osc52")
	}
}

func TestWriteOSC52ClipboardRejectsOversizedPayload(t *testing.T) {
	err := writeOSC52Clipboard(strings.Repeat("x", osc52MaxBytes+1))
	if err == nil {
		t.Fatal("writeOSC52Clipboard() = nil, want an error for an oversized payload")
	}
}

// --- status message (RFX-CB-001 / RFX-CB-003) ---

func TestSetStatusMsg(t *testing.T) {
	e := newTestEditor()
	before := time.Now()
	e.setStatusMsg("test message")
	if e.statusMsg != "test message" {
		t.Fatalf("statusMsg = %q, want %q", e.statusMsg, "test message")
	}
	if e.statusMsgTime.Before(before) {
		t.Fatal("statusMsgTime was not updated to the current time")
	}
}

func TestVersionLabel(t *testing.T) {
	old := buildNumber
	t.Cleanup(func() { buildNumber = old })

	buildNumber = ""
	if got := versionLabel(); got != version {
		t.Fatalf("versionLabel() = %q, want %q", got, version)
	}
	buildNumber = "7"
	if got := versionLabel(); got != version+" (build 7)" {
		t.Fatalf("versionLabel() = %q, want %q", got, version+" (build 7)")
	}
}

// --- searchFrom: Unicode (Regressionsschutz für Byte-/Runen-Offsets) ---

func TestSearchFromMultibyteMatchPositions(t *testing.T) {
	cases := []struct {
		name          string
		line          string
		term          string
		startX, wantX int
	}{
		{"emoji before match", "😀a", "a", 0, 1},
		{"accent before match", "éabc", "b", 0, 2},
		{"start after emoji", "😀a😀b", "b", 2, 3},
		{"multibyte search term", "xé😀y", "😀", 0, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEditor()
			setLines(e, c.line)
			if !e.searchFrom(c.term, 0, c.startX) {
				t.Fatalf("searchFrom(%q) = false, want true", c.term)
			}
			if e.cursorX != c.wantX {
				t.Fatalf("cursorX = %d, want %d (rune index)", e.cursorX, c.wantX)
			}
		})
	}
}

func TestSearchFromMultibyteThenEditDoesNotPanic(t *testing.T) {
	e := newTestEditor()
	setLines(e, "😀a")
	if !e.searchFrom("a", 0, 0) {
		t.Fatal("searchFrom() = false, want true")
	}
	// Vor dem Fix stand cursorX hier auf 4 (Byte-Offset) statt 1 und der
	// folgende Edit löste eine Slice-Bounds-Panic aus.
	e.HandleEvent(keyEvent(tcell.KeyRune, 'x'))
	assertLines(t, e, "😀xa")
}

func TestSearchFromEmojiThenBackspaceDoesNotPanic(t *testing.T) {
	e := newTestEditor()
	setLines(e, "😀😀")
	if !e.searchFrom("😀", 0, 1) {
		t.Fatal("searchFrom() = false, want true")
	}
	e.HandleEvent(keyEvent(tcell.KeyBackspace, 0))
	assertLines(t, e, "😀")
}

// --- saveFile: Fehlerbehandlung ---

func TestSaveFileWithoutFilenameReturnsError(t *testing.T) {
	e := newTestEditor()
	if err := e.saveFile(); err == nil {
		t.Fatal("saveFile() error = nil, want an error when no filename is set")
	}
}

func TestSaveWithStatusReportsError(t *testing.T) {
	e := newTestEditor()
	e.filename = filepath.Join(t.TempDir(), "missing", "out.txt")
	if err := e.saveWithStatus(); err == nil {
		t.Fatal("saveWithStatus() error = nil, want an error")
	}
	if e.statusMsg == "" {
		t.Fatal("statusMsg is empty, want a save error message")
	}
}

func TestSaveExitPromptDoesNotExitOnSaveError(t *testing.T) {
	e := newTestEditor()
	e.filename = filepath.Join(t.TempDir(), "missing", "out.txt")
	e.dirty = true
	e.prompt = promptSaveExit

	if exit := e.HandlePrompt(keyEvent(tcell.KeyRune, 'j')); exit {
		t.Fatal("HandlePrompt() = true, want false so the editor stays open")
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone after a failed save", e.prompt)
	}
	if e.exitAfterSave {
		t.Fatal("exitAfterSave = true after a failed save")
	}
	if e.statusMsg == "" {
		t.Fatal("statusMsg is empty, want a save error message")
	}
}

func TestSaveExitPromptExitsOnSuccessfulSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	e := newTestEditor()
	e.filename = path
	setLines(e, "hello")
	e.dirty = true
	e.prompt = promptSaveExit

	if exit := e.HandlePrompt(keyEvent(tcell.KeyRune, 'j')); !exit {
		t.Fatal("HandlePrompt() = false, want true after a successful save")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved file: %v", err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("saved content = %q, want %q", data, "hello\n")
	}
	if e.dirty {
		t.Fatal("dirty = true after a successful save")
	}
}

func TestSaveAsPromptDoesNotExitOnSaveError(t *testing.T) {
	e := newTestEditor()
	e.prompt = promptSaveAs
	e.promptInput = []rune(filepath.Join(t.TempDir(), "missing", "out.txt"))
	e.exitAfterSave = true

	if exit := e.HandlePrompt(keyEvent(tcell.KeyEnter, 0)); exit {
		t.Fatal("HandlePrompt() = true, want false so the editor stays open")
	}
	if e.exitAfterSave {
		t.Fatal("exitAfterSave = true after a failed Save As")
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone after a failed Save As", e.prompt)
	}
	if e.statusMsg == "" {
		t.Fatal("statusMsg is empty, want a save error message")
	}
}

func TestSaveAsPromptExitsOnSuccessfulSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	e := newTestEditor()
	setLines(e, "hello")
	e.prompt = promptSaveAs
	e.promptInput = []rune(path)
	e.exitAfterSave = true

	if exit := e.HandlePrompt(keyEvent(tcell.KeyEnter, 0)); !exit {
		t.Fatal("HandlePrompt() = false, want true after a successful Save As")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read saved file: %v", err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("saved content = %q, want %q", data, "hello\n")
	}
}

func TestSaveAsAsksForOverwriteConfirmationWhenTargetExists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed existing file: %v", err)
	}
	e := newTestEditor()
	setLines(e, "new content")
	e.prompt = promptSaveAs
	e.promptInput = []rune(path)

	if exit := e.HandlePrompt(keyEvent(tcell.KeyEnter, 0)); exit {
		t.Fatal("HandlePrompt() = true, want false — overwrite not yet confirmed")
	}
	if e.prompt != promptSaveAsOverwrite {
		t.Fatalf("prompt = %v, want promptSaveAsOverwrite", e.prompt)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "original\n" {
		t.Fatalf("file content = %q, want unchanged %q (not yet overwritten)", data, "original\n")
	}
}

func TestSaveAsOverwriteConfirmYesSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed existing file: %v", err)
	}
	e := newTestEditor()
	setLines(e, "new content")
	e.prompt = promptSaveAsOverwrite
	e.promptInput = []rune(path)

	if exit := e.HandlePrompt(keyEvent(tcell.KeyRune, 'j')); exit {
		t.Fatal("HandlePrompt() = true, want false (no exitAfterSave set)")
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone after confirming overwrite", e.prompt)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "new content\n" {
		t.Fatalf("file content = %q, want %q", data, "new content\n")
	}
}

func TestSaveAsOverwriteConfirmNoReturnsToPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed existing file: %v", err)
	}
	e := newTestEditor()
	setLines(e, "new content")
	e.prompt = promptSaveAsOverwrite
	e.promptInput = []rune(path)

	e.HandlePrompt(keyEvent(tcell.KeyRune, 'n'))
	if e.prompt != promptSaveAs {
		t.Fatalf("prompt = %v, want promptSaveAs (back to editing the filename)", e.prompt)
	}
	if string(e.promptInput) != path {
		t.Fatalf("promptInput = %q, want unchanged %q", e.promptInput, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "original\n" {
		t.Fatalf("file content = %q, want unchanged %q", data, "original\n")
	}
}

func TestSaveAsOverwriteConfirmEscapeCancels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed existing file: %v", err)
	}
	e := newTestEditor()
	e.prompt = promptSaveAsOverwrite
	e.promptInput = []rune(path)
	e.exitAfterSave = true

	if exit := e.HandlePrompt(keyEvent(tcell.KeyEscape, 0)); exit {
		t.Fatal("HandlePrompt() = true, want false")
	}
	if e.prompt != promptNone || len(e.promptInput) != 0 {
		t.Fatalf("prompt = %v, promptInput = %q, want promptNone and empty", e.prompt, e.promptInput)
	}
	if e.exitAfterSave {
		t.Fatal("exitAfterSave = true after Escape, want false")
	}
}

func TestSaveAsSameFilenameSkipsOverwritePrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed existing file: %v", err)
	}
	e := newTestEditor()
	setLines(e, "new content")
	e.filename = path // Datei ist bereits die aktuell geöffnete — kein "fremdes" Überschreiben
	e.prompt = promptSaveAs
	e.promptInput = []rune(path)

	e.HandlePrompt(keyEvent(tcell.KeyEnter, 0))
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone (saved directly, no overwrite prompt)", e.prompt)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "new content\n" {
		t.Fatalf("file content = %q, want %q", data, "new content\n")
	}
}

// --- atomisches Speichern ---

func TestSaveFilePreservesMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode.txt")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	e := newTestEditor()
	e.filename = path
	setLines(e, "new")
	if err := e.saveFile(); err != nil {
		t.Fatalf("saveFile() error = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("mode = %o, want 600", got)
	}
}

func TestSaveFileKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(target, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}
	e := newTestEditor()
	e.filename = link
	setLines(e, "new")
	if err := e.saveFile(); err != nil {
		t.Fatalf("saveFile() error = %v", err)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("saveFile() replaced the symlink with a regular file")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new\n" {
		t.Fatalf("target content = %q, want %q", data, "new\n")
	}
}

func TestSaveFileLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	e := newTestEditor()
	e.filename = path
	setLines(e, "hello")
	if err := e.saveFile(); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".out.txt.qe-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}

// --- nicht-atomarer Fallback von writeFileAtomic (keine Schreibrechte im Verzeichnis) ---

func TestWriteFileAtomicFallsBackNonAtomicallyWhenDirIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("failed to seed target file: %v", err)
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatalf("failed to make dir read-only: %v", err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0755) })

	nonAtomic, err := writeFileAtomic(path, []byte("new"), 0644)
	if err != nil {
		t.Fatalf("writeFileAtomic() error = %v, want nil", err)
	}
	if !nonAtomic {
		t.Fatal("nonAtomic = false, want true — CreateTemp must fail with ErrPermission in a read-only dir")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "new" {
		t.Fatalf("file content = %q, want %q", data, "new")
	}
}

func TestWriteFileAtomicReportsAtomicPathForOrdinaryWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "target.txt")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("failed to seed target file: %v", err)
	}
	nonAtomic, err := writeFileAtomic(path, []byte("new"), 0644)
	if err != nil {
		t.Fatalf("writeFileAtomic() error = %v, want nil", err)
	}
	if nonAtomic {
		t.Fatal("nonAtomic = true, want false for an ordinary writable-dir save")
	}
}

func TestSaveFileShowsStatusMessageOnNonAtomicFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatalf("failed to seed target file: %v", err)
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatalf("failed to make dir read-only: %v", err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0755) })

	e := newTestEditor()
	e.filename = path
	setLines(e, "new")
	e.hadFinalNewline = false

	if err := e.saveFile(); err != nil {
		t.Fatalf("saveFile() error = %v, want nil", err)
	}
	if e.statusMsg == "" {
		t.Fatal("statusMsg is empty, want a non-atomic-fallback notice")
	}
}

// --- Warnung bei externer Dateiänderung ---

func TestTrySaveAsksForConfirmationWhenFileChangedExternallySinceLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed file: %v", err)
	}
	e := newTestEditor()
	e.filename = path
	setLines(e, "original")
	e.markSaved() // simuliert den Zustand direkt nach dem Laden

	// Ein anderer Prozess ändert die Datei, während qe sie offen hat.
	if err := os.WriteFile(path, []byte("changed externally, much longer than before\n"), 0644); err != nil {
		t.Fatalf("failed to simulate external change: %v", err)
	}

	setLines(e, "user edit")
	if quit := e.trySave(); quit {
		t.Fatal("trySave() = true, want false (must not quit before confirmation)")
	}
	if e.prompt != promptExternalChangeConfirm {
		t.Fatalf("prompt = %v, want promptExternalChangeConfirm", e.prompt)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "changed externally, much longer than before\n" {
		t.Fatalf("file content = %q, want unchanged (not yet confirmed)", data)
	}
}

func TestTrySaveSavesDirectlyWhenNoExternalChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed file: %v", err)
	}
	e := newTestEditor()
	e.filename = path
	setLines(e, "original")
	e.markSaved()

	setLines(e, "user edit")
	if quit := e.trySave(); quit {
		t.Fatal("trySave() = true, want false (exitAfterSave not set)")
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone (no external change, direct save)", e.prompt)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "user edit\n" {
		t.Fatalf("file content = %q, want %q", data, "user edit\n")
	}
}

func TestExternalChangeConfirmYesSavesAnyway(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0644); err != nil {
		t.Fatalf("failed to seed file: %v", err)
	}
	e := newTestEditor()
	e.filename = path
	e.prompt = promptExternalChangeConfirm
	setLines(e, "user edit")

	if exit := e.HandlePrompt(keyEvent(tcell.KeyRune, 'j')); exit {
		t.Fatal("HandlePrompt() = true, want false (no exitAfterSave set)")
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone after confirming", e.prompt)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "user edit\n" {
		t.Fatalf("file content = %q, want %q", data, "user edit\n")
	}
}

func TestExternalChangeConfirmNoCancelsSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("changed externally\n"), 0644); err != nil {
		t.Fatalf("failed to seed file: %v", err)
	}
	e := newTestEditor()
	e.filename = path
	e.prompt = promptExternalChangeConfirm
	setLines(e, "user edit")

	e.HandlePrompt(keyEvent(tcell.KeyRune, 'n'))
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone after declining", e.prompt)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "changed externally\n" {
		t.Fatalf("file content = %q, want unchanged", data)
	}
}

func TestExternalChangeConfirmEscapeCancelsQuit(t *testing.T) {
	e := newTestEditor()
	e.prompt = promptExternalChangeConfirm
	e.exitAfterSave = true

	if exit := e.HandlePrompt(keyEvent(tcell.KeyEscape, 0)); exit {
		t.Fatal("HandlePrompt() = true, want false")
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone", e.prompt)
	}
	if e.exitAfterSave {
		t.Fatal("exitAfterSave = true after Escape, want false")
	}
}

func TestSaveFilePreservesCRLF(t *testing.T) {
	e := newTestEditor()
	e.filename = filepath.Join(t.TempDir(), "crlf.txt")
	e.crlf = true
	setLines(e, "a", "b")
	if err := e.saveFile(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(e.filename)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "a\r\nb\r\n" {
		t.Fatalf("saved content = %q, want %q", data, "a\r\nb\r\n")
	}
}

func TestSaveNewEmptyFileStaysEmpty(t *testing.T) {
	e := newTestEditor()
	e.filename = filepath.Join(t.TempDir(), "empty.txt")
	e.newFile = true
	if err := e.saveFile(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(e.filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Fatalf("saved empty file content = %q, want empty", data)
	}
	if e.newFile {
		t.Fatal("newFile = true after a successful save")
	}
}

// --- Undo: Gruppierung, No-Ops, Speicherbudget, Dirty-Status ---

func TestUndoGroupingResetsOnCursorMovement(t *testing.T) {
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRight, 0))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	if len(e.undoStack) != 2 {
		t.Fatalf("undoStack has %d entries after a<Right>b, want 2", len(e.undoStack))
	}
	e.applyUndo()
	assertLines(t, e, "a")
}

func TestNoopEditsDoNotPushUndo(t *testing.T) {
	e := newTestEditor()
	for i := 0; i < 3; i++ {
		e.HandleEvent(keyEvent(tcell.KeyBackspace, 0))
		e.HandleEvent(keyEvent(tcell.KeyDelete, 0))
		e.HandleEvent(keyEvent(tcell.KeyF8, 0))
	}
	if len(e.undoStack) != 0 {
		t.Fatalf("undoStack has %d entries after no-op edits, want 0", len(e.undoStack))
	}
}

func TestUndoBytesTrackedAndReleased(t *testing.T) {
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	if e.undoBytes <= 0 {
		t.Fatal("undoBytes = 0 after pushUndo(), want a positive estimate")
	}
	e.applyUndo()
	if e.undoBytes != 0 {
		t.Fatalf("undoBytes = %d after applyUndo(), want 0", e.undoBytes)
	}
}

func TestUndoByteBudgetEvictsOldest(t *testing.T) {
	oldLimit := maxUndoBytes
	maxUndoBytes = 200
	t.Cleanup(func() { maxUndoBytes = oldLimit })

	e := newTestEditor()
	for i := 0; i < 20; i++ {
		e.pushUndo()
	}
	if e.undoBytes > maxUndoBytes {
		t.Fatalf("undoBytes = %d, want <= %d", e.undoBytes, maxUndoBytes)
	}
	if len(e.undoStack) == 0 || len(e.undoStack) >= 20 {
		t.Fatalf("undoStack has %d entries, want a reduced non-empty history", len(e.undoStack))
	}
}

func TestUndoRestoresDirtyFlag(t *testing.T) {
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	if !e.dirty {
		t.Fatal("dirty = false after an edit")
	}
	e.applyUndo()
	if e.dirty {
		t.Fatal("dirty = true after undoing back to the clean state")
	}
}

func TestUndoAfterSaveRestoresDirtyState(t *testing.T) {
	e := newTestEditor()
	e.filename = filepath.Join(t.TempDir(), "undo.txt")
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'c'))
	if err := e.saveFile(); err != nil {
		t.Fatal(err)
	}
	if e.dirty {
		t.Fatal("dirty = true after a successful save")
	}

	e.applyUndo()
	assertLines(t, e, "")
	if !e.dirty {
		t.Fatal("dirty = false after undoing away from the saved content")
	}
}

func TestUndoBackToSavedContentClearsDirty(t *testing.T) {
	e := newTestEditor()
	e.filename = filepath.Join(t.TempDir(), "undo.txt")
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'c'))
	if err := e.saveFile(); err != nil {
		t.Fatal(err)
	}
	e.HandleEvent(keyEvent(tcell.KeyRune, 'd'))
	if !e.dirty {
		t.Fatal("dirty = false after editing past the saved state")
	}

	e.applyUndo()
	assertLines(t, e, "abc")
	if e.dirty {
		t.Fatal("dirty = true after undoing back to the saved content")
	}
}

// --- applyRedo ---

func TestRedoRestoresUndoneState(t *testing.T) {
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRight, 0)) // bricht die Rune-Undo-Gruppierung auf
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	e.applyUndo()
	assertLines(t, e, "a")

	e.applyRedo()
	assertLines(t, e, "ab")
	if e.cursorX != 2 {
		t.Fatalf("cursorX = %d after redo, want 2 (end of \"ab\")", e.cursorX)
	}
}

func TestRedoIsNoopWithNothingToRedo(t *testing.T) {
	e := newTestEditor()
	setLines(e, "hello")
	e.applyRedo() // nichts wurde rückgängig gemacht
	assertLines(t, e, "hello")
}

func TestRedoMultiLevelRoundTrip(t *testing.T) {
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRight, 0)) // bricht die Rune-Undo-Gruppierung auf
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	e.HandleEvent(keyEvent(tcell.KeyRight, 0))
	e.HandleEvent(keyEvent(tcell.KeyRune, 'c'))

	e.applyUndo()
	e.applyUndo()
	assertLines(t, e, "a")

	e.applyRedo()
	assertLines(t, e, "ab")
	e.applyRedo()
	assertLines(t, e, "abc")

	// Und wieder zurück.
	e.applyUndo()
	e.applyUndo()
	e.applyUndo()
	assertLines(t, e, "")
}

func TestNewEditClearsRedoStack(t *testing.T) {
	e := newTestEditor()
	e.HandleEvent(keyEvent(tcell.KeyRune, 'a'))
	e.HandleEvent(keyEvent(tcell.KeyRight, 0)) // bricht die Rune-Undo-Gruppierung auf
	e.HandleEvent(keyEvent(tcell.KeyRune, 'b'))
	e.applyUndo()
	if len(e.redoStack) == 0 {
		t.Fatal("redoStack is empty after applyUndo(), want a saved state to redo")
	}

	e.HandleEvent(keyEvent(tcell.KeyRune, 'x')) // neuer Edit — muss redoStack leeren
	if len(e.redoStack) != 0 {
		t.Fatalf("redoStack has %d entries after a new edit, want 0 (redo history invalidated)", len(e.redoStack))
	}
	assertLines(t, e, "ax")

	e.applyRedo() // no-op, nichts mehr zum Redo
	assertLines(t, e, "ax")
}

func TestRedoRespectsUndoStackCap(t *testing.T) {
	e := newTestEditor()
	for i := 0; i < maxUndoStates; i++ {
		e.pushUndo()
	}
	if len(e.undoStack) != maxUndoStates {
		t.Fatalf("undoStack has %d entries after filling to the cap, want %d", len(e.undoStack), maxUndoStates)
	}
	// Simuliert: ein Undo liegt bereits vor, während undoStack schon am Limit ist.
	e.redoStack = append(e.redoStack, e.snapshotState())

	e.applyRedo() // pushUndoState muss beim Cap die älteste Undo-Historie verwerfen
	if len(e.undoStack) > maxUndoStates {
		t.Fatalf("undoStack has %d entries after redo, want <= %d (cap)", len(e.undoStack), maxUndoStates)
	}
}

func TestF8DeletesSelection(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abc", "def")
	e.selActive = true
	e.selAnchorX, e.selAnchorY = 0, 0
	e.cursorX, e.cursorY = 0, 1

	e.HandleEvent(keyEvent(tcell.KeyF8, 0))
	assertLines(t, e, "def")
	if e.cursorX != 0 || e.cursorY != 0 {
		t.Fatalf("cursor = (%d,%d), want (0,0)", e.cursorX, e.cursorY)
	}
}

// --- Einfügen ---

func TestPasteSingleLine(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abc")
	e.cursorX = 1
	e.pasteClipboard([][]rune{[]rune("XY")})
	assertLines(t, e, "aXYbc")
	if e.cursorX != 3 {
		t.Fatalf("cursorX = %d, want 3", e.cursorX)
	}
}

func TestPasteMultiLine(t *testing.T) {
	e := newTestEditor()
	setLines(e, "ab", "cd")
	e.cursorX = 1
	e.pasteClipboard([][]rune{[]rune("X"), []rune("Y")})
	assertLines(t, e, "aX", "Yb", "cd")
	if e.cursorX != 1 || e.cursorY != 1 {
		t.Fatalf("cursor = (%d,%d), want (1,1)", e.cursorX, e.cursorY)
	}
}

func TestPasteReplacesSelection(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abcd")
	e.selActive = true
	e.selAnchorX, e.selAnchorY = 1, 0
	e.cursorX, e.cursorY = 3, 0

	e.pasteClipboard([][]rune{[]rune("XY")})
	assertLines(t, e, "aXYd")
	if e.selActive {
		t.Fatal("selActive = true after paste")
	}
}

func TestPasteEmptyClipboardIsNoop(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abc")
	e.cursorX = 1
	e.pasteClipboard([][]rune{{}})
	assertLines(t, e, "abc")
	if len(e.undoStack) != 0 {
		t.Fatalf("undoStack has %d entries after empty paste, want 0", len(e.undoStack))
	}
}

// --- Asynchrones Zwischenablage-Lesen (AUDIT_REPORT.md Befund Nr. 6) ---

func TestCtrlVPastesInternalClipboardImmediatelyWhenNotSynced(t *testing.T) {
	// Kein Systemzwischenablage-Zugriff nötig: clipboardSynced=false bedeutet,
	// der interne Stand ist noch aktuell, also sofort und synchron einfügen.
	e := newTestEditor()
	setLines(e, "abc")
	e.cursorX = 1
	e.clipboard = [][]rune{[]rune("XY")}
	e.clipboardSynced = false

	e.HandleEvent(keyEvent(tcell.KeyCtrlV, 0))

	assertLines(t, e, "aXYbc")
}

func TestCtrlVWithNoUsableInternalClipboardDoesNotBlock(t *testing.T) {
	// clipboard == nil erzwingt den Systemzwischenablage-Pfad. Der darf
	// HandleEvent nicht blockieren (früher: bis zu ~1s synchron im Event-Loop).
	e, _, _ := newSimEditor(t, "abc")
	e.cursorX = 1
	e.clipboard = nil

	done := make(chan struct{})
	go func() {
		e.HandleEvent(keyEvent(tcell.KeyCtrlV, 0))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("HandleEvent(KeyCtrlV) blocked for >100ms — clipboard read must be async")
	}
	// Der Puffer darf sich noch nicht geändert haben — das eigentliche Einfügen
	// passiert erst, wenn das pasteReadyEvent im Event-Loop ankommt.
	assertLines(t, e, "abc")
}

func TestRequestClipboardPastePostsReadyEvent(t *testing.T) {
	e, screen, _ := newSimEditor(t, "")
	e.requestClipboardPaste([][]rune{[]rune("fallback")})

	var ev tcell.Event
	done := make(chan struct{})
	go func() {
		ev = screen.PollEvent()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("no event posted within 2s")
	}

	pr, ok := ev.(pasteReadyEvent)
	if !ok {
		t.Fatalf("got event %T, want pasteReadyEvent", ev)
	}
	if string(pr.fallback[0]) != "fallback" {
		t.Fatalf("fallback = %v, want [fallback]", pr.fallback)
	}
}

func TestHandleClipboardPasteReadyUsesExternalResultWhenPresent(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abc")
	e.cursorX = 1
	e.handleClipboardPasteReady(pasteReadyEvent{
		lines:    [][]rune{[]rune("EXT")},
		fallback: [][]rune{[]rune("FALLBACK")},
	})
	assertLines(t, e, "aEXTbc")
}

func TestHandleClipboardPasteReadyFallsBackToInternalWhenExternalEmpty(t *testing.T) {
	e := newTestEditor()
	setLines(e, "abc")
	e.cursorX = 1
	e.handleClipboardPasteReady(pasteReadyEvent{
		lines:    nil,
		fallback: [][]rune{[]rune("FALLBACK")},
	})
	assertLines(t, e, "aFALLBACKbc")
}

// --- Unicode-Rendering ---

func TestGraphemeCellWidth(t *testing.T) {
	cases := []struct {
		text string
		col  int
		want int
	}{
		{"a", 0, 1},
		{"😀", 0, 2},
		{"\t", 0, 4},
		{"\t", 1, 3},
		{"\t", 4, 4},
		{"e\u0301", 0, 1},
	}
	for _, c := range cases {
		if got := graphemeCellWidth(c.text, c.col); got != c.want {
			t.Errorf("graphemeCellWidth(%q, %d) = %d, want %d", c.text, c.col, got, c.want)
		}
	}
}

func TestCellColumnAt(t *testing.T) {
	cases := []struct {
		line    string
		runeIdx int
		want    int
	}{
		{"abc", 0, 0},
		{"abc", 2, 2},
		{"abc", 3, 3},
		{"😀a", 0, 0},
		{"😀a", 1, 2},
		{"😀a", 2, 3},
		{"a\tb", 1, 1},
		{"a\tb", 2, 4},
		{"a\tb", 3, 5},
	}
	for _, c := range cases {
		if got := cellColumnAt([]rune(c.line), c.runeIdx); got != c.want {
			t.Errorf("cellColumnAt(%q, %d) = %d, want %d", c.line, c.runeIdx, got, c.want)
		}
	}
}

func TestRuneIndexAtCell(t *testing.T) {
	cases := []struct {
		line   string
		target int
		want   int
	}{
		{"abc", 0, 0},
		{"abc", 2, 2},
		{"abc", 3, 3},
		{"abc", 99, 3},
		{"😀a", 0, 0},
		{"😀a", 1, 0},
		{"😀a", 2, 1},
		{"a\tb", 1, 1},
		{"a\tb", 3, 1},
		{"a\tb", 4, 2},
	}
	for _, c := range cases {
		if got := runeIndexAtCell([]rune(c.line), c.target); got != c.want {
			t.Errorf("runeIndexAtCell(%q, %d) = %d, want %d", c.line, c.target, got, c.want)
		}
	}
}

func newSimEditor(t *testing.T, lines ...string) (*Editor, tcell.SimulationScreen, int) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("simulation screen init failed: %v", err)
	}
	screen.SetSize(40, 10)
	t.Cleanup(screen.Fini)

	e := newTestEditor()
	e.screen = screen
	setLines(e, lines...)
	e.hlDirty = false
	return e, screen, calcGutterWidth(len(lines))
}

func TestDrawWideRuneUsesTwoCells(t *testing.T) {
	e, screen, gw := newSimEditor(t, "😀a")
	e.cursorX = 2
	e.Draw()
	screen.Show()

	cells, width, _ := screen.GetContents()
	cell := func(x, y int) string { return string(cells[y*width+x].Runes) }
	if got := cell(gw, 1); got != "😀" {
		t.Fatalf("cell(gw,1) = %q, want %q", got, "😀")
	}
	if got := cell(gw+2, 1); got != "a" {
		t.Fatalf("cell(gw+2,1) = %q, want %q", got, "a")
	}
	cx, cy, visible := screen.GetCursor()
	if !visible || cx != gw+3 || cy != 1 {
		t.Fatalf("cursor = (%d,%d,%v), want (%d,1,true)", cx, cy, visible, gw+3)
	}
}

func TestDrawExpandsTabs(t *testing.T) {
	e, screen, gw := newSimEditor(t, "\tb")
	e.Draw()
	screen.Show()

	cells, width, _ := screen.GetContents()
	cell := func(x, y int) string { return string(cells[y*width+x].Runes) }
	for i := 0; i < tabWidth; i++ {
		if got := cell(gw+i, 1); got != " " {
			t.Fatalf("tab cell %d = %q, want a space", i, got)
		}
	}
	if got := cell(gw+tabWidth, 1); got != "b" {
		t.Fatalf("cell after tab = %q, want %q", got, "b")
	}
}

func TestDrawCombiningCluster(t *testing.T) {
	e, screen, gw := newSimEditor(t, "e\u0301x")
	e.cursorX = 2
	e.Draw()
	screen.Show()

	cells, width, _ := screen.GetContents()
	cell := func(x, y int) string { return string(cells[y*width+x].Runes) }
	if got := cell(gw, 1); got != "e\u0301" {
		t.Fatalf("cluster cell = %q, want %q", got, "e\u0301")
	}
	if got := cell(gw+1, 1); got != "x" {
		t.Fatalf("cell after cluster = %q, want %q", got, "x")
	}
	cx, _, visible := screen.GetCursor()
	if !visible || cx != gw+1 {
		t.Fatalf("cursor x = %d (visible=%v), want %d", cx, visible, gw+1)
	}
}

// --- scrollWheel ---

func TestScrollWheelMovesViewport(t *testing.T) {
	e := newTestEditor()
	setLines(e, makeNumberedLines(20)...)
	e.cursorY = 10
	e.scrollY = 5
	textHeight := 8 // sichtbar: Zeilen 5..12, Cursor bei 10 bleibt sichtbar

	e.scrollWheel(-2, textHeight)
	if e.scrollY != 3 {
		t.Fatalf("scrollY = %d, want 3 after scrolling up by 2", e.scrollY)
	}
	if e.cursorY != 10 {
		t.Fatalf("cursorY = %d, want unchanged 10 (cursor still inside view)", e.cursorY)
	}

	e.scrollWheel(4, textHeight)
	if e.scrollY != 7 {
		t.Fatalf("scrollY = %d, want 7 after scrolling down by 4 from 3", e.scrollY)
	}
}

func TestScrollWheelClampsAtBufferEdges(t *testing.T) {
	e := newTestEditor()
	setLines(e, makeNumberedLines(5)...)
	e.cursorY = 0
	e.scrollY = 0

	e.scrollWheel(-3, 4)
	if e.scrollY != 0 {
		t.Fatalf("scrollY = %d, want 0 (must not go negative)", e.scrollY)
	}

	e.scrollWheel(100, 4)
	if want := len(e.lines) - 1; e.scrollY != want {
		t.Fatalf("scrollY = %d, want %d (must not scroll past the last line)", e.scrollY, want)
	}
}

func TestScrollWheelDragsCursorBackIntoView(t *testing.T) {
	e := newTestEditor()
	setLines(e, makeNumberedLines(20)...)
	e.cursorY = 2
	e.cursorX = 3
	e.scrollY = 0
	textHeight := 5 // sichtbar: Zeilen 0..4

	e.scrollWheel(6, textHeight) // scrollY -> 6, sichtbar: 6..10 — Cursor (2) faellt raus
	if e.scrollY != 6 {
		t.Fatalf("scrollY = %d, want 6", e.scrollY)
	}
	if e.cursorY != 6 {
		t.Fatalf("cursorY = %d, want 6 (dragged to the new top edge)", e.cursorY)
	}
	if e.cursorX > len(e.lines[e.cursorY]) {
		t.Fatalf("cursorX = %d out of bounds for line %q", e.cursorX, string(e.lines[e.cursorY]))
	}
}

func makeNumberedLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = strings.Repeat("x", i%3)
	}
	return lines
}

// --- horizontales Scrollen ---

func TestDrawScrollsHorizontallyPastRightEdge(t *testing.T) {
	e, screen, gw := newSimEditor(t, strings.Repeat("x", 50))
	e.cursorX = 49 // Zeilenende, weit jenseits der Bildschirmbreite
	e.Draw()
	screen.Show()

	width, _ := screen.Size()
	textWidth := width - gw
	wantScrollX := 49 - textWidth + 1
	if e.scrollX != wantScrollX {
		t.Fatalf("scrollX = %d, want %d", e.scrollX, wantScrollX)
	}
	cx, cy, visible := screen.GetCursor()
	if !visible || cy != 1 || cx != width-1 {
		t.Fatalf("cursor = (%d,%d,%v), want (%d,1,true)", cx, cy, visible, width-1)
	}
	cells, w, _ := screen.GetContents()
	cell := func(x, y int) string { return string(cells[y*w+x].Runes) }
	if got := cell(gw, 1); got != "x" {
		t.Fatalf("leftmost visible cell = %q, want %q (scrolled view still shows the line's own chars)", got, "x")
	}
}

func TestDrawScrollsBackLeftWhenCursorMovesLeft(t *testing.T) {
	e, screen, gw := newSimEditor(t, strings.Repeat("x", 50))
	e.cursorX = 49
	e.Draw() // scrollX wird > 0
	if e.scrollX == 0 {
		t.Fatal("scrollX = 0 after moving the cursor to the end of a long line, want > 0")
	}

	e.cursorX = 0
	e.Draw()
	screen.Show()
	if e.scrollX != 0 {
		t.Fatalf("scrollX = %d after moving the cursor back to column 0, want 0", e.scrollX)
	}
	cx, _, visible := screen.GetCursor()
	if !visible || cx != gw {
		t.Fatalf("cursor x = %d (visible=%v), want %d", cx, visible, gw)
	}
}

func TestDrawLineSkipsClusterStraddlingLeftEdge(t *testing.T) {
	e, screen, gw := newSimEditor(t, "😀"+strings.Repeat("x", 5))
	e.scrollX = 1 // mitten im Emoji (Breite 2) — das Cluster darf nicht halb erscheinen
	e.drawLine(0, 1, gw, 40)
	screen.Show()

	cells, w, _ := screen.GetContents()
	cell := func(x, y int) string { return string(cells[y*w+x].Runes) }
	if got := cell(gw, 1); got == "😀" {
		t.Fatalf("cell(gw,1) = %q, want the emoji NOT to appear at all (straddles the left scroll edge)", got)
	}
	if got := cell(gw+1, 1); got != "x" {
		t.Fatalf("cell(gw+1,1) = %q, want %q (first full 'x' after the skipped emoji, screenCol 1 = cellCol 2 - scrollX 1)", got, "x")
	}
}

// --- Auto-Einrückung bei Enter ---

func TestEnterCopiesLeadingWhitespaceFromEndOfLine(t *testing.T) {
	e := newTestEditor()
	setLines(e, "    foo")
	e.cursorY, e.cursorX = 0, len(e.lines[0])
	e.HandleEvent(keyEvent(tcell.KeyEnter, 0))
	assertLines(t, e, "    foo", "    ")
	if e.cursorY != 1 || e.cursorX != 4 {
		t.Fatalf("cursor = (%d,%d), want (1,4)", e.cursorY, e.cursorX)
	}
}

func TestEnterNoIndentWhenLineUnindented(t *testing.T) {
	e := newTestEditor()
	setLines(e, "foo")
	e.cursorY, e.cursorX = 0, 3
	e.HandleEvent(keyEvent(tcell.KeyEnter, 0))
	assertLines(t, e, "foo", "")
	if e.cursorX != 0 {
		t.Fatalf("cursorX = %d, want 0", e.cursorX)
	}
}

func TestEnterAtIndentBoundarySplitsCleanly(t *testing.T) {
	e := newTestEditor()
	setLines(e, "    bar")
	e.cursorY, e.cursorX = 0, 4 // direkt nach der Einrückung, vor "bar"
	e.HandleEvent(keyEvent(tcell.KeyEnter, 0))
	assertLines(t, e, "    ", "    bar")
	if e.cursorY != 1 || e.cursorX != 4 {
		t.Fatalf("cursor = (%d,%d), want (1,4)", e.cursorY, e.cursorX)
	}
}

func TestEnterMidWordKeepsIndentOnlyFromLeftPart(t *testing.T) {
	e := newTestEditor()
	setLines(e, "    bar")
	e.cursorY, e.cursorX = 0, 6 // "    ba|r"
	e.HandleEvent(keyEvent(tcell.KeyEnter, 0))
	assertLines(t, e, "    ba", "    r")
	if e.cursorY != 1 || e.cursorX != 4 {
		t.Fatalf("cursor = (%d,%d), want (1,4)", e.cursorY, e.cursorX)
	}
}

// --- hadFinalNewline: Enter am Pufferende erzeugt eine echte Leerzeile ---

func TestEnterAtBufferEndSetsHadFinalNewlineSoTheBlankLineSurvivesSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	e := newTestEditor()
	e.filename = path
	setLines(e, "a", "b")
	e.hadFinalNewline = false // simuliert eine ohne abschließenden Zeilenumbruch geladene Datei
	e.cursorY, e.cursorX = 1, 1
	e.HandleEvent(keyEvent(tcell.KeyEnter, 0))
	assertLines(t, e, "a", "b", "")
	if !e.hadFinalNewline {
		t.Fatal("hadFinalNewline = false, want true after Enter created a trailing blank line")
	}

	if err := e.saveFile(); err != nil {
		t.Fatalf("saveFile() error = %v", err)
	}
	gotLines, _, _, err := loadFile(path)
	if err != nil {
		t.Fatalf("loadFile() error = %v", err)
	}
	assertLines(t, e, "a", "b", "") // unverändert im Speicher
	got := linesToStrings(gotLines)
	want := []string{"a", "b", ""}
	if len(got) != len(want) {
		t.Fatalf("reloaded lines = %#v, want %#v (trailing blank line must survive the round-trip)", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reloaded line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestEnterNotAtBufferEndLeavesHadFinalNewlineUnchanged(t *testing.T) {
	e := newTestEditor()
	setLines(e, "a", "b")
	e.hadFinalNewline = false
	e.cursorY, e.cursorX = 0, 1 // nicht die letzte Zeile
	e.HandleEvent(keyEvent(tcell.KeyEnter, 0))
	if e.hadFinalNewline {
		t.Fatal("hadFinalNewline = true, want unchanged false (Enter did not happen at the buffer end)")
	}
}

// --- Wortbewegung (Ctrl+Left/Right) ---

func TestCtrlRightJumpsToNextWordStart(t *testing.T) {
	e := newTestEditor()
	setLines(e, "foo bar  baz")
	e.cursorY, e.cursorX = 0, 0
	e.HandleEvent(keyEventMod(tcell.KeyRight, tcell.ModCtrl))
	if e.cursorX != 4 {
		t.Fatalf("cursorX = %d, want 4 (start of \"bar\")", e.cursorX)
	}
	e.HandleEvent(keyEventMod(tcell.KeyRight, tcell.ModCtrl))
	if e.cursorX != 9 {
		t.Fatalf("cursorX = %d, want 9 (start of \"baz\", skipping the double space)", e.cursorX)
	}
}

func TestCtrlLeftJumpsToPrevWordStart(t *testing.T) {
	e := newTestEditor()
	setLines(e, "foo bar  baz")
	e.cursorY, e.cursorX = 0, 12 // Zeilenende
	e.HandleEvent(keyEventMod(tcell.KeyLeft, tcell.ModCtrl))
	if e.cursorX != 9 {
		t.Fatalf("cursorX = %d, want 9 (start of \"baz\")", e.cursorX)
	}
	e.HandleEvent(keyEventMod(tcell.KeyLeft, tcell.ModCtrl))
	if e.cursorX != 4 {
		t.Fatalf("cursorX = %d, want 4 (start of \"bar\")", e.cursorX)
	}
	e.HandleEvent(keyEventMod(tcell.KeyLeft, tcell.ModCtrl))
	if e.cursorX != 0 {
		t.Fatalf("cursorX = %d, want 0 (start of \"foo\")", e.cursorX)
	}
}

func TestCtrlRightAtEndOfLineStaysAtEnd(t *testing.T) {
	e := newTestEditor()
	setLines(e, "foo")
	e.cursorY, e.cursorX = 0, 3
	e.HandleEvent(keyEventMod(tcell.KeyRight, tcell.ModCtrl))
	if e.cursorX != 3 {
		t.Fatalf("cursorX = %d, want 3 (unchanged at end of line)", e.cursorX)
	}
}

func TestCtrlShiftRightExtendsSelection(t *testing.T) {
	e := newTestEditor()
	setLines(e, "foo bar")
	e.cursorY, e.cursorX = 0, 0
	e.HandleEvent(keyEventMod(tcell.KeyRight, tcell.ModCtrl|tcell.ModShift))
	if !e.selActive {
		t.Fatal("selActive = false, want true after Ctrl+Shift+Right")
	}
	if e.cursorX != 4 {
		t.Fatalf("cursorX = %d, want 4", e.cursorX)
	}
	if e.selAnchorX != 0 || e.selAnchorY != 0 {
		t.Fatalf("selAnchor = (%d,%d), want (0,0)", e.selAnchorY, e.selAnchorX)
	}
}

// --- Gehe zu Zeile (Ctrl+L) ---

func TestGotoLineJumpsToValidLine(t *testing.T) {
	e := newTestEditor()
	setLines(e, "a", "b", "c", "d")
	e.cursorY, e.cursorX = 0, 0
	e.prompt = promptGoto
	e.promptInput = []rune("3")

	if exit := e.HandlePrompt(keyEvent(tcell.KeyEnter, 0)); exit {
		t.Fatal("HandlePrompt() = true, want false")
	}
	if e.cursorY != 2 {
		t.Fatalf("cursorY = %d, want 2 (Zeile 3, 0-basiert)", e.cursorY)
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone", e.prompt)
	}
}

func TestGotoLineOutOfRangeShowsStatusAndKeepsCursor(t *testing.T) {
	e := newTestEditor()
	setLines(e, "a", "b")
	e.cursorY, e.cursorX = 1, 0
	e.prompt = promptGoto
	e.promptInput = []rune("99")

	e.HandlePrompt(keyEvent(tcell.KeyEnter, 0))
	if e.cursorY != 1 {
		t.Fatalf("cursorY = %d, want unchanged 1", e.cursorY)
	}
	if e.statusMsg == "" {
		t.Fatal("statusMsg is empty, want an invalid-line-number message")
	}
	if e.prompt != promptNone {
		t.Fatalf("prompt = %v, want promptNone", e.prompt)
	}
}

func TestGotoLinePromptIgnoresNonDigitRunes(t *testing.T) {
	e := newTestEditor()
	setLines(e, "a", "b", "c")
	e.prompt = promptGoto
	e.HandlePrompt(keyEvent(tcell.KeyRune, '2'))
	e.HandlePrompt(keyEvent(tcell.KeyRune, 'x'))
	if string(e.promptInput) != "2" {
		t.Fatalf("promptInput = %q, want %q (non-digit rune ignored)", e.promptInput, "2")
	}
}

func TestGotoLineEscapeCancels(t *testing.T) {
	e := newTestEditor()
	setLines(e, "a", "b")
	e.prompt = promptGoto
	e.promptInput = []rune("2")
	e.HandlePrompt(keyEvent(tcell.KeyEscape, 0))
	if e.prompt != promptNone || len(e.promptInput) != 0 {
		t.Fatalf("prompt = %v, promptInput = %q, want promptNone and empty", e.prompt, e.promptInput)
	}
}

// --- buildHighlights: Token-Spannen statt Pro-Rune-Styles ---

func TestBuildHighlightsNoFilenameLeavesPlainStyle(t *testing.T) {
	e := newTestEditor()
	setLines(e, "anything")
	e.buildHighlights()
	if got := e.styleAt(0, 3); got != tcell.StyleDefault {
		t.Fatalf("styleAt = %v, want StyleDefault without a filename/lexer", got)
	}
}

func TestBuildHighlightsStringLiteralStyledGreen(t *testing.T) {
	e := newTestEditor()
	e.filename = "test.go"
	setLines(e, `s := "hello"`)
	e.buildHighlights()
	// s(0) ' '(1) :(2) =(3) ' '(4) "(5) h(6) e(7) l(8) l(9) o(10) "(11)
	style := e.styleAt(0, 6)
	fg, _, _ := style.Decompose()
	if fg != tcell.ColorGreen {
		t.Fatalf("style at string literal content = %v, want ColorGreen", fg)
	}
}

func TestBuildHighlightsCoalescesConsecutiveSameStyleRunsIntoOneSpan(t *testing.T) {
	e := newTestEditor()
	e.filename = "test.go"
	setLines(e, "// this is a long comment line")
	e.buildHighlights()
	if len(e.hlStyles[0]) != 1 {
		t.Fatalf("span count = %d, want 1 (the whole line is one comment token)", len(e.hlStyles[0]))
	}
}

func TestStyleAtOutOfRangeReturnsDefault(t *testing.T) {
	e := newTestEditor()
	e.filename = "test.go"
	setLines(e, "ab")
	e.buildHighlights()
	if got := e.styleAt(5, 0); got != tcell.StyleDefault {
		t.Fatalf("styleAt(out-of-range line) = %v, want StyleDefault", got)
	}
	if got := e.styleAt(0, 99); got != tcell.StyleDefault {
		t.Fatalf("styleAt(out-of-range rune index) = %v, want StyleDefault", got)
	}
}
