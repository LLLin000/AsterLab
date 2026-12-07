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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.showFrozenDoc && a.snap.AsterDoc != nil {
			ui.ScrollView().Style(s.Height(260)).Children(func() {
				// TODO(mygo 1.0): .Padding(c.Theme().Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Padding(c.Theme().Space(3), c.Theme().Space(4))).Children(func() {
					a.renderFrozenAsterDoc(asterdoc.ModeRun)
				})
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
