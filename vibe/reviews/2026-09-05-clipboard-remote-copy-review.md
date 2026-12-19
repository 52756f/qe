# qe — Scoped Review: Clipboard copy, remote → local, across tabs

> On-demand review (`review: clipboard copy from remote to local between tabs`), not a
> phase gate. Saved outside the `phase-[N]-review.md` naming convention since this
> project has no phase structure — see `CLAUDE.md` § No phase gates.

**Date:** 2026-09-05
**Scope:** `e.writeClipboard()` / `e.readClipboard()` (`main.go:309-380`), their call
sites (Ctrl+C/Ctrl+V `main.go:757-799`, middle-click paste `main.go:502-510`), the
`glippy` dependency's actual clipboard fallback behavior, and the accuracy of
`CLAUDE.md`'s Clipboard section against both.

---

## Headline correction to the 2026-09-05 baseline review (D-002)

The vibe-init baseline review logged D-002: "CLAUDE.md describes an OSC 52 fallback...
neither `OSC`, `/dev/tty`, nor `QE_CLIPBOARD_SOCKET` appears anywhere in `main.go`."
That grep was correct but the conclusion was **incomplete** — it only checked
`main.go`'s own source text, not what its dependency does at runtime.

**Corrected finding:** OSC 52 support *does* exist and *is* reachable in the current
code — it lives inside the `glippy` dependency (`v1.2.0`, pinned in `go.sum`), not in
`main.go` directly. Read `$GOMODCACHE/github.com/f1bonacc1/glippy@v1.2.0/glippy_osc52.go`
and `glippy_linux.go`:

```go
// glippy_linux.go — set()
func set(text string) (string, error) {
    if isWayland() {
        if err := setWayland(text); err != nil {
            return MethodOSC52, setOSC52(text)
        }
        return MethodNative, nil
    }
    if X == nil {                       // <-- true on a headless SSH session: no
        return MethodOSC52, setOSC52(text)   //     X11 connection could be made
    }
    ... // native X11 CLIPBOARD/PRIMARY selection ownership
}
```
```go
// glippy_osc52.go — setOSC52()
func setOSC52(text string) error {
    ...
    seq := buildOSC52Sequence(text, os.Getenv("TMUX") != "")
    w, err := osc52Writer()             // opens /dev/tty
    ...
    w.Write([]byte(seq))                // \x1b]52;c;<base64>\x07 (or tmux DCS-wrapped)
}
```

**Verified empirically** (this sandbox has no controlling TTY and no real display
server reachable, which turned out to be a usable stand-in for "no X11/Wayland"):

```
$ env -u DISPLAY -u WAYLAND_DISPLAY -u XDG_SESSION_TYPE go run . "test-payload"
method="osc52" err=OSC 52: open TTY: open /dev/tty: no such device or address
```
The `open /dev/tty: no such device or address` error is specific to this sandbox
having no controlling terminal at all (a bash tool call, not an interactive session).
In a real SSH session running `qe` interactively — which always has a controlling
tty, since `qe` is a TUI that requires one to run at all — `/dev/tty` resolves to the
actual allocated pty, and the escape sequence is written to it, travels back over the
SSH channel to the user's **local terminal emulator**. If that emulator honors OSC 52
(iTerm2, kitty, WezTerm, foot, Windows Terminal, xterm with OSC 52 permitted, etc.), it
writes the payload to the **real local OS clipboard** — which is then available in
**any local tab or window**, satisfying the "between tabs" part of this review's scope.

**Conclusion:** for a typical plain-SSH session with no X11 forwarding, `Ctrl+C` in
`qe` on the remote host has a working, automatic path to the local clipboard via
`glippy`'s OSC 52 fallback. This is a real strength of the current dependency choice
that the baseline review did not credit. **D-002 in `vibe/DECISIONS.md` is corrected
below (D-005).**

---

## Findings

### 🔶 P1 — Large copies over SSH fail completely and silently (OSC 52's 74KB cap)

```
File: main.go:309-338 (writeClipboard), confirmed via glippy_osc52.go:osc52MaxBytes
Issue: glippy's OSC 52 fallback caps the plaintext payload at 74,994 bytes ("tmux and
       screen historically cap OSC 52 around 74 KB after base64"). Above that,
       setOSC52 returns an error *before* attempting to write anything. writeClipboard
       then falls through to its own wl-copy/xclip/xsel chain (main.go:326-337) — all
       three of which also require a running Wayland/X11 session, so on a genuinely
       headless remote host they fail too. The function then returns with no
       indication to the user that nothing was copied.
Repro: On a plain SSH session to a headless host, open a file larger than ~75KB,
       press Ctrl+A (selects the whole buffer, main.go:460-465) then Ctrl+C. Verified
       empirically against glippy v1.2.0 directly:
           $ payload_bytes=80001 method="osc52" err=OSC 52 payload too large: 80001 bytes (max 74994)
       Nothing reaches the local clipboard, and qe gives no feedback that the copy
       failed — the user has no way to know their 75KB+ selection didn't copy.
Impact: This directly intersects with the already-shipped select-all feature — the
       most likely way a user exceeds 75KB in one copy is exactly "Ctrl+A on a
       reasonably large source file," which is a completely ordinary editing action.
Fix: Check glippy.SetWithMethod's error (see next finding) and surface a status-bar
     message when the copy didn't reach any real clipboard, so at minimum the user
     knows to fall back to manual selection/scp for large content. A full fix (chunked
     OSC 52 across multiple sequences) is not standardized and not recommended.
```

### 🔶 P2 — `glippy.SetWithMethod`'s method/error info is discarded

```
File: main.go:322 — if err := glippy.Set(text); err == nil { return }
Issue: main.go calls the plain glippy.Set(text) wrapper, discarding the richer
       glippy.SetWithMethod(text) result, which reports whether MethodNative or
       MethodOSC52 was used. glippy's own doc comment on MethodOSC52 states: "OSC 52
       is fire-and-forget: success means the sequence was written to the terminal,
       not that the terminal honored it. Many terminal emulators disable OSC 52
       writes by default." A nil error from setOSC52 is therefore not proof the local
       clipboard was actually updated — and qe has no way to tell the user which kind
       of "success" occurred.
Impact: A user whose terminal doesn't honor OSC 52 (or whose tmux config lacks
        `allow-passthrough on`, needed for OSC 52 to escape tmux — see next finding)
        gets no signal that their copy silently didn't reach the local clipboard. This
        compounds the same silent-failure pattern already logged as a P2 in the
        baseline review for saveFile() (vibe/reviews/backlog.md).
Fix: Switch to glippy.SetWithMethod(text) and use the method value to inform the
     status bar message on copy, e.g. " Copied (osc52 — check local terminal
     supports it) " vs " Copied ". Even without changing UI text, capturing method
     lets a future error-reporting fix (see previous finding) distinguish "definitely
     copied" from "sent via OSC52, unconfirmed."
```

### 🔵 P3 — tmux passthrough is a silent prerequisite for the "between tabs" scenario

```
File: N/A — glippy_osc52.go:buildOSC52Sequence wraps in tmux DCS passthrough when
      $TMUX is set, but this only reaches the outer terminal if the user's tmux
      config has `set -g allow-passthrough on` (tmux ≥3.3, off by default in some
      distros' configs).
Issue: If a user runs qe inside tmux over SSH without allow-passthrough enabled,
       tmux silently swallows the escape sequence and nothing reaches the local
       clipboard — same failure mode as the P1 above, but caused by tmux config
       rather than payload size.
Impact: Not fixable from qe's code — this is inherent to how OSC 52 passthrough
        works. Worth documenting so a user debugging "copy doesn't work in tmux"
        isn't left guessing.
Fix: Add a line to README.md's Clipboard-equivalent section (or CLAUDE.md) noting
     that tmux users need `set -g allow-passthrough on` for remote copy to reach the
     local clipboard.
```

### 🔶 P1 (needs a human decision, not a code defect) — `QE_CLIPBOARD_SOCKET` (Perl/VTE integration) is missing from the current working tree relative to the last commit

```
Files: git-committed main.go (HEAD 35712c3) has a working Unix-socket-based clipboard
       bridge:
           if socketPath := os.Getenv("QE_CLIPBOARD_SOCKET"); socketPath != "" { ... }
       (added in commit 595e161 "feat: use Unix socket for clipboard when
       QE_CLIPBOARD_SOCKET is set", present in every commit since). The *uncommitted*
       working-tree main.go this whole review session has been analyzing has REMOVED
       this code entirely — along with the "net" import — replacing it with the
       glippy dependency.
Issue: This is not a bug in new code; it's an apparent regression in an in-progress,
       uncommitted local refactor (git status at session start showed main.go, CLAUDE.md,
       README.md, go.mod, go.sum all modified-but-uncommitted). If the
       QE_CLIPBOARD_SOCKET mechanism is still used for a real Perl/VTE embedding
       integration, dropping it silently would break that integration the next time
       these changes are committed.
Impact: Unknown without confirmation — could be an intentional replacement (glippy's
        OSC52 fallback may make the custom socket bridge unnecessary for the SSH case
        this review was asked about) or an accidental loss of a still-needed feature
        for a different embedding scenario the socket was built for.
Fix: This needs a decision from you, not a code fix from me: is QE_CLIPBOARD_SOCKET
     still needed for the Perl/VTE embedding case, or is glippy's OSC52 fallback a
     sufficient replacement for every case it covered? I did not restore or remove
     anything here — flagging only.
```

### Informational — paste (Ctrl+V) is not symmetric with copy over SSH

```
File: main.go:341-380 (readClipboard)
Not a defect, but worth stating explicitly since this review is about the
remote/local boundary: glippy.Get() (glippy_linux.go:get()) has no OSC 52 read-back
path — if X == nil it just returns an error. main.go's own fallback (wl-paste,
xclip -o, xsel -o) also needs a display. So on a plain SSH session, Ctrl+V cannot
retrieve the local machine's clipboard content at all; it silently falls back to
qe's own in-process clipboard (whatever was last copied inside qe itself). This
asymmetry (copy works via OSC52, paste doesn't) is not a qe-specific gap — essentially
every terminal disables OSC 52 *read* by default for security (a remote program
could otherwise silently exfiltrate your local clipboard). Documenting this
expectation (in the same README/CLAUDE.md spot as the tmux note above) would save a
future "why does paste not work the same way copy does" investigation.
```

---

## What's already good here (acknowledged)

- The clipboard subsystem is well isolated in two methods (`main.go:309-380`) rather
  than scattered through key handling — a strength already noted in the baseline
  review, reconfirmed here.
- Choosing `glippy` over a hand-rolled OSC52 implementation was a reasonable call —
  it already implements the tmux DCS-passthrough wrapping correctly, which a
  hand-rolled version (as qe had before commit `6e371ea` removed it) would have had to
  reimplement.
- No security issue: OSC 52 payload goes through base64 encoding of controlled text,
  written to `/dev/tty`, not shell-interpolated — no injection vector.

---

## Findings summary

| ID | Severity | Summary | File:Line |
|----|----------|---------|-----------|
| RFX-CB-001 | P1 | Copies over ~75KB silently fail to reach the local clipboard over SSH | main.go:309-338 |
| RFX-CB-002 | P1 (needs human decision) | QE_CLIPBOARD_SOCKET dropped in uncommitted working tree vs. last commit — confirm intentional | main.go (uncommitted diff vs. HEAD 35712c3) |
| RFX-CB-003 | P2 | glippy's method/error info discarded — no way to tell OSC52 "sent" from truly confirmed copy | main.go:322 |
| RFX-CB-004 | P3 | tmux passthrough prerequisite undocumented | N/A (docs gap) |

No P0s. Quality score not recomputed for this scoped review (baseline score in
`vibe/reviews/phase-1-review.md` stands; this file supplements it for the clipboard
subsystem specifically).

---

## Gate decision

Not a phase gate (no phase structure). No P0s found. RFX-CB-002 specifically requires
your input before any fix is made — I have not touched `main.go`'s clipboard code as
part of this review.
