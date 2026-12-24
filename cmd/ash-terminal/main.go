// ash-terminal: a FluidUI terminal with tabs that runs ash (or your shell),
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
	"strings"
	"sync"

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

	mu    sync.Mutex
	queue []queuedChunk

	provider *fluidui.Property[string]
	endpoint *fluidui.Property[string]
	model    *fluidui.Property[string]
	apiKey   *fluidui.Property[string]
	command  *fluidui.Property[string]
	fontSize *fluidui.Property[float64]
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

func newApp() *app {
	cfg := loadConfig()
	a := &app{
		cfg:          cfg,
		cols:         110,
		rows:         32,
		showSettings: fluidui.NewProperty(false),
		status:       fluidui.NewProperty(""),
		provider:     fluidui.NewProperty(cfg.Provider),
		endpoint:     fluidui.NewProperty(cfg.Endpoint),
		model:        fluidui.NewProperty(cfg.Model),
		apiKey:       fluidui.NewProperty(cfg.APIKey),
		command:      fluidui.NewProperty(cfg.Command),
		fontSize:     fluidui.NewProperty(cfg.FontSize),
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
	a.openTab(0)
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

func (a *app) openTab(i int) {
	t := a.tabs[i]
	if !t.open {
		t.open = true
		t.buttonVisible.Set(true)
		idx := i
		sess, label, err := startSession(a.cfg, a.cols, a.rows, func(chunk []byte) {
			a.mu.Lock()
			a.queue = append(a.queue, queuedChunk{tab: idx, data: chunk})
			a.mu.Unlock()
		})
		t.sess = sess
		t.title.Set(fmt.Sprintf("%d · %s", i+1, shortTitle(label)))
		if err != nil {
			a.enqueueText(i, "\r\n  Could not start "+label+": "+err.Error()+"\r\n")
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

func (a *app) newTab() {
	for i, t := range a.tabs {
		if !t.open {
			a.openTab(i)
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
		a.openTab(0)
	}
}

func (a *app) toggleSettings() {
	show := !a.showSettings.Get()
	a.showSettings.Set(show)
	for j, t := range a.tabs {
		t.visible.Set(!show && j == a.active && t.open)
	}
}

func (a *app) saveSettings() {
	a.cfg.Provider = a.provider.Get()
	a.cfg.Endpoint = a.endpoint.Get()
	a.cfg.Model = a.model.Get()
	a.cfg.APIKey = a.apiKey.Get()
	a.cfg.Command = a.command.Get()
	a.cfg.FontSize = a.fontSize.Get()
	if err := saveConfig(a.cfg); err != nil {
		a.status.Set("Save failed: " + err.Error())
		return
	}
	a.status.Set("Saved to " + configPath() + " — new tabs pick it up; running sessions keep their environment")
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
			OnClick(func() { a.newTab() }),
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
	options := make([]fluidui.SelectOption, len(providers))
	for i, p := range providers {
		options[i] = fluidui.SelectOption{Value: p, Label: p}
	}
	field := func(label string, control fluidui.Element) fluidui.Element {
		return fluidui.FlexColumn(
			fluidui.Text(label).FontSize(12).Weight(600),
			control.Fluid(),
		).Gap(4)
	}
	return fluidui.FlexColumn(
		fluidui.Text("ash configuration").FontSize(20).Weight(600),
		fluidui.Text("Prototype settings file — not your real ash config. New tabs export these as ASH_PROVIDER / ASH_MODEL / ASH_ENDPOINT.").
			FontSize(12),
		field("Provider", fluidui.Select().ID("provider").Options(options).BindValue(a.provider)),
		field("Endpoint URL (OpenAI-compatible)", fluidui.Input().ID("endpoint").
			Placeholder("http://localhost:11434/v1").BindValue(a.endpoint)),
		field("Model", fluidui.Input().ID("model").
			Placeholder("gemma4:31b-cloud").BindValue(a.model)),
		field("API key", fluidui.Input().ID("api-key").
			Placeholder(apiKeyPlaceholder).BindValue(a.apiKey)),
		field("Tab command (empty = ash if on PATH, else your shell)", fluidui.Input().ID("command").
			Placeholder("ash").BindValue(a.command)),
		fluidui.FlexRow(
			fluidui.Button("Save").ID("save").OnClick(func() { a.saveSettings() }),
			fluidui.Button("Back to terminal").ID("back").Variant(fluidui.Outline).
				OnClick(func() { a.toggleSettings() }),
		).Gap(8),
	).ID("settings-panel").Gap(12).Padding(16).BindVisible(a.showSettings)
}
