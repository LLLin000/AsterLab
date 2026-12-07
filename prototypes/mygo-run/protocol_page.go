package main

// Protocol is surface 6 (UX-IA-5): a read-only projection of a plan. It renders
// two distinct objects (UX-STATE): a Run-backed document is 已冻结; preview is 预览.

import (
	"context"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/protocol"
	"asterlab-mygo-prototype/modules/runs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/oneo-me/onevra/source/components"
)

type protocolPageState struct {
	selectedVersionID string
	selectedByUser    bool
	designID          string
	revision          uint64
	source            string
	loaded            bool
}

var protocolPageStates = map[*app]*protocolPageState{}

func protocolState(a *app) *protocolPageState {
	state := protocolPageStates[a]
	if state == nil {
		state = &protocolPageState{}
		protocolPageStates[a] = state
	}
	return state
}

func protocolSummaries(items []runs.ProtocolSummary) []protocol.VersionSummary {
	versions := make([]protocol.VersionSummary, 0, len(items))
	for _, item := range items {
		versions = append(versions, protocol.VersionSummary{
			ID: item.ProtocolVersionID, Title: item.Title, Version: item.Version,
		})
	}
	return versions
}

func protocolVersionID(source string) string {
	doc, err := asterdoc.Parse(source)
	if err != nil {
		return ""
	}
	for _, module := range doc.Modules {
		if module.Kind == "assay" {
			if id, ok := module.Data["protocol_version_id"].(string); ok {
				return id
			}
		}
	}
	return ""
}

func hasProtocolVersion(source, versionID string) bool {
	if versionID == "" {
		return false
	}
	doc, err := asterdoc.Parse(source)
	if err != nil {
		return false
	}
	for _, module := range doc.Modules {
		if module.Kind == "assay" && module.Data["protocol_version_id"] == versionID {
			return true
		}
	}
	return false
}

func protocolRevision(a *app) (string, uint64) {
	designID := ""
	if a.shell != nil {
		designID = a.shell.Selected
	}
	if a.designDoc != nil && a.designDoc.DesignID == designID {
		return designID, a.designDoc.Revision
	}
	if a.designer != nil {
		return designID, a.designer.Revision
	}
	return designID, a.snap.DesignRevision
}

func loadProtocolPreview(a *app, state *protocolPageState, designID string, revision uint64) {
	if state.loaded && state.designID == designID && state.revision == revision {
		return
	}
	state.loaded = true
	state.designID, state.revision, state.source = designID, revision, ""
	if a.designSvc == nil || designID == "" || revision == 0 {
		return
	}
	doc, err := a.designSvc.LoadAsterDocAt(context.Background(), designID, revision)
	if err == nil && doc.Revision == revision && doc.DesignID == designID {
		state.source = doc.Source
	}
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func protocolPage(a *app) {
	c := ui.Current()
	state := protocolState(a)
	versions := protocolSummaries(a.protocols)
	frozen := a.snap.RunID != "" && a.snap.AsterDoc != nil
	frozenSource := ""
	if frozen && a.asterDoc != nil {
		frozenSource = a.asterDoc.Source
	}

	designID, revision := protocolRevision(a)
	if !frozen && a.snap.RunID == "" {
		loadProtocolPreview(a, state, designID, revision)
	}
	resolvedSource := frozenSource
	if !frozen {
		resolvedSource = state.source
	}
	referencedVersion := protocolVersionID(resolvedSource)
	if !state.selectedByUser {
		if referencedVersion != "" {
			state.selectedVersionID = referencedVersion
		} else if state.selectedVersionID == "" && len(versions) > 0 {
			state.selectedVersionID = versions[0].ID
		}
	}

	t := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(4)), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(t.Rem(.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("关联方案快照 · 只读").Style(s.FontSize(t.Rem(.75)), s.TextColor(s.Palette.TextMuted))
			protocol.RenderVersions(versions, state.selectedVersionID, func(id string) {
				state.selectedByUser = true
				state.selectedVersionID = id
			})
		})

		// UX-STATE: a Run remains frozen even when a listed version is unresolved.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if frozen {
			protocol.RenderVersionState("frozen", shortID(a.snap.RunID), a.snap.AsterDoc.Revision)
			if a.asterDoc == nil && a.asterErr == "" {
				// TODO(mygo 1.0): .FontSize(t.Rem(.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("正在读取冻结文档…").Style(s.FontSize(t.Rem(.85)), s.TextColor(s.Palette.TextMuted))
				return
			}
			if !hasProtocolVersion(resolvedSource, state.selectedVersionID) {
				renderUnresolvedProtocol()
				return
			}
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(4)), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
				btn := components.Button("导出实验记录 PDF", components.ButtonSecondary)
				btn.Disabled(a.pdfExporting || a.asterErr != "")
				if btn.Clicked() && !a.pdfExporting && a.asterErr == "" {
					a.startRunRecordPDFExport()
				}
			})
			if a.asterErr != "" {
				// TODO(mygo 1.0): .Padding(t.Space(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Grow(1), s.Padding(t.Space(8)), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .FontSize(t.Rem(.95)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("冻结文档无法读取。").Style(s.FontSize(t.Rem(.95)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
					// TODO(mygo 1.0): .FontSize(t.Rem(.82)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a.asterErr).Style(s.FontSize(t.Rem(.82)), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			renderProtocolDocument(a.asterDoc.Source, asterdoc.ModeProtocol, a.asterDoc.Revision)
			return
		}

		if a.snap.RunID == "" {
			protocol.RenderVersionState("preview", "", revision)
			if state.selectedVersionID == "" || state.source == "" || !hasProtocolVersion(state.source, state.selectedVersionID) {
				renderUnresolvedProtocol()
				return
			}
			renderProtocolDocument(state.source, asterdoc.ModeProtocol, revision)
			return
		}

		protocol.RenderVersionState("frozen", shortID(a.snap.RunID), a.snap.DesignRevision)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.snap.DesignData == "" {
			// TODO(mygo 1.0): .Padding(t.Space(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Grow(1), s.Padding(t.Space(8)), s.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(.95)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("已选择 Run，但它的冻结设计缺失。").Style(s.FontSize(t.Rem(.95)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
				// TODO(mygo 1.0): .FontSize(t.Rem(.82)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("不会改用实时设计；请检查该运行的设计快照。").
					Style(s.FontSize(t.Rem(.82)), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		// Runs without the frozen AsterDoc pointer cannot resolve Protocol content.
		renderUnresolvedProtocol()
	})
}

func renderUnresolvedProtocol() {
	// UX-P5 / UX-STATE: missing content is explicit, not a fallback or error banner.
	c := ui.Current()
	protocol.RenderVersionState("unresolved", "", 0)
	// TODO(mygo 1.0): .FontSize(c.Theme().Rem(.82)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("当前实验方案内容暂不可用。").Style(s.FontSize(c.Theme().Rem(.82)), s.TextColor(s.Palette.TextMuted))
}

func renderProtocolDocument(source string, mode asterdoc.Mode, _ uint64) {
	c := ui.Current()
	doc, err := asterdoc.Parse(source)
	if err != nil {
		renderUnresolvedProtocol()
		return
	}
	t := c.Theme()
	// UX-P4 / UX-LAYOUT: document mode is centered and capped at 820px.
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(6), t.Space(6)), s.Align(s.Center)).
			Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.MaxWidth(s.Percent(100)), s.Radius(t.Radius), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border), s.Background(s.Palette.
					Surface), s.Padding(t.Space(7), t.Space(8))).Children(func() {
					view := &asterdoc.View{
						Doc: doc, Registry: asterdoc.BuiltinRegistry(), Mode: mode,
						ReadOnly: true,
					}
					index := 0
					protocol.RenderMarkdownWith(source, func(block *markdown.CodeBlockView) {
						if block.Language != "asterlab" {
							markdown.DefaultCodeBlock(block)
							return
						}
						if index >= len(doc.Modules) {
							return
						}
						module := doc.Modules[index]
						index++
						// UX-P2: references and workflow IDs are navigation metadata, not prose.
						if module.Kind == "reference" || module.Kind == "workflow" {
							return
						}
						data := make(map[string]any, len(module.Data))
						for key, value := range module.Data {
							data[key] = value
						}
						delete(data, "id")
						if module.Kind == "step" {
							delete(data, "assay")
							delete(data, "path")
						}
						view.RenderModule(module.Kind, module.Schema, data)
					})
				})
			})
	})
}
