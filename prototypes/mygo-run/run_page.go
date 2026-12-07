package main

// Run surface: the frozen execution workspace. Owned by the Run Owner after
// Wave 1 extraction; routing stays in main.go.

import (
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/runui"
	"asterlab-mygo-prototype/internal/runworkspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// runPage renders the selected Run: an optional frozen document strip, then the
// workspace, a stored readout batch, or the legacy UI in that order.
func runPage(a *app) {
	c := ui.Current()
	a.syncRunBenchCallbacks()
	a.pollRunBench()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.documentToolbar()
		if a.showFrozenDoc && a.snap.AsterDoc != nil {
			ui.ScrollView().Style(s.Height(260)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Padding(c.Theme().Space(3), c.Theme().Space(4))).Children(func() {
					a.renderFrozenAsterDoc(asterdoc.ModeRun)
				})
			})
		}
		if a.batchView != "" {
			batchPage(a)
		} else if a.runWS != nil {
			runworkspace.View(a.runWS)
		} else if a.ws != nil {
			a.ws.Width = 1200
			runui.View(a.ws)
		} else {
			ui.Text("加载中…")
		}
	})
}
