# ash-terminal — FluidUI terminal for ash (experimental)

A tabbed terminal for **ash** built on Wails v3.2.0's experimental
**FluidUI** toolkit (GPU-rendered, pure Go, no HTML/JS/web view).
New tabs run an interactive, non-login `$SHELL`, or `/bin/bash` if
`SHELL` is unset. Bash reads `~/.bashrc`, so existing ash integration
works as it does in any other interactive Bash session. Type `ash`
commands in the shell; the terminal does not start ash directly for
ordinary tabs. You can still set an explicit tab command in Settings.

## Set up ash

1. Install the ash CLI first. If your shell isn't already integrated,
   select **Settings → Set up ash shell integration**. A dedicated tab
   runs `ash install --shell <your-shell> --shell-integration` for
   Bash, Zsh, or Fish. It can update your shell startup files and ask
   the usual installer questions. Open a new shell tab after it finishes.
2. **Save ash settings** edits provider, endpoint, and model in
   `$XDG_CONFIG_HOME/ash/.ash_env` (default `~/.config/ash/.ash_env`)
   and syncs the Fish companion file. Use a new integrated tab to pick
   up the settings. Custom shell code in `.ash_env` must be edited
   manually rather than through the GUI.
3. Configure API keys separately. The GUI does not display or edit them.
   If you change provider or endpoint, check that the existing key is
   appropriate for the new service before opening another tab.

**Save terminal settings** saves the command override to
`$XDG_CONFIG_HOME/ash/ash-terminal.json` (default
`~/.config/ash/ash-terminal.json`). An absolute custom path can be selected
with `$ASH_TERMINAL_CONFIG`.
Old prototype provider/model/endpoint values are not migrated to ash's
real configuration.

## The pleasant surprise

FluidUI already ships a **native retained Terminal component**
(`fluidui.NewTerminal`) — this prototype does not hand-roll a VT parser.
From the v3.2.0 source, the component includes: ANSI parsing via
charmbracelet/x/ansi, scrollback, text selection, mouse reporting
(X10/VT200/button/any-event), bracketed paste, kitty keyboard protocol,
OSC 0/2 titles, OSC 8 hyperlinks, alternate screen, synchronized
output, cursor styles/blink, images, and themes. The app owns the PTYs
and the chrome (tab strip, settings) around it. PTY output is queued
from reader goroutines and drained into `Terminal.Write` on the UI
goroutine via `window.View.Update`, as the API requires.

Tabs: up to 8 slots, create (`+ New tab`), close (`× Close`, kills the
session), switch by clicking; tab titles follow OSC title changes.
Window resize recomputes cols/rows and resizes terminal + PTY
(SIGWINCH on Unix).

Known gaps in this prototype (not necessarily FluidUI):

- No keyboard shortcuts for tabs: I found no global shortcut/accelerator
  API in the public FluidUI surface, and the Terminal consumes keys.
  Buttons only, for now.
- Fixed 8 tab slots (pre-mounted, visibility-toggled) instead of
  dynamic tree rebuild — simpler and robust, but a real app wants
  unbounded tabs.
- Windows sessions are stubbed: ConPTY is not implemented
  (`session_windows.go`); the app builds/runs on Windows and opening a
  tab reports this clearly. The `session` interface is the seam.
- Link clicks surface in the status line; nothing is opened.

## Build & run

Requires Go (built here with Go 1.27.5; module pins wails v3.2.0 and
creack/pty v1.1.24).

### macOS (VxAir, Apple silicon)

```sh
xcode-select --install   # Xcode Command Line Tools, once
cd cmd/ash-terminal
go run .                 # cgo build, the supported macOS path
```

A Go-only build also cross-compiles:
`GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -tags purego .`
(verified to compile from Linux; not run on a Mac — see below).

### Linux

The cgo path needs GTK4 + WebKitGTK 6.0 development packages
(`gtk4`, `webkitgtk-6.0`, `libsoup-3.0` via pkg-config). The Go-only
backend avoids the C toolchain at build time:

```sh
CGO_ENABLED=0 go build -tags purego -o ash-terminal .
./ash-terminal
```

Note: even the purego build loads GTK4 at runtime
(`libgtk-4.so.1`) for the native window host, so a desktop Linux with
GTK4 installed is still required to run.

### Windows (development)

Per the v3.2 release notes, Windows needs nothing else — not even a C
compiler:

```powershell
go run .
```

The UI and settings work; terminal tabs report the ConPTY stub until
`session_windows.go` is implemented (e.g. with a ConPTY library
behind the existing `session` interface). Cross-compiling the Windows
binary from Linux/macOS works:
`GOOS=windows CGO_ENABLED=0 go build -tags purego .`

## Verified vs not verified (Dec 23, 2026)

Verified:

- `go vet -tags purego ./...` clean; `go test -tags purego ./...`
  passed for the original prototype.
- Full app cross-compiles for **linux/amd64, windows/amd64,
  darwin/arm64** with `CGO_ENABLED=0 -tags purego` (~48–51 MB
  binaries — FluidUI pulls in a lot).
- The Linux binary starts, logs Wails/asset-server/platform info, and
  fails cleanly with a precise error: the FluidUI native host cannot
  load GTK4 (`libgtk-4.so.1` missing on this headless VM).

Not verified:

- **The GUI has never been seen running.** The build VM was headless and
  lacks GTK4; the default cgo build also fails here at pkg-config
  (gtk4/webkitgtk-6.0 not installed). `wails3 shot` headless rendering
  was attempted but installing the wails3 CLI timed out twice on
  module downloads, so no screenshot exists. First run on VxAir is the
  real test: tab strip layout, terminal focus, typing into the shell,
  resize behavior, and whether `Into(&term)` mount timing behaves as
  the source suggests.
- macOS and Windows runtime behavior (compile-only evidence).

## API surprises vs the blog post

- The blog's hello-world (`window.Content`, Properties, BindText) is
  real, but a terminal app needs `window.Retained` with your own
  `View` (Update queue + Layout callback) — the retained path is where
  the power is, and it's barely mentioned in the post.
- A full Terminal component exists and is not in the release post at
  all. It changes the calculus for ash completely.
- `CGO_ENABLED=0` alone fails with a buildguard error; the Go-only
  backend needs `-tags purego` too.
- Terminal geometry is fixed at creation; the app must compute
  cols/rows from window size (`fluidui.TerminalCellWidth`, line height
  = ceil(fontSize×1.55)) and call `Resize` on both terminal and PTY.
- No global keyboard-shortcut API and no password input variant found
  in the public fluent surface.

## Maturity assessment for ash

FluidUI is labelled experimental and the API surface is enormous
(355 non-test files in pkg/fluidui) — churn risk is real, and pinning
v3.2.0 exactly is the right posture. But for a terminal specifically,
the hard parts you'd fear — VT parsing, scrollback, selection, mouse,
paste, IME-adjacent text input, monospace metrics (bundled Ioskeley
Mono) — are already built and, judging by the source, built seriously.
Accessibility infrastructure is extensive (roles, announcements, a
tabs accessibility test suite), though a terminal grid's screen-reader
story is unproven here.

Cross-platform: macOS/Linux run via cgo or the purego backend
(GTK4 still needed at runtime on Linux); Windows develops with no C
compiler but needs ConPTY work for sessions. Binary size ~50 MB is
the cost of admission.

Recommendation: **worth pursuing** as ash's desktop front end, gated on
one thing — run it on VxAir and type in it. If focus, latency, and
resize feel right, the remaining work (ConPTY, shortcuts, dynamic tabs)
is ordinary engineering, not research.

## Placement in this repo

`cmd/ash-terminal` is a **nested Go module**
(`github.com/Jonconradt/ash/cmd/ash-terminal`) so Wails/FluidUI's large
dependency tree stays out of the ash CLI's `go.mod`/`go.sum`. The terminal
uses the local checkout's shared ash environment and workspace packages.
Release builds are defined in
`.github/workflows/ash-terminal-release.yml`, which builds the
purego variant (`CGO_ENABLED=0 -tags purego`) for macOS arm64/amd64,
Linux amd64/arm64, and Windows amd64/arm64 and attaches the binaries
to the GitHub release for `v*` tags. Runtime notes: Linux needs GTK4
installed; Windows tabs await the ConPTY implementation.
