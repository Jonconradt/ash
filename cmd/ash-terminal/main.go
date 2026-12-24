// ash-terminal: a FluidUI terminal with interactive shell tabs,
// plus a settings panel for ash configuration. Prototype — see README.md.
//
// Architecture: FluidUI ships a native retained Terminal component
// (fluidui.NewTerminal) with its own ANSI parser, scrollback, selection,
// mouse reporting, bracketed paste and kitty-keyboard support. This app
// owns the PTYs and the tab/settings chrome around it. PTY output is
// queued from reader goroutines and drained into Terminal.Write on the
// UI goroutine via View.Update, as Terminal.Write requires.
package main

import (
	"fmt"
	"log"
	"math"
	"runtime"
	"strings"
	"sync"

	"github.com/Jonconradt/ash/internal/ashenv"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"
)

const maxTabs = 8

type tab struct {
	term          *fluidui.Terminal
	sess          session
	title         *fluidui.Property[string]
	visible       *fluidui.Property[bool]
	buttonVisible *fluidui.Property[bool]
	open          bool
}

type app struct {
	cfg          Config
	tabs         [maxTabs]*tab
	active       int
	cols, rows   int
	showSettings *fluidui.Property[bool]
	status       *fluidui.Property[string]
	clipboard    *application.ClipboardManager

	mu    sync.Mutex
	queue []queuedChunk

	provider           *fluidui.Property[string]
	endpoint           *fluidui.Property[string]
	model              *fluidui.Property[string]
	ashSettingsEnabled *fluidui.Property[bool]
	command            *fluidui.Property[string]
}

type queuedChunk struct {
	tab  int
	data []byte
}

func main() {
	a := newApp()
	wailsApp := application.New(application.Options{
		Name: "ash-terminal",
		Mac:  application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	a.clipboard = wailsApp.Clipboard
	addClipboardMenu(wailsApp, a)
	wailsApp.Window.NewFluidUIWindow(application.FluidUIWindowOptions{
		Title:   "ash",
		Width:   960,
		Height:  600,
		Content: window.Retained(a.newView),
	})
	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

func addClipboardMenu(wailsApp *application.App, a *app) {
	menu := wailsApp.NewMenu()
	if runtime.GOOS == "darwin" {
		menu.AddRole(application.AppMenu)
	}
	edit := menu.AddSubmenu("Edit")
	copyAccelerator, pasteAccelerator := "Cmd+c", "Cmd+v"
	if runtime.GOOS != "darwin" {
		copyAccelerator = "Ctrl+Shift+c"
		pasteAccelerator = "Ctrl+Shift+v"
	}
	edit.Add("Copy").
		SetAccelerator(copyAccelerator).
		OnClick(func(_ *application.Context) { a.copySelection() })
	edit.Add("Paste").
		SetAccelerator(pasteAccelerator).
		OnClick(func(_ *application.Context) { a.pasteClipboard() })
	wailsApp.Menu.Set(menu)
}

func (a *app) activeTerminal() *fluidui.Terminal {
	if a.active < 0 || a.active >= len(a.tabs) {
		return nil
	}
	t := a.tabs[a.active]
	if t == nil || !t.open {
		return nil
	}
	return t.term
}

func (a *app) copySelection() {
	if term := a.activeTerminal(); term != nil && term.CopySelection() {
		a.status.Set("Copied terminal selection")
		return
	}
	// On macOS Cmd+C should interrupt the foreground process when there is no
	// selected text, matching a normal terminal shell.
	if runtime.GOOS == "darwin" {
		if sess := a.tabs[a.active].sess; sess != nil {
			_, _ = sess.Write([]byte{3})
		}
	}
}

func (a *app) pasteClipboard() {
	if a.clipboard == nil {
		a.status.Set("System clipboard is unavailable")
		return
	}
	text, ok := a.clipboard.Text()
	if !ok {
		a.status.Set("Could not read the system clipboard")
		return
	}
	if term := a.activeTerminal(); term != nil {
		if err := term.SendPaste(text); err != nil {
			a.status.Set("Could not paste into the terminal: " + err.Error())
		}
	}
}

func newApp() *app {
	cfg, err := loadConfig()
	a := &app{
		cfg:                cfg,
		cols:               110,
		rows:               32,
		showSettings:       fluidui.NewProperty(false),
		status:             fluidui.NewProperty(""),
		provider:           fluidui.NewProperty(""),
		endpoint:           fluidui.NewProperty(""),
		model:              fluidui.NewProperty(""),
		ashSettingsEnabled: fluidui.NewProperty(false),
		command:            fluidui.NewProperty(cfg.Command),
	}
	if err != nil {
		a.status.Set("Could not read terminal settings: " + err.Error())
	}
	for i := range a.tabs {
		a.tabs[i] = &tab{
			title:         fluidui.NewProperty(""),
			visible:       fluidui.NewProperty(false),
			buttonVisible: fluidui.NewProperty(false),
		}
	}
	return a
}

// newView runs on the render thread as the window opens.
func (a *app) newView() (*window.View, error) {
	ui := fluidui.NewUI()
	if err := ui.AddTree(a.content()); err != nil {
		return nil, err
	}
	a.openTab(0, commandFor(a.cfg))
	return &window.View{
		UI:     ui,
		Update: a.drainQueue,
		Layout: a.layout,
	}, nil
}

// drainQueue runs on the UI goroutine; PTY readers only enqueue.
func (a *app) drainQueue() bool {
	a.mu.Lock()
	chunks := a.queue
	a.queue = nil
	a.mu.Unlock()
	for _, c := range chunks {
		if t := a.tabs[c.tab]; t.open && t.term != nil {
			_, _ = t.term.Write(c.data)
		}
	}
	return len(chunks) > 0
}

// layout converts window size to terminal geometry and resizes every
// terminal + PTY (SIGWINCH on Unix). Chrome: tab strip + status ≈ 84px.
func (a *app) layout(width, height int) error {
	cellW := fluidui.TerminalCellWidth(a.cfg.FontSize)
	lineH := math.Ceil(a.cfg.FontSize * 1.55)
	cols := int((float64(width) - 32) / cellW)
	rows := int((float64(height) - 100) / lineH)
	if cols < 20 {
		cols = 20
	}
	if rows < 5 {
		rows = 5
	}
	if cols == a.cols && rows == a.rows {
		return nil
	}
	a.cols, a.rows = cols, rows
	for _, t := range a.tabs {
		if t.term != nil {
			_ = t.term.Resize(cols, rows)
		}
		if t.sess != nil {
			_ = t.sess.Resize(cols, rows)
		}
	}
	return nil
}

func (a *app) openTab(i int, command tabCommand) {
	t := a.tabs[i]
	if !t.open {
		t.open = true
		t.buttonVisible.Set(true)
		idx := i
		sess, err := startSession(command, a.cols, a.rows, func(chunk []byte) {
			a.mu.Lock()
			a.queue = append(a.queue, queuedChunk{tab: idx, data: chunk})
			a.mu.Unlock()
		})
		t.sess = sess
		t.title.Set(fmt.Sprintf("%d · %s", i+1, shortTitle(command.label)))
		if err != nil {
			a.enqueueText(i, "\r\n  Could not start "+command.label+": "+err.Error()+"\r\n")
		}
	}
	a.activate(i)
}

func (a *app) enqueueText(tab int, s string) {
	a.mu.Lock()
	a.queue = append(a.queue, queuedChunk{tab: tab, data: []byte(s)})
	a.mu.Unlock()
}

func shortTitle(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 24 {
		s = s[:23] + "…"
	}
	if s == "" {
		return "shell"
	}
	return s
}

func (a *app) activate(i int) {
	a.active = i
	a.showSettings.Set(false)
	for j, t := range a.tabs {
		t.visible.Set(j == i && t.open)
	}
}

func (a *app) newTab(command tabCommand) {
	for i, t := range a.tabs {
		if !t.open {
			a.openTab(i, command)
			return
		}
	}
	a.status.Set(fmt.Sprintf("Prototype limit: %d tabs", maxTabs))
}

func (a *app) closeTab(i int) {
	t := a.tabs[i]
	if !t.open {
		return
	}
	if t.sess != nil {
		_ = t.sess.Close()
		t.sess = nil
	}
	t.open = false
	t.visible.Set(false)
	t.buttonVisible.Set(false)
	t.title.Set("")
	if a.active == i {
		for j, o := range a.tabs {
			if o.open {
				a.activate(j)
				return
			}
		}
		a.openTab(0, commandFor(a.cfg))
	}
}

func (a *app) toggleSettings() {
	show := !a.showSettings.Get()
	if show {
		a.loadAshSettings()
	}
	a.showSettings.Set(show)
	for j, t := range a.tabs {
		t.visible.Set(!show && j == a.active && t.open)
	}
}

func (a *app) loadAshSettings() {
	root, err := ashSettingsRoot()
	var cfg ashenv.AISettings
	if err == nil {
		cfg, err = ashenv.LoadAI(root)
	}
	a.ashSettingsEnabled.Set(err == nil)
	if err != nil {
		a.status.Set("Could not read ash settings: " + err.Error())
	}
	provider := strings.ToLower(cfg.Provider)
	switch provider {
	case "":
		provider = "auto"
	case "gemini":
		provider = "google"
	}
	a.provider.Set(provider)
	a.endpoint.Set(cfg.Endpoint)
	a.model.Set(cfg.Model)
}

func (a *app) saveAshSettings() {
	root, err := ashSettingsRoot()
	if err == nil {
		provider := a.provider.Get()
		if provider == "auto" {
			provider = ""
		}
		err = ashenv.SaveAI(root, ashenv.AISettings{
			Provider: provider,
			Endpoint: a.endpoint.Get(),
			Model:    a.model.Get(),
		})
	}
	if err != nil {
		a.status.Set("Could not save ash settings: " + err.Error())
		return
	}
	a.status.Set("Ash settings saved. Open a new shell tab to use them.")
}

func (a *app) saveTerminalSettings() {
	cfg := a.cfg
	cfg.Command = a.command.Get()
	if err := saveConfig(cfg); err != nil {
		a.status.Set("Could not save terminal settings: " + err.Error())
		return
	}
	a.cfg = cfg
	a.status.Set("Terminal settings saved for new tabs.")
}

func (a *app) setupIntegration() {
	command, err := integrationCommand()
	if err != nil {
		a.status.Set("Could not open ash setup: " + err.Error())
		return
	}
	a.status.Set("Complete setup in the ash setup tab, then open a new shell tab.")
	a.newTab(command)
}

func (a *app) content() fluidui.Element {
	strip := []fluidui.Element{}
	for i, t := range a.tabs {
		idx := i
		strip = append(strip,
			fluidui.Button("").ID(fmt.Sprintf("tab-%d", i)).
				BindText(t.title).BindVisible(t.buttonVisible).
				Variant(fluidui.Outline).
				OnClick(func() { a.activate(idx) }),
		)
	}
	strip = append(strip,
		fluidui.Button("+ New tab").ID("new-tab").Variant(fluidui.Ghost).
			OnClick(func() { a.newTab(commandFor(a.cfg)) }),
		fluidui.Button("× Close").ID("close-tab").Variant(fluidui.Ghost).
			OnClick(func() { a.closeTab(a.active) }),
		fluidui.Button("Settings").ID("settings").Variant(fluidui.Ghost).
			OnClick(func() { a.toggleSettings() }),
	)

	body := []fluidui.Element{}
	for i, t := range a.tabs {
		idx := i
		body = append(body,
			fluidui.NewTerminal(fluidui.TerminalOptions{
				Columns:    a.cols,
				Rows:       a.rows,
				Scrollback: a.cfg.Scrollback,
				FontSize:   a.cfg.FontSize,
				OnInput: func(s string) {
					if sess := a.tabs[idx].sess; sess != nil {
						_, _ = sess.Write([]byte(s))
					}
				},
				OnResponse: func(s string) {
					if sess := a.tabs[idx].sess; sess != nil {
						_, _ = sess.Write([]byte(s))
					}
				},
				OnResize: func(cols, rows int) {
					if sess := a.tabs[idx].sess; sess != nil {
						_ = sess.Resize(cols, rows)
					}
				},
				OnTitle: func(title string) {
					if a.tabs[idx].open {
						a.tabs[idx].title.Set(fmt.Sprintf("%d · %s", idx+1, shortTitle(title)))
					}
				},
				OnLink: func(uri string) {
					a.status.Set("Link (not opened by prototype): " + uri)
				},
			}).ID(fmt.Sprintf("term-%d", i)).Into(&t.term).
				Grow(1).Width(fluidui.Percent(100)).BindVisible(t.visible),
		)
	}
	body = append(body, a.settingsPanel())

	return fluidui.FlexColumn(
		fluidui.FlexRow(strip...).ID("tab-strip").Gap(6).Padding(8, 8, 0, 8),
		fluidui.FlexColumn(body...).ID("body").Grow(1).Padding(8),
		fluidui.Text("").ID("status").BindText(a.status).FontSize(12).Padding(0, 8, 8, 8),
	).ID("root").Gap(4)
}

func (a *app) settingsPanel() fluidui.Element {
	options := []fluidui.SelectOption{
		{Value: "auto", Label: "Auto-detect from endpoint"},
		{Value: "ollama", Label: "Ollama"},
		{Value: "openai", Label: "OpenAI-compatible"},
		{Value: "anthropic", Label: "Anthropic"},
		{Value: "google", Label: "Google Gemini"},
		{Value: "cohere", Label: "Cohere"},
		{Value: "bedrock", Label: "AWS Bedrock"},
	}
	field := func(label string, control fluidui.Element) fluidui.Element {
		return fluidui.FlexColumn(
			fluidui.Text(label).FontSize(12).Weight(600),
			control.Fluid(),
		).Gap(4)
	}
	settings := fluidui.FlexColumn(
		fluidui.Text("Ash configuration").FontSize(20).Weight(600),
		field("Provider", fluidui.Select().ID("provider").Options(options).BindValue(a.provider)),
		field("Endpoint URL", fluidui.Input().ID("endpoint").
			Placeholder("http://localhost:11434").BindValue(a.endpoint)),
		field("Model", fluidui.Input().ID("model").
			Placeholder("Model name").BindValue(a.model)),
		fluidui.Text("Changing provider or endpoint may require updating your API key separately.").
			FontSize(12).Weight(600),
		fluidui.Text("Any existing key remains configured and may be sent to the new endpoint.").
			FontSize(12),
		fluidui.Button("Save ash settings").ID("save-ash").BindEnabled(a.ashSettingsEnabled).
			OnClick(a.saveAshSettings),
		fluidui.Text("Shell integration").FontSize(16).Weight(600),
		fluidui.Text("Setup opens ash's installer in a tab and updates your shell startup files.").
			FontSize(12),
		fluidui.Button("Set up ash shell integration").ID("setup-ash").Variant(fluidui.Outline).
			OnClick(a.setupIntegration),
		fluidui.Text("Terminal preferences").FontSize(16).Weight(600),
		field("Tab command (empty uses $SHELL, or Bash if unset)", fluidui.Input().ID("command").
			Placeholder("Use the default shell").BindValue(a.command)),
		fluidui.FlexRow(
			fluidui.Button("Save terminal settings").ID("save-terminal").OnClick(a.saveTerminalSettings),
			fluidui.Button("Back to terminal").ID("back").Variant(fluidui.Outline).
				OnClick(func() { a.toggleSettings() }),
		).Gap(8),
	).Gap(12).Padding(16)
	return fluidui.ScrollArea(settings).ID("settings-panel").Grow(1).BindVisible(a.showSettings)
}
