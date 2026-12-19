# qe

A minimal terminal text editor written in Go.

```bash
go install github.com/52756f/qe@latest
```

Or clone and build manually (e.g. on a VPS):

```bash
git clone https://github.com/52756f/qe
cd qe
make install          # builds ./qe and installs it to /usr/local/bin
```

The build number is stored locally in `.buildnum` and shown as
`qe 0.4.0 (build N)` in `./qe -v` and the top status bar. Building with plain
`go build` still works but does not increment the counter.
Use `make install PREFIX=$HOME/.local` for a user-local installation.

## Features

- Character insertion and deletion (Backspace with line-merge)
- Enter to split lines
- Arrow key navigation
- **Ctrl+A** — select all with visual highlight
- Selection-aware editing: copy (Ctrl+C), delete, type-to-replace
- Mouse selection is copied automatically on release; right-click copies it again
- Syntax highlighting via [chroma](https://github.com/alecthomas/chroma)
- Search with **Ctrl+F**, find next with **Ctrl+G**
- Save with **Ctrl+S**, save as with **Ctrl+W**, quit with **Ctrl+X**
- Line copy/paste (Ctrl+C / Ctrl+V), line delete (F8)
- Undo with **Ctrl+Z**
- Horizontal scrolling for lines longer than the terminal — follows the cursor, same as vertical scrolling
- Auto-indent: Enter carries over the leading whitespace of the current line
- Word movement with **Ctrl+Left / Ctrl+Right** (Shift to extend the selection)
- Go to line with **Ctrl+L**
- Save As asks for confirmation before overwriting an existing, different file
- Saving warns if the file changed on disk since it was opened (another editor, `git checkout`, …) before silently overwriting it
- Tab on an active selection indents every touched line instead of deleting the selection
- Pressing Enter at the very end of the buffer and saving correctly preserves the new trailing blank line on reload
- A non-atomic save (read-only directory) shows a status message instead of saving silently
- Pasting from the system clipboard (Ctrl+V, middle-click) no longer freezes the editor while reading it — the read runs in the background
- Page Up/Down, Home/End
- Cross-platform terminal I/O via [tcell](https://github.com/gdamore/tcell)

## Key Bindings

| Key | Action |
|-----|--------|
| Ctrl+A | Select all |
| Ctrl+S | Save |
| Ctrl+W | Save as |
| Ctrl+X | Quit |
| Ctrl+Z | Undo |
| Ctrl+Y | Redo |
| Ctrl+F | Search |
| Ctrl+G | Find next |
| Ctrl+L | Go to line |
| Ctrl+C | Copy line (or selection) |
| Ctrl+V | Paste |
| Ctrl+Left / Ctrl+Right | Move cursor by word |
| Mouse drag | Select text (copied automatically on release) |
| Right-click | Copy selection (or current line) |
| Middle-click | Paste |
| Mouse wheel | Scroll the view (cursor follows only if it would leave the screen) |
| F8 | Delete line (or selection) |
| Backspace / Delete | Delete character (or selection) |
| Arrow keys | Move cursor |
| Home / End | Start / end of line |
| Page Up / Down | Scroll by page |

## Clipboard over SSH

Copying (`Ctrl+C`) on a remote host without a display reaches your **local** system
clipboard automatically via an OSC 52 escape sequence — no extra setup needed in most
terminal emulators (iTerm2, kitty, WezTerm, foot, Windows Terminal, etc.). Two things
to know:

- Over SSH, qe prefers OSC 52 automatically. Force a path with
  `QE_CLIPBOARD_MODE=osc52` or `QE_CLIPBOARD_MODE=native`.
- qe captures mouse events, so your terminal's own “Copy” menu usually sees an empty
  selection. Mouse selections are copied by qe on release and on right-click instead.

- **tmux users:** OSC 52 only escapes tmux to your local terminal if your config has
  `set -g allow-passthrough on` (tmux ≥3.3).
- Selections larger than ~75KB can't be sent this way and won't reach the local
  clipboard — this is a limit of OSC 52 itself, not something qe can work around.
- Pasting (`Ctrl+V`) does **not** work symmetrically — reading the local clipboard
  from a remote session isn't supported by OSC 52 (virtually no terminal allows it,
  for security reasons), so paste falls back to whatever was last copied *within* qe.

If mouse capture interferes with your terminal's own selection or context menu, start
qe with `QE_DISABLE_MOUSE=1`. Normal terminal selection and copy shortcuts then work;
qe's own mouse selection/paste is disabled. In most terminals, holding **Shift** while
dragging also bypasses mouse reporting and selects text locally.

## Usage

```bash
make build            # build binary + increment build number
make install          # build and install to /usr/local/bin
make run              # build and launch the editor
go run main.go        # run directly (no build number)
./qe [file]           # launch editor, optionally opening a file
```

## Requirements

- Go 1.25.5+

## Dependencies

- [`github.com/gdamore/tcell/v2`](https://github.com/gdamore/tcell)
- [`github.com/alecthomas/chroma/v2`](https://github.com/alecthomas/chroma)
