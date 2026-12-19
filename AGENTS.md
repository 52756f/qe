# AGENTS.md

Guidance for agentic coding agents working in this repository.

## Build / Run / Test

```bash
go run main.go          # run the editor directly
go build                # compile to ./qe binary
go build -o qe .        # explicit output name
go build -buildvcs=false -o qe .  # build without VCS info
```

### Testing

```bash
go test ./...                       # run all tests
go test -run TestName               # run a single test by name
go test -run TestName -v            # verbose output for a single test
go test -count=1 -run TestName ./... # disable test caching
```

Currently there are no tests in this project.

### Linting / Vet

```bash
go vet .                            # standard Go vet
go vet -v .                         # verbose vet output
```

No `golangci-lint` or `.golangci.yml` configuration exists. When adding one, run `golangci-lint run ./...`.

### Running the Editor

```bash
./qe [file]                         # launch editor, optionally opening a file
./qe -v                             # print version
```

Quit the running editor with `Ctrl+X`.

## Architecture

`qe` is a minimal terminal text editor — a single `main.go` file (package `main`), no sub-packages. The module path is `github.com/52756f/qe`.

### `Editor` struct — all mutable state lives here

- `screen tcell.Screen` — the tcell terminal handle
- `lines [][]rune` — the text buffer, one `[]rune` per line (always non-empty, at minimum `[][]rune{{}}`)
- `cursorX`, `cursorY` — cursor position in buffer coordinates
- `scrollY int` — first visible line index (vertical scrolling)
- `dirty bool` — unsaved changes flag
- `hadFinalNewline bool` — whether the file ended with a trailing newline (preserved on save)
- `undoStack []undoState` — undo history (max `maxUndoStates` states)
- `hlStyles [][]tcell.Style` — cached syntax-highlighting styles per character
- `hlDirty bool` — set when highlighting needs recalculation
- `clipboard [][]rune` — copied/yanked lines
- `selActive`, `selAnchorX`, `selAnchorY` — text selection state
- `searchTerm string` — last search term
- `prompt promptKind`, `promptInput []rune` — active prompt and user input
- `lastWasRune bool` — groups consecutive rune inserts for undo

### Event loop (`main`)

1. Initializes a `tcell.Screen` with mouse support
2. Optionally loads a file from `os.Args[1]`
3. Loops: `Draw` → `screen.Show` → `PollEvent` → dispatch
   - `EventKey` → `HandlePrompt` (if a prompt is active) or `HandleEvent`
   - `EventMouse` → mouse selection / cursor reposition
   - `EventResize` → `screen.Sync`

### Key subsystems

- **`HandleEvent`** — mutates `lines` and cursor in response to keypresses: Enter (line-split), Backspace/Delete (char delete + line-merge), arrows, Home/End, PgUp/PgDn, Tab, clipboard copy/paste, line delete (F8)
- **`HandlePrompt`** — modal prompts: save-exit confirmation, filename input, search input, save-as input
- **`Draw`** — clears screen, draws top/bottom status bars, gutter with line numbers, text content with syntax highlighting and selection highlights, then positions the cursor
- **`buildHighlights`** — tokenizes the entire buffer via [chroma](https://github.com/alecthomas/chroma) and produces per-character tcell styles
- **`undoState` / `pushUndo` / `applyUndo`** — snapshot-based undo, up to 1000 states. Consecutive rune inserts share a single undo step

### Supporting types

- `promptKind` — iota enum: `promptNone`, `promptSaveExit`, `promptSearch`, `promptSaveAs`
- `undoState` — snapshot of `lines`, `cursorX`, `cursorY`

### External clipboard

The `writeClipboard` method writes the internal clipboard to the system:
1. If `QE_CLIPBOARD_SOCKET` env var is set, writes via Unix domain socket (gtk3x terminal integration)
2. Falls back to `wl-copy` (Wayland), `xclip` or `xsel` (X11)

## Code Style

### Imports

Standard library imports first, then third-party imports, separated by a blank line:

```go
import (
    "fmt"
    "os"
    "strings"

    "github.com/gdamore/tcell/v2"
)
```

### Formatting

Run `go fmt` or the project's configured formatter before committing. No special formatting configuration (no `gofumpt`, no `format` tool config).

### Types

- Use `[][]rune` for text buffers, not `[]string` — enables efficient per-rune operations and Unicode correctness
- Use typed constants with `iota` for enums — see `promptKind`
- Group related constants in a `const` block — see `tabWidth` and `version`
- All methods use pointer receivers (`func (e *Editor)`)
- Public API surfaces are minimal — most identifiers are unexported since everything is in `package main`
- Constructor-like initialization uses struct literals in `main()`, not `NewFoo()` functions

### Naming

- Variables and fields: camelCase (`scrollY`, `hlDirty`, `selActive`)
- Constants: camelCase (`tabWidth`, `promptNone`, `statusBars`)
- Functions/methods: camelCase or PascalCase for exported (`HandleEvent`, `saveFile`, `loadFile`)
- Short, descriptive field names are acceptable (`e *Editor`, `gw int` for gutter width)
- Comments are written in **German**

### Error Handling

- Explicit error checks with `if err != nil` — no `Must` or panicking helpers
- Fatal initialization errors use `fmt.Fprintf(os.Stderr, ...)` followed by `os.Exit(1)`
- Non-fatal errors (e.g., `saveFile` failure) are returned as `error` or silently handled (e.g., `buildHighlights` returns early on tokenize error)
- I/O errors (`os.ReadFile`, `os.WriteFile`) are always checked

### Mutability / Side Effects

- Methods on `*Editor` are expected to mutate the struct directly — no functional-style immutability
- Mark `e.dirty = true` and `e.hlDirty = true` whenever the text buffer changes
- Call `e.pushUndo()` before any destructive text mutation
- `e.lastWasRune` tracks whether consecutive rune inputs should share one undo snapshot

### Screen Coordinates vs Buffer Coordinates

- `cursorX`/`cursorY` are always buffer coordinates (within `lines`)
- `scrollY` is the offset for rendering — `Draw` converts buffer coordinates to screen coordinates using `cursorY - scrollY + 1`
- The gutter width is `len(fmt.Sprintf("%d", lineCount)) + 1`

## Dependencies

- `github.com/gdamore/tcell/v2` — cross-platform terminal I/O
- `github.com/alecthomas/chroma/v2` — syntax highlighting lexer/tokenizer

## Notes

- Only edit files in `/home/franz/golang/qe`. The user accesses this repo from both this working directory and a second machine (VPS).
- The README documents the full feature set and key bindings — keep it in sync when changing keyboard shortcuts.