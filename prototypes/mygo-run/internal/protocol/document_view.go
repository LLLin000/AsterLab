package protocol

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// RenderMarkdown renders a Markdown document with the same reading typography
// as the frozen protocol. The caller owns the surface and the document content.
func RenderMarkdown(text string) {
	c := ui.Current()
	markdown.View(text, &markdown.Options{Theme: markdownTheme(c.Theme())})
}

// RenderMarkdownWith renders Markdown with the reading theme and lets the
// caller draw fenced code blocks whose language it owns.
func RenderMarkdownWith(text string, code func(*ui.Context, *markdown.CodeBlockView)) {
	c := ui.Current()
	options := &markdown.Options{Theme: markdownTheme(c.Theme())}
	if code != nil {
		options.CodeBlock = code
	}
	markdown.View(text, options)
}

// ViewDocument renders the frozen protocol as a reading page: MyGo's markdown
// view, themed with AsterLab's tokens, on one paper surface. The projection owns
// every word; the view adds no content of its own.
func ViewDocument(doc Document) {
	c := ui.Current()
	t := c.Theme()
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(7), t.Space(6)), s.Align(s.Center)).
			Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.MaxWidth(s.Percent(100)), s.Radius(float32(18)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border), s.Background(s.Palette.
					Surface), s.Padding(t.Space(8), t.Space(9))).Children(func() {
					markdown.View(doc.Markdown(), &markdown.Options{Theme: markdownTheme(t)})
				})
			})
	})
}
