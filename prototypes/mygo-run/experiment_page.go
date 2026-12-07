package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/astercore"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

type cachedAssayResult struct {
	modSig    string
	summaries []astercore.AssaySummary
}

func analysisModuleSignature(doc *asterdoc.Document) string {
	if doc == nil {
		return ""
	}
	var b strings.Builder
	for _, m := range doc.Modules {
		switch m.Kind {
		case "group_table", "plate", "data_table", "step":
			b.WriteString(m.Kind)
			b.WriteByte(':')
			b.WriteString(m.ID)
			b.WriteByte(':')
			b.WriteString(m.Body)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (a *app) cachedDocumentAnalysis(relPath, _ string, doc *asterdoc.Document) []astercore.AssaySummary {
	if doc == nil {
		return nil
	}
	if a.cachedAssays == nil {
		a.cachedAssays = map[string]cachedAssayResult{}
	}
	sig := analysisModuleSignature(doc)
	if prev, ok := a.cachedAssays[relPath]; ok && prev.modSig == sig {
		return prev.summaries
	}
	res := astercore.AnalyzeDocument(doc, relPath)
	a.cachedAssays[relPath] = cachedAssayResult{
		modSig:    sig,
		summaries: res,
	}
	return res
}

func (a *app) ensureLiveViewsMap() {
	if a.liveViews == nil {
		a.liveViews = map[string]*asterdoc.View{}
	}
	if a.liveEditors == nil {
		a.liveEditors = map[string]*editor.State{}
	}
}

func (a *app) buildPantryLocationMap() map[string]string {
	out := map[string]string{}
	if a.tools == nil || len(a.tools.Pantry.Items) == 0 {
		return out
	}
	for _, it := range a.tools.Pantry.Items {
		loc := a.tools.FormatPantryDisplayLocation(it)
		if loc == "" {
			loc = it.Location
		}
		if loc == "" {
			continue
		}
		if it.LabelCode != "" {
			out[it.LabelCode] = loc
		}
		if it.ID != "" {
			out[it.ID] = loc
		}
		if it.Name != "" {
			out[it.Name] = loc
		}
	}
	return out
}

func (a *app) buildPantryMentionItems() []asterdoc.PantryMentionItem {
	if a.tools == nil || len(a.tools.Pantry.Items) == 0 {
		return nil
	}
	out := make([]asterdoc.PantryMentionItem, 0, len(a.tools.Pantry.Items))
	for _, it := range a.tools.Pantry.Items {
		loc := a.tools.FormatPantryDisplayLocation(it)
		if loc == "" {
			loc = it.Location
		}
		meta := a.tools.MetaForPantryItem(it)
		out = append(out, asterdoc.PantryMentionItem{
			ID:        it.ID,
			Name:      it.Name,
			LabelCode: it.LabelCode,
			Location:  loc,
			ItemType:  meta.ItemType,
			Status:    it.Status,
		})
	}
	return out
}

func (a *app) ensureLiveSourceEditor(relPath, src string) *editor.State {
	a.ensureLiveViewsMap()
	normSrc := strings.ReplaceAll(src, "\r\n", "\n")
	ed := a.liveEditors[relPath]
	if ed == nil {
		buf := editor.NewBuffer(normSrc)
		if lang := editor.LanguageFor("design.md"); lang != nil {
			buf.SetLanguage(lang)
		}
		ed = &editor.State{
			Buffer:   buf,
			DiffBase: editor.NewBuffer(normSrc),
		}
		a.liveEditors[relPath] = ed
		a.liveEditorSynced[relPath] = normSrc
		return ed
	}
	// If doc changed externally or via visual pane, keep buffer synchronized when it wasn't just edited
	if prev, ok := a.liveEditorSynced[relPath]; !ok || (prev != normSrc && strings.ReplaceAll(ed.Buffer.String(), "\r\n", "\n") == prev) {
		ed.Buffer = editor.NewBuffer(normSrc)
		if lang := editor.LanguageFor("design.md"); lang != nil {
			ed.Buffer.SetLanguage(lang)
		}
		ed.DiffBase = editor.NewBuffer(normSrc)
		a.liveEditorSynced[relPath] = normSrc
	}
	return ed
}

func (a *app) renderVaultTabContent(pane *shell.PaneNode, tab shell.WorkspaceTab) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.vault == nil || a.docStore == nil {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("本地实验库尚未就绪").Style(style.FontSize(float32(tok.TextSection)), style.TextColor(tok.TextMuted))
		})
		return
	}
	if strings.TrimSpace(tab.FilePath) == "" {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24)), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("请选择或新建实验文件").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("在左侧文件树或日历中选择实验，也可以拖拽左侧文件到此处分屏对照。").
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		})
		return
	}

	ld, err := a.docStore.Open(tab.FilePath)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if err != nil {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24)), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("无法读取实验文件："+tab.FilePath).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Danger))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(err.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			if components.Button("关闭此标签页", components.ButtonOutline).Clicked() && a.shell != nil {
				a.shell.CloseTabInPane(pane.ID, tab.ID)
			}
		})
		return
	}
	if changed, _ := ld.ReloadIfExternalChanged(); changed {
		a.refreshVaultTreeAndCalendar()
	}

	fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	docTitle := strings.TrimSpace(fm.Title)
	if docTitle == "" {
		docTitle = strings.TrimSuffix(filepath.Base(tab.FilePath), ".asterml")
	}
	docDate := asterdoc.NormalizeDateYMD(fm.ScheduledDate)
	docStatus := firstNonEmpty(strings.TrimSpace(fm.Stage), "planned")
	if docStatus != "planned" && docStatus != "in_progress" && docStatus != "completed" {
		docStatus = "planned"
	}
	folderRel := filepath.ToSlash(filepath.Dir(tab.FilePath))
	if folderRel == "." {
		folderRel = ""
	}
	folderLabel := folderRel
	if folderLabel == "" {
		folderLabel = "根目录"
	}

	setTabMode := func(m shell.ViewMode) {
		if a.shell == nil {
			return
		}
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == tab.ID {
				pane.Tabs[i].Mode = m
				break
			}
		}
		a.saveVaultWorkspace()
	}

	applyLiveSource := func(next string) {
		if next == ld.Source {
			return
		}
		if err := a.commitDocumentEdit(tab.FilePath, next, true); err != nil {
			return
		}
		a.syncActiveDocCompanionState(tab.FilePath, ld.Source, ld.Parsed)
	}

	mobileLayout := a.shell != nil && a.shell.IsMobileLayout()

	if a.shell != nil {
		a.shell.OnMobileDocToolbarAction = func(curTab shell.WorkspaceTab, action string) {
			a.handleMobileDocToolbarAction(curTab, action)
		}
	}

	pageCol := ui.Column().Key("vault-page:"+pane.ID+":"+tab.ID+":"+tab.FilePath).Style(style.Width(style.Fill), style.Height(style.Fill))
	theme.PaintCanvasBackground(pageCol, tok)
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	findOpen := ui.Local(c.Root(), "doc-find-open:"+pane.ID+":"+tab.ID, func() bool { return false })
	findQuery := ui.Local(c.Root(), "doc-find-q:"+pane.ID+":"+tab.ID, func() string { return "" })
	if a.pendingFindQuery != nil {
		if pq := a.pendingFindQuery[tab.FilePath]; pq != "" {
			*findQuery = pq
			*findOpen = true
			delete(a.pendingFindQuery, tab.FilePath)
		}
	}
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if pane.ID == a.shell.ActivePaneID && c.Shortcut(ui.Cmd, ui.KeyF) {
		*findOpen = !*findOpen
	}
	if a.shell != nil && pane.ID == a.shell.ActivePaneID {
		a.syncActiveDocCompanionState(tab.FilePath, ld.Source, ld.Parsed)
		if ld.ParseErr != nil {
			a.shell.StatusSaveLabel = "待语法闭合"
			a.shell.StatusWarnLabel = "AsterML 语法待修复"
		} else {
			a.shell.StatusSaveLabel = "实时已保存"
			a.shell.StatusWarnLabel = ""
		}
		if ld.Parsed != nil {
			stepTree := asterdoc.CachedParseStepTree(ld.Source, ld.Parsed, -1)
			a.shell.StatusMetaLabel = fmt.Sprintf("%d 步骤 · %d 模块", len(stepTree.Flat), len(ld.Parsed.Modules))
		}
	}

	pageCol.Children(func() {
		// 1. Clean Obsidian 1-row Document Header on Desktop/Tablet (Breadcrumbs + single Read/Edit toggle + Find + More)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !mobileLayout {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface.Alpha(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)), style.Background(tok.Surface.Alpha(0.86)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				chosenCrumb := -1
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					bc := components.Breadcrumbs([]string{folderLabel, docTitle}, &chosenCrumb)
					if bc.Changed() && chosenCrumb == 0 && a.shell != nil {
						a.shell.SelectedTreePath = folderRel
					}
				})

				if ld.ParseErr != nil {
					components.Badge("待语法闭合", components.BadgeOptions{Tone: components.BadgeWarning}).AlignSelf(style.Center)
				}

				if tab.Mode == shell.ModeSource {
					components.Badge("高级源码视图", components.BadgeOptions{Tone: components.BadgeWarning}).AlignSelf(style.Center)
					if components.Button("返回编辑", components.ButtonSecondary).Clicked() {
						setTabMode(shell.ModeEdit)
						tab.Mode = shell.ModeEdit
					}
				} else {
					// Calm compact 2-segment mode switch: [ 编辑 | 实验 ]
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key("doc-mode-seg:"+tab.ID).Style(style.AlignSelf(style.Center), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(2)).Children(func() {
						edAct := tab.Mode == shell.ModeEdit
						// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						edSeg := ui.ButtonBase().Key("doc-mode-ed:"+tab.ID).
							Style(style.Height(float32(tok.Spacing24)-2), style.Padding(0, float32(tok.Spacing8)), style.Align(style.Center), style.Radius(float32(tok.ControlRadius))).Label("编辑设计模式 (Ctrl+E)")
						theme.ApplyTactilePress(edSeg)
						edBg := style.Transparent
						if edAct {
							edBg = tok.Surface
						}
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
						edSeg.Background(edSeg.AnimateColor("edseg-bg", edBg, theme.MotionInstant))
						edSeg.Children(func() {
							col := tok.TextMuted
							if edAct {
								col = tok.Text
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.Pencil()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(col))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("编辑").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col), style.SingleLine(true))
							})
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if edSeg.Clicked() && !edAct {
							setTabMode(shell.ModeEdit)
							tab.Mode = shell.ModeEdit
						}

						labAct := tab.Mode == shell.ModeLab
						// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						labSeg := ui.ButtonBase().Key("doc-mode-lab:"+tab.ID).
							Style(style.Height(float32(tok.Spacing24)-2), style.Padding(0, float32(tok.Spacing8)), style.Align(style.Center), style.Radius(float32(tok.ControlRadius))).Label("实验执行模式 · 防误触 (Ctrl+E)")
						theme.ApplyTactilePress(labSeg)
						labBg := style.Transparent
						if labAct {
							labBg = tok.AccentSoftBg
						}
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						labSeg.Background(labSeg.AnimateColor("labseg-bg", labBg, theme.MotionInstant))
						labSeg.Children(func() {
							col := tok.TextMuted
							if labAct {
								col = tok.Accent
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.FlaskConical()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(col))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("实验").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col), style.SingleLine(true))
							})
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if labSeg.Clicked() && !labAct {
							setTabMode(shell.ModeLab)
							tab.Mode = shell.ModeLab
						}

						revAct := tab.Mode == shell.ModeReview
						// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						revSeg := ui.ButtonBase().Key("doc-mode-rev:"+tab.ID).
							Style(style.Height(float32(tok.Spacing24)-2), style.Padding(0, float32(tok.Spacing8)), style.Align(style.Center), style.Radius(float32(tok.ControlRadius))).Label("计划 vs 实际回顾")
						theme.ApplyTactilePress(revSeg)
						revBg := style.Transparent
						if revAct {
							revBg = tok.Surface
						}
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						revSeg.Background(revSeg.AnimateColor("revseg-bg", revBg, theme.MotionInstant))
						revSeg.Children(func() {
							col := tok.TextMuted
							if revAct {
								col = tok.Text
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.Clock()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(col))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("回顾").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col), style.SingleLine(true))
							})
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if revSeg.Clicked() && !revAct {
							setTabMode(shell.ModeReview)
							tab.Mode = shell.ModeReview
						}
					})
				}

				findBtn := components.IconButton(lucide.Search(), "页内查找 (Ctrl+F)", components.IconButtonPlain)
				if *findOpen {
					findBtn.Background(tok.AccentSoftBg)
				}
				if findBtn.Clicked() {
					*findOpen = !*findOpen
				}

				moreBtn := components.IconButton(lucide.Ellipsis(), "更多文档操作", components.IconButtonPlain)
				components.MenuButton(moreBtn, func(m *components.Menu) {
					if m.Item("导出 PDF 执行单…").Chosen() && ld.Parsed != nil {
						a.startDocumentPDFExport(docTitle, "", "", a.vault.Root, ld.Parsed)
					}
					if m.Item("导出 Word 报告 (.docx)…").Chosen() && ld.Parsed != nil {
						_ = a.exportDocumentDocx(tab.FilePath, ld.Parsed)
					}
					if m.Item("导出 Tidy CSV (Prism / R)…").Chosen() && ld.Parsed != nil {
						if err := a.exportDocumentTidyCSV(tab.FilePath, ld.Parsed, ""); err != nil {
							addPageToast("导出 Tidy CSV 失败："+err.Error(), components.ToastWarning)
						}
					}
					if m.Item("导入酶标仪矩阵 (CSV / XLSX)…").Chosen() {
						if err := a.importPlateDataIntoDoc(tab.FilePath, ""); err != nil {
							addPageToast("导入仪器数据失败："+err.Error(), components.ToastWarning)
						}
					}
					if m.Item("分享实验文档…").Chosen() && ld.Parsed != nil {
						_ = a.shareDocument(tab.FilePath, ld.Parsed)
					}
					m.Separator()
					if m.Item("另存为模板").Chosen() {
						if tpl, err := a.vault.SaveAsTemplate(tab.FilePath, docTitle); err == nil {
							a.refreshVaultTreeAndCalendar()
							c.AddToast(ui.Toast{Title: "已保存为模板：" + tpl.Name, Type: components.ToastSuccess})
						}
					}
					if m.Item("创建副本").Chosen() {
						if dup, err := a.vault.DuplicateFile(tab.FilePath, docDate); err == nil {
							a.refreshVaultTreeAndCalendar()
							a.openVaultFileInActivePane(dup.RelPath, dup.Title)
						}
					}
					m.Separator()
					if m.Item("复制纯文本原文").Chosen() {
						// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
						c.Services().WriteClipboard(ld.Source)
						c.AddToast(ui.Toast{Title: "已复制文档原文", Type: components.ToastSuccess})
					}
					srcLbl := "查看源码（高级）"
					if tab.Mode == shell.ModeSource {
						srcLbl = "返回可视化编辑"
					}
					if m.Item(srcLbl).Chosen() {
						if tab.Mode == shell.ModeSource {
							setTabMode(shell.ModeEdit)
							tab.Mode = shell.ModeEdit
						} else {
							setTabMode(shell.ModeSource)
							tab.Mode = shell.ModeSource
						}
					}
					m.Separator()
					if m.Item("在文件管理器中显示").Chosen() {
						a.revealPathInOS(tab.FilePath)
					}
					if m.Item("移入回收站").Chosen() {
						a.deleteVaultFile(tab.FilePath)
					}
				})
			})
			// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
		}

		// In-page Find Bar (Ctrl+F)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if *findOpen && tab.Mode != shell.ModeSource {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("doc-find-bar").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Search()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					tb := components.TextBox(findQuery, components.TextBoxOptions{}).Placeholder("在当前实验步骤与模块中查找…").FillWidth()
					tb.AutoFocus()
					if tb.Shortcut(0, ui.KeyEscape) {
						*findOpen = false
						*findQuery = ""
					}
				})
				if strings.TrimSpace(*findQuery) != "" {
					qLower := strings.ToLower(strings.TrimSpace(*findQuery))
					hits := strings.Count(strings.ToLower(ld.Source), qLower)
					components.Badge(fmt.Sprintf("%d 处匹配", hits))
				}
				ui.Spacer()
				if components.IconButton(lucide.X(), "关闭查找", components.IconButtonCompact).Clicked() {
					*findOpen = false
					*findQuery = ""
				}
			})
			// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
		}

		// 2. Source Mode
		if tab.Mode == shell.ModeSource {
			if a.liveEditorSynced == nil {
				a.liveEditorSynced = map[string]string{}
			}
			srcEd := a.ensureLiveSourceEditor(tab.FilePath, ld.Source)
			bufText := strings.ReplaceAll(srcEd.Buffer.String(), "\r\n", "\n")
			curSource := strings.ReplaceAll(ld.Source, "\r\n", "\n")
			if bufText != curSource {
				a.liveEditorSynced[tab.FilePath] = bufText
				a.stageEmergencyDraft(tab.FilePath, bufText, srcEd.Cursor())
				ld.ApplySourceDraft(bufText)
				if ld.ParseErr == nil {
					_, _, _ = a.snapshotDocFile(tab.FilePath, "source-edit", false)
					a.refreshVaultTreeAndCalendar()
				}
			}
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ld.ParseErr != nil {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Background(tok.DangerBg)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(ld.ParseErr.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
					})
				}
				// TODO(mygo 1.0): .Background(tok.CodeBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Background(tok.CodeBg)).Children(func() {
					editor.View(srcEd).Fill()
				})
			})
			return
		}

		// 3. Parse failure fallback in Edit/Read
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ld.ParseErr != nil || ld.Parsed == nil {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Padding(float32(tok.Spacing24)), style.Gap(float32(tok.Spacing12))).Children(func() {
				errTxt := "文档语法待修复"
				if ld.ParseErr != nil {
					errTxt = ld.ParseErr.Error()
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.DangerBg), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(errTxt).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.DangerText))
				})
				if components.Button("切换到源码模式修复", components.ButtonSecondary).Clicked() {
					setTabMode(shell.ModeSource)
				}
			})
			return
		}

		// 3b. Plan vs Actual Review Mode (read-only comparison against pinned plan_snapshot)
		if tab.Mode == shell.ModeReview {
			a.renderPlanVsActualReviewView(tok, tab, ld, docTitle, docDate, docStatus, applyLiveSource)
			return
		}

		// 4. Unified Edit / Read Document Canvas (Single Source of Truth)
		a.ensureLiveViewsMap()
		doc := ld.Parsed
		viewKey := pane.ID + "|" + tab.ID + "|" + tab.FilePath
		v := a.liveViews[viewKey]
		if v == nil {
			v = &asterdoc.View{
				Registry:    asterdoc.BuiltinRegistry(),
				UnifiedLive: true,
				Allowed:     map[string]bool{asterdoc.PermDocumentEdit: true},
				AsyncDecode: a.windowReady,
				OnAsyncInvalidate: func() {
					if a.shell != nil {
						// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
						a.shell.Invalidate()
					}
				},
			}
			a.liveViews[viewKey] = v
		}
		if v.Allowed == nil {
			v.Allowed = map[string]bool{asterdoc.PermDocumentEdit: true}
		}
		v.Doc = doc
		v.DocumentTitle = docTitle
		v.SearchQuery = *findQuery
		v.BaseDir = a.vault.Root
		v.MobileCompact = mobileLayout
		v.AltHoverPreviewQuery = a.altHoverPreviewQuery
		if a.shell != nil {
			v.DefaultPlateFormat = a.shell.DefaultPlateFormat
			v.DefaultExcessPct = a.shell.DefaultExcessPct
		}
		if a.scrollToStepID != "" && pane.ID == a.shell.ActivePaneID {
			v.ScrollToStepID = a.scrollToStepID
			a.scrollToStepID = ""
		}
		v.PantryLocationMap = a.buildPantryLocationMap()
		v.PantryCompletionItems = a.buildPantryMentionItems()
		v.OnOpenVaultLink = func(relPath string) {
			resolved := strings.TrimSpace(relPath)
			if a.shell != nil && resolved != "" {
				for _, f := range a.shell.VaultFiles {
					if f.RelPath == resolved {
						resolved = f.RelPath
						break
					}
					noExt := strings.TrimSuffix(f.RelPath, filepath.Ext(f.RelPath))
					base := strings.TrimSuffix(filepath.Base(f.RelPath), filepath.Ext(f.RelPath))
					if noExt == resolved || base == resolved || f.Title == resolved {
						resolved = f.RelPath
						break
					}
				}
			}
			a.openVaultFileInActivePane(resolved, "")
		}
		if tab.Mode == shell.ModeLab {
			v.Mode = asterdoc.ModeProtocol
			v.LabMode = true
			v.ReadOnly = false // Reserved execution slots & blank note areas stay interactive in Lab Mode!
		} else {
			v.Mode = asterdoc.ModeDesign
			v.LabMode = false
			v.ReadOnly = false
		}
		// Wire unified Semantic Command Bus (astercmd) for Slash menus, `+` buttons, and well photo linking
		cmdMode := astercmd.ModeEdit
		if v.LabMode {
			cmdMode = astercmd.ModeLab
		}
		regEntries := astercmd.DefaultRegistry().SlashEntries("top_level", cmdMode)
		slashItems := make([]asterdoc.SlashCommandItem, 0, len(regEntries))
		for _, re := range regEntries {
			slashItems = append(slashItems, asterdoc.SlashCommandItem{
				CommandID:   re.CommandID,
				Label:       re.Label,
				Detail:      re.Detail,
				Slash:       re.Slash,
				Kind:        re.Kind,
				Preset:      re.Preset,
				SearchTerms: re.SearchTerms,
			})
		}
		v.SlashItems = slashItems
		if a.shell != nil {
			var targets []string
			for _, f := range a.shell.VaultFiles {
				targets = append(targets, f.RelPath)
			}
			v.VaultCompletionTargets = targets
		}
		runSlashCmd := func(item asterdoc.SlashCommandItem, stepID string, insertOffset int) {
			if item.CommandID == "asset.embed" {
				paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent: mygo.FocusedWindow(),
					Title:  "选择要嵌入的图片或实验附件",
				})
				if pErr != nil || len(paths) == 0 {
					return
				}
				refPath := paths[0]
				if a.shell == nil || a.shell.AutoArchiveAssets {
					if rel, impErr := a.vault.ImportAssetFile(paths[0]); impErr == nil {
						refPath = rel
					}
				}
				res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
					Mode: cmdMode,
					Operations: []astercmd.Operation{{
						CommandID: "asset.embed",
						Args:      map[string]any{"asset": refPath, "at_offset": insertOffset},
					}},
				})
				if res.OK {
					applyLiveSource(res.NextSource)
				}
				return
			}
			args := map[string]any{}
			if stepID != "" {
				args["step_id"] = stepID
			} else if insertOffset >= 0 {
				args["at_offset"] = insertOffset
			}
			if item.Kind != "" && item.CommandID == "block.insert" {
				args["kind"] = item.Kind
			}
			if item.Preset != "" && item.CommandID == "step.create" {
				args["preset"] = item.Preset
			}
			if item.CommandID == "doc.append_note" {
				args["text"] = "现场记录："
			}
			res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
				Mode:        cmdMode,
				PlateFormat: v.DefaultPlateFormat,
				ExcessPct:   v.DefaultExcessPct,
				Operations:  []astercmd.Operation{{CommandID: item.CommandID, Args: args}},
			})
			if res.OK {
				applyLiveSource(res.NextSource)
				if stepID == "" {
					v.RequestFocusTailProse()
				}
			} else if res.Error != nil {
				c.AddToast(ui.Toast{Title: res.Error.Message, Type: components.ToastWarning})
			}
		}
		v.OnExecuteSlash = runSlashCmd
		v.OnAttachPhotoToWell = func(plateID string, wells []string) {
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  fmt.Sprintf("为 %s (%s) 选择实验照片", plateID, strings.Join(wells, ",")),
			})
			if pErr != nil || len(paths) == 0 {
				return
			}
			refPath := paths[0]
			if a.shell == nil || a.shell.AutoArchiveAssets {
				if rel, impErr := a.vault.ImportAssetFile(paths[0]); impErr == nil {
					refPath = rel
				}
			}
			targetSpec := fmt.Sprintf("@%s:%s", plateID, strings.Join(wells, ","))
			res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
				Mode: cmdMode,
				Operations: []astercmd.Operation{{
					CommandID: "asset.embed",
					Args: map[string]any{
						"asset":   refPath,
						"targets": []string{targetSpec},
						"role":    "obs",
					},
				}},
			})
			if res.OK {
				applyLiveSource(res.NextSource)
				c.AddToast(ui.Toast{Title: fmt.Sprintf("已关联照片到 %s", targetSpec), Type: components.ToastSuccess})
			}
		}
		v.OnChange = func(nextSrc string) {
			if v.LabMode && nextSrc != ld.Source {
				// Pin original pre-mutation source and promote stage on first real Lab action.
				base, err := a.ensureExecutionStartedAndPinned(tab.FilePath, ld.Source)
				if err != nil {
					if a.shell != nil {
						a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
					}
					return
				}
				baseFM, _, _ := asterdoc.ScanFrontmatter(base)
				curFM, _, _ := asterdoc.ScanFrontmatter(nextSrc)
				if strings.TrimSpace(curFM.PlanSnapshot) == "" && strings.TrimSpace(baseFM.PlanSnapshot) != "" {
					nextSrc = asterdoc.SetFrontmatterPlanSnapshot(nextSrc, baseFM.PlanSnapshot)
				}
				if (curFM.Stage == "" || curFM.Stage == "planned") && baseFM.Stage == "in_progress" {
					nextSrc = asterdoc.SetFrontmatterMetadata(nextSrc, "", curFM.ScheduledDate, "in_progress")
				}
			}
			applyLiveSource(nextSrc)
		}
		v.OnAppendStepObservation = func(stepID, kind, content string) {
			if err := a.appendStepObservation(tab.FilePath, stepID, kind, content); err != nil && a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "记录观察失败：" + err.Error()})
			}
		}
		v.OnSetStepStatus = func(stepID string, status asterdoc.StepStatus) {
			if err := a.setStepStatus(tab.FilePath, stepID, status); err != nil && a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "更新步骤状态失败：" + err.Error()})
			}
		}
		v.OnInsertStepBlock = func(stepID string, afterIdx int, block map[string]any) {
			if next, err := asterdoc.InsertStepBlockInSource(ld.Source, stepID, afterIdx, block); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnUpdateStepBlock = func(stepID, blockID string, props map[string]any) {
			if next, err := asterdoc.UpdateStepBlockInSource(ld.Source, stepID, blockID, props); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnRemoveStepBlock = func(stepID, blockID string) {
			if next, err := asterdoc.RemoveStepBlockInSource(ld.Source, stepID, blockID); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnDuplicateBlock = func(stepID, blockID string) {
			if next, err := asterdoc.DuplicateStepBlockInSource(ld.Source, stepID, blockID); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnMoveStepBlock = func(stepID, blockID, dir string) {
			if next, err := asterdoc.MoveStepBlockInSource(ld.Source, stepID, blockID, dir); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnMoveStepBlockIndex = func(stepID, blockID string, toIndex int) {
			if next, err := asterdoc.MoveStepBlockToIndex(ld.Source, stepID, blockID, toIndex); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnImportAssetBytes = func(data []byte, origName string) (string, error) {
			return a.vault.ImportAssetBytes(data, origName)
		}
		v.OnImportPlateMatrixFile = func(targetTableID string) {
			if err := a.importPlateDataIntoDoc(tab.FilePath, targetTableID); err != nil {
				addPageToast("导入仪器数据失败："+err.Error(), components.ToastWarning)
			}
		}
		v.OnExportTidyCSV = func(onlyTableID string) {
			if err := a.exportDocumentTidyCSV(tab.FilePath, ld.Parsed, onlyTableID); err != nil {
				addPageToast("导出 Tidy CSV 失败："+err.Error(), components.ToastWarning)
			}
		}
		attachFilesToBlock := func(stepID, blockID, wellID string, paths []string) {
			if len(paths) == 0 {
				return
			}
			var existing []any
			if ld.Parsed != nil {
				for _, m := range ld.Parsed.Modules {
					if m.ID == blockID {
						if arr, ok := m.Data["items"].([]any); ok {
							existing = append(existing, arr...)
						}
					}
					if m.Kind == "step" && m.ID == stepID {
						if blks, ok := m.Data["blocks"].([]any); ok {
							for _, raw := range blks {
								if bm, ok := raw.(map[string]any); ok && fmt.Sprint(bm["id"]) == blockID {
									if arr, ok := bm["items"].([]any); ok {
										existing = append(existing, arr...)
									}
								}
							}
						}
					}
				}
			}
			wellCount := 0
			for _, raw := range existing {
				if wm, ok := raw.(map[string]any); ok && wellID != "" && strings.EqualFold(fmt.Sprint(wm["well_id"]), wellID) {
					wellCount++
				}
			}
			for _, picked := range paths {
				if strings.TrimSpace(picked) == "" {
					continue
				}
				refPath := picked
				if a.shell == nil || a.shell.AutoArchiveAssets {
					if rel, impErr := a.vault.ImportAssetFile(picked); impErr == nil {
						refPath = rel
					}
				}
				entry := map[string]any{
					"id":    fmt.Sprintf("att-%d", len(existing)+1),
					"label": filepath.Base(picked),
					"src":   refPath,
				}
				if wellID != "" {
					wellCount++
					entry["well_id"] = strings.ToUpper(strings.TrimSpace(wellID))
					entry["fov_index"] = wellCount
				}
				existing = append(existing, entry)
			}
			if stepID != "" {
				if next, uErr := asterdoc.UpdateStepBlockInSource(ld.Source, stepID, blockID, map[string]any{"items": existing}); uErr == nil {
					applyLiveSource(next)
				}
			} else if ld.Parsed != nil {
				if next, uErr := ld.Parsed.UpdateModule(blockID, map[string]any{"items": existing}); uErr == nil {
					applyLiveSource(next)
				}
			}
		}
		v.OnPickAttachmentFile = func(stepID, blockID string) {
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  "选择实验照片或原始附件",
			})
			if pErr == nil && len(paths) > 0 {
				attachFilesToBlock(stepID, blockID, "", paths)
			}
		}
		v.OnPickAttachmentForWell = func(stepID, blockID, wellID string) {
			title := "选择实验照片或原始附件"
			if wellID != "" {
				title = fmt.Sprintf("为 %s 选择实验照片或附件", wellID)
			}
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  title,
			})
			if pErr == nil && len(paths) > 0 {
				attachFilesToBlock(stepID, blockID, wellID, paths)
			}
		}
		v.OnAttachFilesForWell = func(stepID, blockID, wellID string, paths []string) {
			attachFilesToBlock(stepID, blockID, wellID, paths)
		}
		v.OnPickFigureFile = func(stepID, blockID string) {
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  "选择示意图或照片（PNG / JPG / SVG）",
			})
			if pErr != nil || len(paths) == 0 {
				return
			}
			picked := paths[0]
			refPath := picked
			if a.shell == nil || a.shell.AutoArchiveAssets {
				if rel, impErr := a.vault.ImportAssetFile(picked); impErr == nil {
					refPath = rel
				}
			}
			props := map[string]any{"src": refPath}
			if strings.EqualFold(filepath.Ext(picked), ".svg") {
				if raw, rErr := os.ReadFile(picked); rErr == nil && strings.Contains(string(raw), "<svg") {
					props["svg"] = string(raw)
				}
			}
			if stepID == "" && ld.Parsed != nil {
				if next, uErr := ld.Parsed.UpdateModule(blockID, props); uErr == nil {
					applyLiveSource(next)
				}
			} else if next, uErr := asterdoc.UpdateStepBlockInSource(ld.Source, stepID, blockID, props); uErr == nil {
				applyLiveSource(next)
			}
		}
		v.OnCopyImage = func(pngBytes []byte) error {
			if len(pngBytes) == 0 {
				return nil
			}
			return mygo.Clipboard.WriteImage(pngBytes)
		}
		v.OnSavePlateExport = func(defaultName, format string, data []byte) error {
			if len(data) == 0 {
				return nil
			}
			title := "导出组件文件"
			switch format {
			case "csv":
				title = "导出孔板 CSV 布局"
			case "png":
				title = "导出组件 PNG 图像"
			case "svg":
				title = "导出组件 SVG 矢量图"
			case "md":
				title = "导出组件 Markdown"
			}
			path, sErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:      mygo.FocusedWindow(),
				Title:       title,
				DefaultPath: defaultName,
			})
			if sErr == nil && path != "" {
				if wErr := os.WriteFile(path, data, 0o644); wErr != nil {
					return wErr
				}
				c.AddToast(ui.Toast{Title: "已导出：" + filepath.Base(path), Type: components.ToastSuccess})
			}
			return nil
		}
		v.OnLocatePantryCode = func(code string) {
			if a.tools == nil {
				a.tools = a.newToolsWorkspace()
			}
			a.tools.LocatePantryItem(code)
			if a.shell != nil {
				a.shell.OpenPantryTab()
			}
		}
		v.OnTimerAction = func(stepID, blockID, action string) {
			base, err := a.ensureExecutionStartedAndPinned(tab.FilePath, ld.Source)
			if err != nil {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
				}
				return
			}
			next, err := asterdoc.ApplyTimerActionInSource(base, stepID, blockID, action, time.Now())
			if err != nil {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "计时操作失败：" + err.Error()})
				}
				return
			}
			applyLiveSource(next)
		}

		// Sync unified Document Outline (plain chapters + orthogonal nested steps)
		if pane.ID == a.shell.ActivePaneID {
			docOutline := asterdoc.CachedParseDocumentOutline(ld.Source, doc)
			var outline []shell.OutlineItem
			for _, on := range docOutline {
				meta := ""
				if on.IsStep {
					if on.RunningTimers > 0 {
						meta = "计时中"
					} else if v.LabMode && on.ChecksTotal > 0 {
						if on.ChecksDone >= on.ChecksTotal {
							meta = "✓"
						} else {
							meta = fmt.Sprintf("%d/%d", on.ChecksDone, on.ChecksTotal)
						}
					}
				}
				outline = append(outline, shell.OutlineItem{
					ID:        on.ID,
					Title:     on.Title,
					IsStep:    on.IsStep,
					Number:    on.Number,
					Depth:     on.Depth,
					StepDepth: on.StepDepth,
					Meta:      meta,
					Active:    on.ID == a.designSelected,
				})
			}
			a.shell.OutlineSteps = outline
		}

		// Docked centered pure-icon toolbar rail on desktop/tablet so scrolled STEP headings never clip under it
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !mobileLayout {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("doc-ftb-rail").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.Justify(style.Center), style.Background(tok.Canvas)).Children(func() {
				v.RenderFloatingToolbar(tab.Mode == shell.ModeLab)
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		}

		ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			docScroll := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
			if mobileLayout && a.shell != nil {
				docScroll.TrackScroll(a.shell.MobileContentScrollState()).
					ScrollbarInsets(a.shell.MobileTopReserve(), 0, a.shell.MobileBottomReserve(), 0)
				a.shell.HandleMobilePullRefresh(docScroll)
			}
			padTop := float32(tok.Spacing16)
			if !mobileLayout {
				padTop = float32(tok.Spacing24)
			}
			padH := float32(tok.Spacing24)
			padBot := float32(tok.Spacing48)
			if mobileLayout && a.shell != nil {
				padTop = a.shell.MobileTopReserve() + float32(tok.Spacing4)
				padH = float32(tok.Spacing12) + 2
				padBot = a.shell.MobileBottomReserve() + float32(tok.Spacing8)
			}
			docScroll.Children(func() {
				// Readable line length adapts smoothly to viewport width (widens gently on 27"+ monitors)
				// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
				winW, _ := c.Size()
				paneW := docScroll.Bounds().W
				if paneW <= 0 {
					paneW = winW - float32(tok.Spacing48)*5
				}
				maxColW := float32(780)
				wideColW := float32(960)
				if winW >= 1800 {
					maxColW = 860
					wideColW = 1060
				}
				if doc != nil {
					for _, m := range doc.Modules {
						if m.Kind == "plate" || m.Kind == "data_table" {
							maxColW = wideColW
							break
						}
						if m.Kind == "step" {
							if blks, ok := m.Data["blocks"].([]any); ok {
								for _, raw := range blks {
									if bm, ok := raw.(map[string]any); ok {
										k := fmt.Sprint(bm["kind"])
										if k == "plate" || k == "data_table" {
											maxColW = wideColW
											break
										}
									}
								}
							}
						}
					}
				}
				sidenoteW := float32(tok.Spacing48)*4 + float32(tok.Spacing32)
				sidenoteGap := float32(tok.Spacing24)
				showSidenotes := !mobileLayout && asterdoc.HasFootnotes(ld.Source) && paneW >= 920
				v.ShowRightSidenotes = showSidenotes
				v.SidenoteWidth = sidenoteW
				outerMaxW := maxColW
				if showSidenotes {
					outerMaxW = maxColW + sidenoteW + sidenoteGap
					if paneW > 0 && outerMaxW > paneW-padH {
						outerMaxW = paneW - padH
					}
				}
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Padding(padTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.MaxWidth(outerMaxW), style.Padding(padTop, padH, padBot, padH), style.Gap(float32(tok.Spacing16))).Children(func() {
						// Clean unframed `# Title` (Obsidian/Notion borderless display heading)
						if tab.Mode == shell.ModeEdit {
							if a.liveTitleDrafts == nil {
								a.liveTitleDrafts = map[string]*string{}
							}
							tBuf := a.liveTitleDrafts[tab.FilePath]
							if tBuf == nil {
								s := docTitle
								tBuf = &s
								a.liveTitleDrafts[tab.FilePath] = tBuf
							}
							ti := asterdoc.BorderlessTextInput(tok, tBuf, float32(tok.TextPage), true, "输入实验名称…")
							if ti.Submitted() || (!ti.Focused() && strings.TrimSpace(*tBuf) != "" && strings.TrimSpace(*tBuf) != docTitle) {
								next := asterdoc.SetFrontmatterMetadata(ld.Source, strings.TrimSpace(*tBuf), docDate, docStatus)
								applyLiveSource(next)
							}
						} else {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(docTitle).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						}

						// Obsidian Properties: borderless soft gray card on Mobile (matching iOS Obsidian), quiet single-line strip on Desktop
						renderPropsFields := func() {
							// Date property
							if a.liveDateDrafts == nil {
								a.liveDateDrafts = map[string]*string{}
							}
							dBuf := a.liveDateDrafts[tab.FilePath]
							if dBuf == nil {
								s := docDate
								dBuf = &s
								a.liveDateDrafts[tab.FilePath] = dBuf
							}
							dateBadge := firstNonEmpty(docDate, "未排期")
							projFolders := append([]string{""}, a.vault.ProjectFolders()...)
							folderVal := folderRel
							statusLabels := map[string]string{
								"planned":     "计划中",
								"in_progress": "进行中",
								"completed":   "已完成",
							}
							sVal := docStatus

							propRow := func(icon *ui.SVG, label string, valueFn func()) {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4)*0.5, 0)).Children(func() {
									labelW := float32(tok.Spacing48) * 1.8
									if mobileLayout {
										labelW = float32(tok.Spacing48) * 1.35
									}
									// TODO(mygo 1.0): .Width(labelW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(labelW), style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(icon).Size(float32(tok.Spacing16)*0.9, float32(tok.Spacing16)*0.9).Style(style.TextColor(tok.TextMuted))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
									})
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(valueFn)
								})
							}

							if mobileLayout {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("实验属性").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
										propRow(lucide.Calendar(), "日期", func() {
											if tab.Mode == shell.ModeEdit {
												dt := asterdoc.BorderlessTextInput(tok, dBuf, float32(tok.TextBody), false, "YYYY-MM-DD").
													FontFeatures("tnum")
												if dt.Submitted() || (!dt.Focused() && strings.TrimSpace(*dBuf) != docDate) {
													rawDate := strings.TrimSpace(*dBuf)
													if rawDate == "" {
														next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, "", docStatus)
														applyLiveSource(next)
													} else if normDate := asterdoc.NormalizeDateYMD(rawDate); normDate != "" {
														*dBuf = normDate
														if normDate != docDate {
															next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, normDate, docStatus)
															applyLiveSource(next)
														}
													} else {
														*dBuf = docDate
													}
												}
											} else {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(dateBadge).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
											}
										})
										propRow(lucide.Folder(), "项目", func() {
											if tab.Mode == shell.ModeEdit {
												pSel := components.Select(&folderVal)
												asterdoc.StyleSelectQuiet(tok, pSel)
												pSel.Trigger.Children(func() {
													// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Text(folderLabel).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
												})
												pSel.Popup(func(panel ui.Element) {
													for _, pf := range projFolders {
														pf := pf
														lbl := firstNonEmpty(pf, "根目录")
														pSel.Item(pf).Children(func() {
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
														})
													}
												})
												if pSel.Trigger.Changed() && folderVal != folderRel {
													a.moveVaultFile(tab.FilePath, folderVal)
												}
											} else {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(folderLabel).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
											}
										})
										propRow(lucide.Tag(), "状态", func() {
											sSel := components.Select(&sVal)
											asterdoc.StyleSelectQuiet(tok, sSel)
											sSel.Trigger.Children(func() {
												components.Badge(statusLabels[sVal], components.BadgeOptions{Tone: components.BadgeAccent})
											})
											sSel.Popup(func(panel ui.Element) {
												for _, opt := range []string{"planned", "in_progress", "completed"} {
													opt := opt
													sSel.Item(opt).Children(func() {
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Text(statusLabels[opt]).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
													})
												}
											})
											if sSel.Trigger.Changed() && sVal != docStatus {
												next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, sVal)
												applyLiveSource(next)
											}
										})
									})
								})
								return
							}

							// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.Calendar()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.TextMuted))
									if tab.Mode == shell.ModeEdit {
										// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.9) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.9)).Children(func() {
											dt := asterdoc.BorderlessTextInput(tok, dBuf, float32(tok.TextMeta), false, "YYYY-MM-DD").
												FontFeatures("tnum")
											if dt.Submitted() || (!dt.Focused() && strings.TrimSpace(*dBuf) != docDate) {
												rawDate := strings.TrimSpace(*dBuf)
												if rawDate == "" {
													next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, "", docStatus)
													applyLiveSource(next)
												} else if normDate := asterdoc.NormalizeDateYMD(rawDate); normDate != "" {
													*dBuf = normDate
													if normDate != docDate {
														next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, normDate, docStatus)
														applyLiveSource(next)
													}
												} else {
													*dBuf = docDate
												}
											}
										})
									} else {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(dateBadge).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
									}
								})

								if tab.Mode == shell.ModeEdit {
									pSel := components.Select(&folderVal)
									asterdoc.StyleSelectQuiet(tok, pSel)
									pSel.Trigger.Children(func() {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Icon(lucide.Folder()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.TextMuted))
											// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(folderLabel).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
										})
									})
									pSel.Popup(func(panel ui.Element) {
										for _, pf := range projFolders {
											pf := pf
											lbl := firstNonEmpty(pf, "根目录")
											pSel.Item(pf).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
											})
										}
									})
									if pSel.Trigger.Changed() && folderVal != folderRel {
										a.moveVaultFile(tab.FilePath, folderVal)
									}
								} else {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(lucide.Folder()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.TextMuted))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(folderLabel).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
									})
								}

								sSel := components.Select(&sVal)
								asterdoc.StyleSelectQuiet(tok, sSel)
								sSel.Trigger.Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Box().Size(float32(tok.Spacing4)*1.5, float32(tok.Spacing4)*1.5).Style(style.Radius(float32(tok.ControlRadius)), style.Background(tok.Accent))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(statusLabels[sVal]).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent))
									})
								})
								sSel.Popup(func(panel ui.Element) {
									for _, opt := range []string{"planned", "in_progress", "completed"} {
										opt := opt
										sSel.Item(opt).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(statusLabels[opt]).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
										})
									}
								})
								if sSel.Trigger.Changed() && sVal != docStatus {
									next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, sVal)
									applyLiveSource(next)
								}
							})
							// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.45)))
						}
						renderPropsFields()

						// Render the single-source document body & step modules
						v.Render()

						// Deterministic Pure-Go Scientific Analysis Projection (CCK-8 / RT-qPCR ΔΔCq / Descriptive)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if summaries := a.cachedDocumentAnalysis(tab.FilePath, ld.Source, doc); len(summaries) > 0 {
							analOpen := ui.Local(c.Root(), "doc-analysis-open:"+pane.ID+":"+tab.ID, func() bool { return true })
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Key("doc-analysis-card:"+tab.FilePath).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								hdrBtn := ui.Row().Key("doc-analysis-hdr").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
								chev := lucide.ChevronRight()
								if *analOpen {
									chev = lucide.ChevronDown()
								}
								hdrBtn.Children(func() {
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(chev).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("读数自动汇总").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									ui.Spacer()
									components.Badge(fmt.Sprintf("%d 项统计", len(summaries)))
								})
								// TODO(mygo 1.0): this handler changes *analOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
								hdrBtn.OnClick(func() {
									*analOpen = !*analOpen
								})
								if *analOpen {
									for sIdx, sum := range summaries {
										sum := sum
										// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Key(fmt.Sprintf("sum-%d-%s", sIdx, sum.Kind)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
											// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(asterdoc.FormatDisplayText(sum.Title)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
												if sum.Control != "" {
													// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Text("对照："+asterdoc.FormatDisplayText(sum.Control)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
												}
												if sum.BlankN > 0 && sum.BlankMean != nil {
													// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Textf("空白本底 %s（%d 孔）", asterdoc.FormatSciStat(*sum.BlankMean), sum.BlankN).
														Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
												}
												if sum.ExcludedN > 0 {
													// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Textf("已剔除 %d 异常孔", sum.ExcludedN).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning), style.FontFeatures("tnum"))
												}
											})
											switch sum.Kind {
											case "cck8":
												if sum.CCK8 != nil {
													for _, g := range sum.CCK8.Groups {
														// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															lblEl := ui.Text(asterdoc.FormatDisplayText(g.Group)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
															if !mobileLayout {
																// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
																lblEl.MinWidth(160)
															}
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															ui.Textf("均值 %s ± %s（%d 复孔）", asterdoc.FormatSciStat(g.Mean), asterdoc.FormatSciStat(g.SD), g.N).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1))
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															ui.Textf("相对活力 %.1f%%", g.RelativeActivity*100).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
														})
													}
												}
											case "qpcr":
												if sum.QPCR != nil {
													for _, g := range sum.QPCR.Groups {
														// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															lblEl := ui.Text(asterdoc.FormatDisplayText(g.SampleID)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
															if !mobileLayout {
																// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
																lblEl.MinWidth(160)
															}
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															ui.Textf("ΔΔCq %.2f", g.DeltaDeltaCq).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1))
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															ui.Textf("相对表达 %.2f×", g.FoldChange).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
														})
													}
												}
											default:
												for _, g := range sum.Groups {
													// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														lblEl := ui.Text(asterdoc.FormatDisplayText(g.Group)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
														if !mobileLayout {
															// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
															lblEl.MinWidth(160)
														}
														repTxt := fmt.Sprintf("%d 复孔", g.TechReplicates)
														if g.BioSamples > 0 {
															repTxt = fmt.Sprintf("%d 复孔 · 独立 n=%d", g.TechReplicates, g.BioSamples)
														}
														statTxt := fmt.Sprintf("均值 %s ± %s（%s）", asterdoc.FormatSciStat(g.Mean), asterdoc.FormatSciStat(g.SD), repTxt)
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Text(statTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1))
														if g.BlankCorrMean != nil {
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															ui.Textf("扣空白 %s", asterdoc.FormatSciStat(*g.BlankCorrMean)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
														}
													})
												}
											}
										})
									}
								}
							})
						}

					})
				})
			})
			v.RenderPlateOverlay()
			a.renderPlateImportDialog(tab.FilePath)
		})
	})
}

// CaptureLabPhoto captures a lab photo via mobile camera (or test hook).
func (a *app) CaptureLabPhoto(ctx context.Context) (string, error) {
	if a != nil && a.capturePhotoFn != nil {
		return a.capturePhotoFn(ctx)
	}
	return CaptureLabPhoto(ctx)
}

// ShareFile opens the OS native share sheet for path (or test hook).
func (a *app) ShareFile(path, text string) error {
	if a != nil && a.shareFileFn != nil {
		return a.shareFileFn(path, text)
	}
	return ShareFile(path, text)
}

func (a *app) activeLiveViewForTab(tab shell.WorkspaceTab) *asterdoc.View {
	if a == nil || len(a.liveViews) == 0 {
		return nil
	}
	if a.shell != nil {
		if pane := a.shell.ActivePane(); pane != nil {
			if v := a.liveViews[pane.ID+"|"+tab.ID+"|"+tab.FilePath]; v != nil {
				return v
			}
		}
	}
	for k, v := range a.liveViews {
		if v == nil {
			continue
		}
		if (tab.ID != "" && strings.HasSuffix(k, "|"+tab.ID+"|"+tab.FilePath)) ||
			(tab.FilePath != "" && strings.HasSuffix(k, "|"+tab.FilePath)) {
			return v
		}
	}
	return nil
}

func mapMobileToolbarActionToAsterDoc(action string) (string, bool) {
	switch action {
	case "at_entity", "trigger_mention":
		return "trigger_mention", true
	case "slash_module", "trigger_slash":
		return "trigger_slash", true
	case "footnote", "add_footnote":
		return "add_footnote", true
	case "nl_structure", "trigger_nl":
		return "trigger_nl", true
	case "heading", "format_heading":
		return "format_heading", true
	case "bold", "format_bold":
		return "format_bold", true
	case "checklist", "format_checklist":
		return "format_checklist", true
	case "bullet_list", "format_bullet":
		return "format_bullet", true
	case "indent":
		return "indent", true
	case "outdent":
		return "outdent", true
	case "move_block_up":
		return "move_block_up", true
	case "move_block_down":
		return "move_block_down", true
	case "fold_block":
		return "fold_block", true
	case "cursor_left":
		return "cursor_left", true
	case "cursor_right":
		return "cursor_right", true
	default:
		return "", false
	}
}

func addPageToast(title string, tone string) {
	c := ui.Current()
	if c != nil && strings.TrimSpace(title) != "" {
		c.AddToast(ui.Toast{Title: title, Type: tone})
	}
}

func (a *app) handleMobileDocToolbarAction(curTab shell.WorkspaceTab, action string) {
	c := ui.Current()
	if a == nil || a.docStore == nil || a.vault == nil || strings.TrimSpace(curTab.FilePath) == "" {
		return
	}
	curLD, err := a.docStore.Open(curTab.FilePath)
	if err != nil {
		return
	}
	applyDoc := func(next string) {
		if next == curLD.Source {
			return
		}
		a.stageEmergencyDraft(curTab.FilePath, next, 0)
		_ = curLD.ApplyEdit(next)
		curLD.NotifySaved(a.vault, false)
		_, _, _ = a.snapshotDocFile(curTab.FilePath, "toolbar-edit", false)
		if a.vaultIndex != nil {
			a.vaultIndex.UpsertSource(curTab.FilePath, curLD.Source)
		}
		if a.liveEditorSynced != nil {
			a.liveEditorSynced[curTab.FilePath] = strings.ReplaceAll(curLD.Source, "\r\n", "\n")
		}
		a.lastCompanionKey = ""
		a.refreshVaultTreeAndCalendar()
		a.syncActiveDocCompanionState(curTab.FilePath, curLD.Source, curLD.Parsed)
	}

	if mapped, ok := mapMobileToolbarActionToAsterDoc(action); ok {
		if v := a.activeLiveViewForTab(curTab); v != nil {
			v.DispatchMobileAction(mapped)
			if a.shell != nil {
				// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
				a.shell.Invalidate()
			}
		}
		return
	}

	fm, _, _ := asterdoc.ScanFrontmatter(curLD.Source)
	docTitle := strings.TrimSpace(fm.Title)
	if docTitle == "" {
		docTitle = strings.TrimSuffix(filepath.Base(curTab.FilePath), ".asterml")
	}
	docDate := asterdoc.NormalizeDateYMD(fm.ScheduledDate)

	lastStepID := ""
	if curLD.Parsed != nil {
		for _, m := range curLD.Parsed.Modules {
			if m.Kind == "step" {
				lastStepID = m.ID
			}
		}
	}
	runMobileCmd := func(cmdID string, args map[string]any, toastTitle string) {
		var platFmt, excPct int
		if a.shell != nil {
			platFmt = a.shell.DefaultPlateFormat
			excPct = a.shell.DefaultExcessPct
		}
		res := astercmd.ExecuteBatch(curLD.Source, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations:  []astercmd.Operation{{CommandID: cmdID, Args: args}},
		})
		if res.OK {
			applyDoc(res.NextSource)
			addPageToast(toastTitle, components.ToastSuccess)
		} else if res.Error != nil {
			addPageToast(res.Error.Message, components.ToastWarning)
		}
	}

	switch action {
	case "undo":
		if a.shell != nil && a.shell.OnUndo != nil {
			a.shell.OnUndo()
		}
	case "redo":
		if a.shell != nil && a.shell.OnRedo != nil {
			a.shell.OnRedo()
		}
	case "add_step":
		runMobileCmd("step.create", map[string]any{"preset": "blank"}, "已添加空白步骤")
	case "add_checklist":
		args := map[string]any{"kind": "checklist"}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("block.insert", args, "已插入检查清单")
	case "add_param":
		args := map[string]any{"kind": "param_table"}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("block.insert", args, "已插入参数表")
	case "add_plate":
		platFmt := 12
		if a.shell != nil && a.shell.DefaultPlateFormat > 0 {
			platFmt = a.shell.DefaultPlateFormat
		}
		args := map[string]any{"format": platFmt}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("plate.create", args, "已插入孔板")
	case "camera_photo":
		a.importCameraPhotoIntoDoc(curTab, curLD, applyDoc)
	case "export_tidy_csv":
		if err := a.exportDocumentTidyCSV(curTab.FilePath, curLD.Parsed, ""); err != nil {
			addPageToast("导出 Tidy CSV 失败："+err.Error(), components.ToastWarning)
		}
	case "export_docx":
		if err := a.exportDocumentDocx(curTab.FilePath, curLD.Parsed); err != nil {
			addPageToast("导出 Word 失败："+err.Error(), components.ToastWarning)
		}
	case "import_plate_data":
		if err := a.importPlateDataIntoDoc(curTab.FilePath, ""); err != nil {
			addPageToast("导入孔板数据失败："+err.Error(), components.ToastWarning)
		}
	case "share_doc":
		if err := a.shareDocument(curTab.FilePath, curLD.Parsed); err != nil {
			addPageToast("分享实验文档失败："+err.Error(), components.ToastWarning)
		}
	case "open_timer", "timer":
		if a.shell != nil {
			a.shell.RightTab = 1
			a.shell.MobileDrawer = "outline"
		}
	case "source_mode":
		if a.shell != nil {
			if curTab.Mode == shell.ModeSource {
				a.shell.SetActiveTabMode(shell.ModeEdit)
			} else {
				a.shell.SetActiveTabMode(shell.ModeSource)
			}
		}
	case "copy_source":
		if c != nil {
			// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
			c.Services().WriteClipboard(curLD.Source)
			addPageToast("已复制 AsterML 原文", components.ToastSuccess)
		}
	case "export_pdf":
		if curLD.Parsed != nil {
			a.startDocumentPDFExport(docTitle, "", "", a.vault.Root, curLD.Parsed)
		}
	case "save_template":
		if tpl, tErr := a.vault.SaveAsTemplate(curTab.FilePath, docTitle); tErr == nil {
			a.refreshVaultTreeAndCalendar()
			addPageToast("已保存为模板："+tpl.Name, components.ToastSuccess)
		}
	case "duplicate":
		if dup, dErr := a.vault.DuplicateFile(curTab.FilePath, docDate); dErr == nil {
			a.refreshVaultTreeAndCalendar()
			if a.shell != nil {
				if pane := a.shell.ActivePane(); pane != nil {
					a.shell.OpenFileInPane(pane.ID, dup.RelPath, dup.Title, shell.ModeEdit, true)
				}
			}
		}
	case "delete":
		a.deleteVaultFile(curTab.FilePath)
	}
}

type photoRouteOption struct {
	Kind     string // "figure_slot" | "plate_embed" | "inline_embed"
	Label    string
	Detail   string
	ModuleID string
	StepID   string
	PlateID  string
}

type photoRouteRequest struct {
	open       bool
	asset      string
	rawAbs     string
	labPhotoID string
	tabPath    string
	options    []photoRouteOption
	applyDoc   func(string)
}

func sanitizeWikiAssetPath(relAsset string) string {
	clean := filepath.ToSlash(strings.TrimSpace(relAsset))
	clean = strings.ReplaceAll(clean, "[", "")
	clean = strings.ReplaceAll(clean, "]", "")
	clean = strings.ReplaceAll(clean, "|", "")
	clean = strings.ReplaceAll(clean, "\r", "")
	clean = strings.ReplaceAll(clean, "\n", "")
	clean = strings.TrimLeft(clean, "/")
	if clean == "" {
		return ""
	}
	if !strings.HasPrefix(clean, "./") {
		clean = "./" + clean
	}
	return clean
}

func isEmptyPlaceholderSVG(svg string) bool {
	s := strings.ToLower(strings.TrimSpace(svg))
	if s == "" {
		return true
	}
	for _, shape := range []string{"<path", "<rect", "<circle", "<ellipse", "<line", "<polyline", "<polygon", "<text", "<image"} {
		if strings.Contains(s, shape) {
			return false
		}
	}
	return true
}

func collectPhotoRouteOptions(doc *asterdoc.Document) []photoRouteOption {
	if doc == nil {
		return nil
	}
	var slots []photoRouteOption
	var plates []photoRouteOption
	inspectMod := func(kind, id, stepID, stepTitle string, data map[string]any) {
		switch kind {
		case "figure":
			src := strings.TrimSpace(fmt.Sprint(data["src"]))
			if src == "<nil>" {
				src = ""
			}
			svg := strings.TrimSpace(fmt.Sprint(data["svg"]))
			if svg == "<nil>" {
				svg = ""
			}
			if src == "" && isEmptyPlaceholderSVG(svg) && id != "" {
				title := strings.TrimSpace(fmt.Sprint(data["title"]))
				if title == "" || title == "<nil>" {
					title = "待拍照片槽位 (" + id + ")"
				}
				detail := "填入该照片槽位（figure@1）"
				if stepTitle != "" {
					detail = "步骤「" + stepTitle + "」照片槽位"
				}
				slots = append(slots, photoRouteOption{
					Kind:     "figure_slot",
					Label:    "填入照片槽位 · " + title,
					Detail:   detail,
					ModuleID: id,
					StepID:   stepID,
				})
			}
		case "plate":
			if id != "" {
				title := strings.TrimSpace(fmt.Sprint(data["title"]))
				if title == "" || title == "<nil>" {
					title = id
				}
				plates = append(plates, photoRouteOption{
					Kind:    "plate_embed",
					Label:   "以 ![[]] 嵌入并关联孔板 · " + title,
					Detail:  "插入 ![[...]]{@" + id + "}，可在卡片中再点选具体孔位",
					PlateID: id,
				})
			}
		}
	}
	for _, m := range doc.Modules {
		inspectMod(m.Kind, m.ID, "", "", m.Data)
		if m.Kind == "step" {
			stTitle := strings.TrimSpace(fmt.Sprint(m.Data["title"]))
			if stTitle == "<nil>" {
				stTitle = ""
			}
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok {
						inspectMod(
							strings.TrimSpace(fmt.Sprint(bm["kind"])),
							strings.TrimSpace(fmt.Sprint(bm["id"])),
							m.ID,
							stTitle,
							bm,
						)
					}
				}
			}
		}
	}
	out := make([]photoRouteOption, 0, len(slots)+len(plates)+1)
	out = append(out, slots...)
	out = append(out, plates...)
	if len(out) > 0 {
		out = append(out, photoRouteOption{
			Kind:   "inline_embed",
			Label:  "直接以 ![[]] 插入文档正文",
			Detail: "生成标准可关联图片卡片，不占用既有槽位",
		})
	}
	return out
}

func executePhotoRouteChoice(source string, mode astercmd.ExecMode, platFmt, excPct int, relAsset string, opt photoRouteOption) astercmd.BatchResult {
	safeAsset := sanitizeWikiAssetPath(relAsset)
	if safeAsset == "" {
		return astercmd.BatchResult{Error: &astercmd.CommandError{Code: "INVALID_ARGS", Message: "无效的照片路径"}}
	}
	switch opt.Kind {
	case "figure_slot":
		return astercmd.ExecuteBatch(source, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": opt.ModuleID,
					"step_id":   opt.StepID,
					"props": map[string]any{
						"src":     safeAsset,
						"svg":     "",
						"caption": "现场实验照片（原图已无损归档）",
					},
				},
			}},
		})
	default:
		atOff := -1
		if fnDoc := asterdoc.ParseFootnotes(source); fnDoc != nil && fnDoc.TrailingDefStart >= 0 {
			atOff = fnDoc.TrailingDefStart
			for atOff > 0 && (source[atOff-1] == '\n' || source[atOff-1] == '\r') {
				atOff--
			}
		}
		args := map[string]any{
			"asset":     safeAsset,
			"at_offset": atOff,
		}
		if opt.Kind == "plate_embed" && opt.PlateID != "" {
			args["targets"] = []string{opt.PlateID}
		}
		return astercmd.ExecuteBatch(source, astercmd.BatchRequest{
			Mode:        mode,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "asset.embed",
				Args:      args,
			}},
		})
	}
}

func (a *app) importCameraPhotoIntoDoc(curTab shell.WorkspaceTab, curLD *vault.LiveDocument, applyDoc func(string)) {
	if isMobileRuntime() && a.capturePhotoFn == nil {
		a.openSciCamera(curTab, curLD, applyDoc)
		return
	}
	photoPath, err := a.CaptureLabPhoto(context.Background())
	if errors.Is(err, errors.ErrUnsupported) {
		paths, dErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  mygo.FocusedWindow(),
			Title:   "选择实验拍照或显微照片",
			Filters: []mygo.FileFilter{{Name: "图像文件", Extensions: []string{"png", "jpg", "jpeg", "webp", "tif", "tiff"}}},
		})
		if dErr != nil || len(paths) == 0 {
			return
		}
		photoPath = paths[0]
		err = nil
	}
	if err != nil {
		addPageToast("拍照失败："+err.Error(), components.ToastWarning)
		return
	}
	if strings.TrimSpace(photoPath) == "" {
		return
	}
	relAsset, err := a.vault.ImportAssetFile(photoPath)
	if err != nil {
		addPageToast("导入照片原图失败："+err.Error(), components.ToastWarning)
		return
	}
	_, _ = a.generateAssetPreviewSidecar(relAsset)

	safeAsset := sanitizeWikiAssetPath(relAsset)
	var platFmt, excPct int
	if a.shell != nil {
		platFmt = a.shell.DefaultPlateFormat
		excPct = a.shell.DefaultExcessPct
	}
	opts := collectPhotoRouteOptions(curLD.Parsed)
	if len(opts) > 0 {
		a.pendingPhotoRoute = &photoRouteRequest{
			open:     true,
			asset:    safeAsset,
			tabPath:  curTab.FilePath,
			options:  opts,
			applyDoc: applyDoc,
		}
		return
	}

	res := executePhotoRouteChoice(curLD.Source, astercmd.ModeEdit, platFmt, excPct, safeAsset, photoRouteOption{Kind: "inline_embed"})
	if res.OK {
		applyDoc(res.NextSource)
		addPageToast("已无损归档照片并插入 ![[...]] 图片卡片", components.ToastSuccess)
	} else if res.Error != nil {
		addPageToast(res.Error.Message, components.ToastWarning)
	}
}

func (a *app) renderPhotoRouteSheet() {
	c := ui.Current()
	if a == nil || a.pendingPhotoRoute == nil || a.docStore == nil {
		return
	}
	req := a.pendingPhotoRoute
	tok := theme.GetTokens(c.Theme())
	mobile.Sheet(&req.open, mobile.SheetOptions{
		Detents:    []float32{0.50, 0.80},
		Background: &tok.Surface,
		Label:      "选择照片归档位置",
	}, func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("photo-route-sheet").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing24), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.IconBox(tok, lucide.Camera(), tok.Accent)
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("选择照片归档位置").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if req.rawAbs != "" {
					kit.Badge("无损 DNG", components.BadgeOptions{Tone: components.BadgeAccent})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					expBtn := ui.ButtonBase().Key("photo-route-export-raw").
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg)).
						Label("导出原片").
						OnClick(func() {
							a.shareLabFiles([]string{req.rawAbs}, req.labPhotoID)
						})
					theme.ApplyTactilePress(expBtn)
					expBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("导出原片").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent))
					})
				}
			})
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.Overflow(style.Clip)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, opt := range req.options {
					opt := opt
					if i > 0 {
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
					}
					// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					row := ui.ButtonBase().Key(fmt.Sprintf("photo-route-%d-%s-%s", i, opt.Kind, opt.ModuleID+opt.PlateID)).
						Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Justify(style.Start)).Label(opt.Label).
						OnClick(func() {
							ld, lErr := a.docStore.Open(req.tabPath)
							if lErr != nil || ld == nil {
								req.open = false
								return
							}
							var platFmt, excPct int
							if a.shell != nil {
								platFmt = a.shell.DefaultPlateFormat
								excPct = a.shell.DefaultExcessPct
							}
							res := executePhotoRouteChoice(ld.Source, astercmd.ModeEdit, platFmt, excPct, req.asset, opt)
							req.open = false
							if res.OK {
								if req.applyDoc != nil {
									req.applyDoc(res.NextSource)
								}
								mygo.Haptics.Success()
								addPageToast("已归档现场照片", components.ToastSuccess)
							} else if res.Error != nil {
								addPageToast(res.Error.Message, components.ToastWarning)
							}
						})
					theme.ApplyTactilePress(row)
					row.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(opt.Label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
							if opt.Detail != "" {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(opt.Detail).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							}
						})
					})
				}
			})
		})
	})
}

func (a *app) saveExportBytes(defaultName, title string, filter mygo.FileFilter, data []byte) (string, error) {
	if a != nil && a.saveExportFileFn != nil {
		return a.saveExportFileFn(defaultName, title, data)
	}
	home, _ := os.UserHomeDir()
	defPath := filepath.Join(home, defaultName)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.FocusedWindow(),
		Title:       title,
		DefaultPath: defPath,
		Filters:     []mygo.FileFilter{filter},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	if wErr := asterdoc.WriteFileAtomic(path, data); wErr != nil {
		return "", wErr
	}
	addPageToast("已导出："+filepath.Base(path), components.ToastSuccess)
	return path, nil
}

func docDisplayTitle(doc *asterdoc.Document, relPath string) string {
	if doc != nil {
		if fm, _, ok := asterdoc.ScanFrontmatter(doc.Source); ok && strings.TrimSpace(fm.Title) != "" {
			return strings.TrimSpace(fm.Title)
		}
	}
	base := strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath))
	if base == "" {
		return "AsterLab 实验记录"
	}
	return base
}

func sanitizeExportStem(name string) string {
	s := vault.SanitizeFileName(name)
	if s == "" {
		return "experiment"
	}
	return s
}

func (a *app) exportDocumentTidyCSV(relPath string, doc *asterdoc.Document, onlyTableID string) error {
	if doc == nil {
		return errors.New("文档尚未解析")
	}
	title := docDisplayTitle(doc, relPath)
	obs := buildTidyObservationsFromDoc(doc, title, onlyTableID)
	if len(obs) == 0 {
		return errors.New("当前无可导出的数值读数")
	}
	csvBytes, err := labio.ExportTidyCSV(obs, labio.TidyCSVOptions{IncludeUTF8BOM: true})
	if err != nil {
		return err
	}
	stem := sanitizeExportStem(title)
	dlgTitle := "导出 Tidy 长表 CSV"
	if tid := strings.TrimSpace(onlyTableID); tid != "" {
		stem += "-" + sanitizeExportStem(tid)
		dlgTitle = "导出单表 Tidy CSV"
	}
	_, err = a.saveExportBytes(stem+"-tidy.csv", dlgTitle, mygo.FileFilter{Name: "CSV", Extensions: []string{"csv"}}, csvBytes)
	return err
}

func (a *app) exportDocumentDocx(relPath string, doc *asterdoc.Document) error {
	if doc == nil {
		return errors.New("文档尚未解析")
	}
	title := docDisplayTitle(doc, relPath)
	vaultRoot := ""
	if a != nil && a.vault != nil {
		vaultRoot = a.vault.Root
	}
	docxDoc := buildDocxDocumentFromAsterDoc(doc, title, vaultRoot)
	docxBytes, err := labio.ExportDocx(docxDoc)
	if err != nil {
		return err
	}
	_, err = a.saveExportBytes(sanitizeExportStem(title)+".docx", "导出 Word 实验报告 (.docx)", mygo.FileFilter{Name: "Word 文档", Extensions: []string{"docx"}}, docxBytes)
	return err
}

type plateImportTargetMode string

const (
	plateImportModeCreate       plateImportTargetMode = "create"
	plateImportModeFill         plateImportTargetMode = "fill"
	plateImportIndependentPlate                       = "__independent__"
)

type plateBindingOption struct {
	ID     string
	Title  string
	Format int
}

type existingTableOption struct {
	ID           string
	Title        string
	StepID       string
	ContainerRef string
	RowCount     int
	PlannedEmpty bool
	Data         map[string]any
}

type ImportIntent string

const (
	ImportIntentActualReadings   ImportIntent = "actual_readings"
	ImportIntentPlannedStructure ImportIntent = "planned_structure"
)

type ImportColumnMapping struct {
	SourceColumn string
	TargetKey    string
	TargetLabel  string
	Unit         string
	ValueKind    string // "number" | "text" | "categorical"
}

type ImportMetadataConflict struct {
	Well          string
	Field         string // "group" | "sample_id" | "timepoint" | "replicate" | "role"
	PlannedValue  string
	ImportedValue string
	PlannedRole   string
}

type ImportOverwriteConflict struct {
	Identity  string
	PlateID   string
	Well      string
	SampleID  string
	Timepoint string
	Replicate string
	Metric    string
	OldValue  string
	NewValue  string
}

type plateImportDraft struct {
	Open                   bool
	RelPath                string
	PreviewDocHash         string
	RawBytes               []byte
	SourceName             string
	SourceSHA256           string
	Parsed                 *labio.PlateImportResult
	Preview                labio.PlateImportPreview
	Plates                 []plateBindingOption
	SelectedPlate          string
	ExistingTables         []existingTableOption
	TargetMode             plateImportTargetMode
	TargetTableID          string
	TableTitle             string
	ColumnMappings         []ImportColumnMapping
	Timepoint              string
	Intent                 ImportIntent
	Conflicts              []ImportMetadataConflict
	ConflictResolution     string // "" | "use_plan" | "use_imported"
	OverwriteConflicts     []ImportOverwriteConflict
	AllowOverwriteExisting bool
	DuplicateBatchID       string
	AllowDuplicateImport   bool
	RemeasurementCount     int
	AppendedTimepointCount int
	FillBlankCount         int
	NewRowCount            int
	ArchivedAssetRel       string
	IsLabMode              bool
	ErrorMsg               string
	DocChangedConcurrently bool
}

var (
	plateImportMu     sync.Mutex
	plateImportDrafts = map[*app]*plateImportDraft{}
)

func (a *app) currentPlateImportDraft() *plateImportDraft {
	if a == nil {
		return nil
	}
	plateImportMu.Lock()
	defer plateImportMu.Unlock()
	return plateImportDrafts[a]
}

func (a *app) setPlateImportDraft(d *plateImportDraft) {
	if a == nil {
		return
	}
	plateImportMu.Lock()
	defer plateImportMu.Unlock()
	if d == nil {
		delete(plateImportDrafts, a)
		return
	}
	plateImportDrafts[a] = d
}

func (a *app) isPathInLabMode(relPath string) bool {
	if a == nil || a.shell == nil {
		return false
	}
	if t := a.shell.ActiveTab(); t != nil && t.FilePath == relPath {
		return t.Mode == shell.ModeLab
	}
	return false
}

func (a *app) importPlateDataIntoDoc(relPath string, targetTableID string) error {
	c := ui.Current()
	if a == nil || a.docStore == nil {
		return errors.New("文档存储未就绪")
	}
	var picked string
	if a.openImportFileFn != nil {
		p, err := a.openImportFileFn("选择酶标仪读数文件 (CSV / TSV / XLSX)")
		if err != nil {
			return err
		}
		picked = p
	} else {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  mygo.FocusedWindow(),
			Title:   "选择酶标仪读数文件 (CSV / TSV / XLSX)",
			Filters: []mygo.FileFilter{{Name: "表格与酶标仪导出", Extensions: []string{"csv", "tsv", "txt", "xlsx"}}},
		})
		if err != nil {
			return err
		}
		if len(paths) > 0 {
			picked = paths[0]
		}
	}
	if strings.TrimSpace(picked) == "" {
		return nil
	}
	raw, err := os.ReadFile(picked)
	if err != nil {
		return err
	}
	draft, err := a.preparePlateImportDraft(relPath, raw, filepath.Base(picked), targetTableID, a.isPathInLabMode(relPath))
	if err != nil {
		return err
	}
	// Headless / test callers without a UI context commit immediately when unambiguous.
	if c == nil {
		nextSrc, err := a.commitPlateImportDraft(nil, draft)
		if err != nil {
			return err
		}
		if nextSrc != "" {
			addPageToast("已导入酶标仪矩阵并生成数据表", components.ToastSuccess)
		}
		return nil
	}
	draft.Open = true
	a.setPlateImportDraft(draft)
	if a.shell != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.shell.Invalidate()
	}
	return nil
}

func (a *app) importPlateMatrixBytesIntoDoc(relPath string, rawBytes []byte, sourceTitle string) (string, error) {
	draft, err := a.preparePlateImportDraft(relPath, rawBytes, sourceTitle, "", a.isPathInLabMode(relPath))
	if err != nil {
		return "", err
	}
	return a.commitPlateImportDraft(nil, draft)
}

func collectDocPlatesAndTables(doc *asterdoc.Document) ([]plateBindingOption, []existingTableOption) {
	var plates []plateBindingOption
	var tables []existingTableOption
	if doc == nil {
		return plates, tables
	}
	addPlate := func(id string, data map[string]any) {
		fmtVal := 96
		if n, ok := asFloat(data["format"]); ok && n > 0 {
			fmtVal = int(n)
		}
		plates = append(plates, plateBindingOption{
			ID:     id,
			Title:  firstNonEmpty(stringField(data, "title"), id),
			Format: fmtVal,
		})
	}
	addTable := func(id, stepID string, data map[string]any) {
		rows, _ := data["rows"].([]any)
		cols, _ := data["columns"].([]any)
		plannedEmpty := len(rows) == 0
		if !plannedEmpty {
			hasReading := false
			var numKeys []string
			for _, rc := range cols {
				if cm, ok := rc.(map[string]any); ok {
					vk := stringField(cm, "value_kind")
					k := stringField(cm, "key")
					if vk == "number" && !isTidyMetaColumnKey(k) {
						numKeys = append(numKeys, k)
					}
				}
			}
			if len(numKeys) == 0 {
				numKeys = []string{"value", "reading", "od450", "ct"}
			}
			for _, rr := range rows {
				rm, _ := rr.(map[string]any)
				if rm == nil {
					continue
				}
				for _, nk := range numKeys {
					if v, ok := rm[nk]; ok && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
						hasReading = true
						break
					}
				}
				if hasReading {
					break
				}
			}
			plannedEmpty = !hasReading
		}
		tables = append(tables, existingTableOption{
			ID:           id,
			Title:        firstNonEmpty(stringField(data, "title"), id),
			StepID:       stepID,
			ContainerRef: firstNonEmpty(stringField(data, "container_ref"), stringField(data, "plate_id")),
			RowCount:     len(rows),
			PlannedEmpty: plannedEmpty,
			Data:         data,
		})
	}
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			addPlate(m.ID, m.Data)
		case "data_table":
			addTable(m.ID, "", m.Data)
		case "step":
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					bm, _ := raw.(map[string]any)
					if bm == nil {
						continue
					}
					switch stringField(bm, "kind") {
					case "plate":
						addPlate(stringField(bm, "id"), bm)
					case "data_table":
						addTable(stringField(bm, "id"), m.ID, bm)
					}
				}
			}
		}
	}
	return plates, tables
}

func docSourceSHA256(src string) string {
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:])
}

func findExistingTableByID(tables []existingTableOption, id string) *existingTableOption {
	for i := range tables {
		if tables[i].ID == id {
			return &tables[i]
		}
	}
	return nil
}

func tableNumericColumns(tb *existingTableOption) []map[string]any {
	if tb == nil || tb.Data == nil {
		return nil
	}
	cols, _ := tb.Data["columns"].([]any)
	var out []map[string]any
	for _, rc := range cols {
		if cm, ok := rc.(map[string]any); ok {
			k := stringField(cm, "key")
			if stringField(cm, "value_kind") == "number" && !isTidyMetaColumnKey(k) {
				out = append(out, cm)
			}
		}
	}
	return out
}

func matchTargetNumericCol(numCols []map[string]any, orig, lbl, sanitizedKey string) (map[string]any, bool) {
	for _, cm := range numCols {
		ck := stringField(cm, "key")
		cl := stringField(cm, "label")
		if strings.EqualFold(ck, sanitizedKey) || strings.EqualFold(ck, lbl) || strings.EqualFold(ck, orig) ||
			(cl != "" && (strings.EqualFold(cl, lbl) || strings.EqualFold(cl, orig))) {
			return cm, true
		}
	}
	return nil, false
}

func buildColumnMappingsForTarget(parsedRes *labio.PlateImportResult, targetTable *existingTableOption, prev []ImportColumnMapping) []ImportColumnMapping {
	if parsedRes == nil {
		return nil
	}
	prevBySrc := map[string]ImportColumnMapping{}
	for _, p := range prev {
		prevBySrc[p.SourceColumn] = p
	}
	numCols := tableNumericColumns(targetTable)
	usedKeys := map[string]bool{
		"well": true, "group": true, "role": true, "timepoint": true, "replicate": true,
		"sample_id": true, "bio_replicate": true, "tech_replicate": true, "import_batch_id": true,
	}

	if parsedRes.FromLongTable && len(parsedRes.MetricColumns) > 0 {
		out := make([]ImportColumnMapping, 0, len(parsedRes.MetricColumns))
		for _, orig := range parsedRes.MetricColumns {
			lbl, parsedUnit := labio.ParseMetricHeaderUnit(orig)
			if parsedUnit == "" && parsedRes.MetricUnits != nil {
				parsedUnit = parsedRes.MetricUnits[orig]
			}
			k := sanitizeImportColKey(lbl)
			unit := parsedUnit
			vk := "number"

			if targetTable != nil {
				if len(parsedRes.MetricColumns) == 1 {
					switch len(numCols) {
					case 1:
						k = stringField(numCols[0], "key")
						lbl = firstNonEmpty(stringField(numCols[0], "label"), lbl)
						if unit == "" {
							unit = stringField(numCols[0], "unit")
						}
					default:
						if len(numCols) >= 2 {
							if matched, ok := matchTargetNumericCol(numCols, orig, lbl, k); ok {
								k = stringField(matched, "key")
								lbl = firstNonEmpty(stringField(matched, "label"), lbl)
								if unit == "" {
									unit = stringField(matched, "unit")
								}
							} else {
								// Never silently pick first numeric column when target has multiple numeric columns.
								k = ""
							}
						}
					}
				} else if len(numCols) > 0 {
					if matched, ok := matchTargetNumericCol(numCols, orig, lbl, k); ok {
						k = stringField(matched, "key")
						lbl = firstNonEmpty(stringField(matched, "label"), lbl)
						if unit == "" {
							unit = stringField(matched, "unit")
						}
					}
				}
			}

			if old, hasOld := prevBySrc[orig]; hasOld {
				if old.TargetLabel != "" {
					lbl = old.TargetLabel
				}
				if old.Unit != "" {
					unit = old.Unit
				}
				if old.ValueKind != "" {
					vk = old.ValueKind
				}
				if old.TargetKey != "" && (targetTable == nil || len(numCols) < 2) {
					k = old.TargetKey
				} else if old.TargetKey != "" && targetTable != nil {
					for _, nc := range numCols {
						if stringField(nc, "key") == old.TargetKey {
							k = old.TargetKey
							break
						}
					}
				}
			}
			if k != "" {
				baseK := k
				for n := 2; usedKeys[k]; n++ {
					k = fmt.Sprintf("%s_%d", baseK, n)
				}
				usedKeys[k] = true
			}
			out = append(out, ImportColumnMapping{
				SourceColumn: orig,
				TargetKey:    k,
				TargetLabel:  firstNonEmpty(lbl, orig),
				Unit:         unit,
				ValueKind:    vk,
			})
		}
		return out
	}

	// Single-metric matrix import
	k := "value"
	lbl := "测定读数"
	unit := ""
	vk := "number"
	if targetTable != nil {
		if len(numCols) == 1 {
			k = stringField(numCols[0], "key")
			lbl = firstNonEmpty(stringField(numCols[0], "label"), lbl)
			unit = stringField(numCols[0], "unit")
		} else if len(numCols) >= 2 {
			// Never silently pick first numeric column when target has multiple numeric columns.
			k = ""
		}
	}
	if old, hasOld := prevBySrc["value"]; hasOld {
		if old.TargetLabel != "" {
			lbl = old.TargetLabel
		}
		if old.Unit != "" {
			unit = old.Unit
		}
		if old.ValueKind != "" {
			vk = old.ValueKind
		}
		if old.TargetKey != "" {
			if targetTable == nil || len(numCols) < 2 {
				k = old.TargetKey
			} else {
				for _, nc := range numCols {
					if stringField(nc, "key") == old.TargetKey {
						k = old.TargetKey
						break
					}
				}
			}
		}
	}
	return []ImportColumnMapping{{
		SourceColumn: "value",
		TargetKey:    k,
		TargetLabel:  lbl,
		Unit:         unit,
		ValueKind:    vk,
	}}
}

func (a *app) preparePlateImportDraft(relPath string, rawBytes []byte, sourceName, targetTableID string, isLabMode bool) (*plateImportDraft, error) {
	if a == nil || a.docStore == nil || a.vault == nil {
		return nil, errors.New("vault doc store unavailable")
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(sourceName)), "."))
	var tabOpt labio.TabularOptions
	switch ext {
	case "csv", "tsv", "xlsx":
		tabOpt.Format = ext
	}
	parsedRes, err := labio.ImportPlateMatrix(rawBytes, labio.PlateImportOptions{TabularOptions: tabOpt})
	if err != nil {
		return nil, err
	}
	preview := labio.SummarizePlateImport(parsedRes)
	if preview.RowCount == 0 {
		return nil, errors.New("未识别到有效孔位读数")
	}

	normName := strings.TrimSpace(filepath.Base(sourceName))
	if normName == "" || normName == "." {
		normName = "plate_import"
	}
	if filepath.Ext(normName) == "" {
		fmtExt := preview.Format
		if fmtExt == "" {
			fmtExt = "csv"
		}
		normName += "." + fmtExt
	}
	sum := sha256.Sum256(rawBytes)
	shaHex := hex.EncodeToString(sum[:])

	plates, tables := collectDocPlatesAndTables(ld.Parsed)
	selectedPlate := ""
	switch len(plates) {
	case 0:
		selectedPlate = plateImportIndependentPlate
	case 1:
		selectedPlate = plates[0].ID
	default:
		// >= 2 plates: NEVER silently pick the first plate; require explicit selection!
		selectedPlate = ""
	}

	targetMode := plateImportModeCreate
	chosenTable := ""
	if strings.TrimSpace(targetTableID) != "" {
		tb := findExistingTableByID(tables, targetTableID)
		if tb == nil {
			return nil, fmt.Errorf("未找到目标数据表 %q", targetTableID)
		}
		targetMode = plateImportModeFill
		chosenTable = tb.ID
		if tb.ContainerRef != "" {
			selectedPlate = tb.ContainerRef
		}
	} else {
		for _, tb := range tables {
			if tb.PlannedEmpty {
				targetMode = plateImportModeFill
				chosenTable = tb.ID
				if tb.ContainerRef != "" {
					selectedPlate = tb.ContainerRef
				}
				break
			}
		}
	}

	tblTitle := "酶标仪导入读数"
	stemTitle := strings.TrimSuffix(normName, filepath.Ext(normName))
	if stemTitle != "" && stemTitle != "plate_import" {
		tblTitle = stemTitle + " 读数"
	}

	var targetTable *existingTableOption
	if targetMode == plateImportModeFill && chosenTable != "" {
		targetTable = findExistingTableByID(tables, chosenTable)
	}
	colMappings := buildColumnMappingsForTarget(parsedRes, targetTable, nil)

	sharedTP := ""
	tpMixed := false
	for _, w := range parsedRes.Ordered {
		if w.Timepoint == "" {
			continue
		}
		if sharedTP == "" {
			sharedTP = w.Timepoint
		} else if sharedTP != w.Timepoint {
			tpMixed = true
			break
		}
	}
	if tpMixed {
		sharedTP = ""
	}

	draft := &plateImportDraft{
		RelPath:        relPath,
		PreviewDocHash: docSourceSHA256(ld.Source),
		RawBytes:       append([]byte(nil), rawBytes...),
		SourceName:     normName,
		SourceSHA256:   shaHex,
		Parsed:         parsedRes,
		Preview:        preview,
		Plates:         plates,
		SelectedPlate:  selectedPlate,
		ExistingTables: tables,
		TargetMode:     targetMode,
		TargetTableID:  chosenTable,
		TableTitle:     tblTitle,
		ColumnMappings: colMappings,
		Timepoint:      sharedTP,
		Intent:         ImportIntentActualReadings,
		IsLabMode:      isLabMode,
	}
	refreshPlateImportAnalysis(draft, ld.Parsed)
	return draft, nil
}

func sanitizeImportColKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == '_' || r == '-' || r == ' ':
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		return "value"
	}
	return s
}

type platePlanLookup struct {
	groupNames      map[string]string
	groupRoles      map[string]string
	groupByLower    map[string]asterdoc.SciGroup
	plateTimepoints map[string]string
	plateSamples    map[string]map[string]string
	plateReps       map[string]map[string]int
	plateRoles      map[string]map[string]string
	graph           *asterdoc.SciGraph
}

func buildPlatePlanLookup(doc *asterdoc.Document) platePlanLookup {
	lk := platePlanLookup{
		groupNames:      map[string]string{},
		groupRoles:      map[string]string{},
		groupByLower:    map[string]asterdoc.SciGroup{},
		plateTimepoints: map[string]string{},
		plateSamples:    map[string]map[string]string{},
		plateReps:       map[string]map[string]int{},
		plateRoles:      map[string]map[string]string{},
	}
	if doc == nil {
		return lk
	}
	lk.graph = asterdoc.BuildSciGraph(doc)
	for _, g := range doc.GroupList() {
		lk.groupNames[g.ID] = firstNonEmpty(g.Name, g.ID)
		lk.groupRoles[g.ID] = g.Role
		sg := asterdoc.SciGroup{ID: g.ID, Name: firstNonEmpty(g.Name, g.ID), Role: g.Role}
		if g.ID != "" {
			lk.groupByLower[strings.ToLower(strings.TrimSpace(g.ID))] = sg
		}
		if g.Name != "" {
			lk.groupByLower[strings.ToLower(strings.TrimSpace(g.Name))] = sg
		}
	}
	recordPlate := func(id string, data map[string]any, pl *asterdoc.Plate) {
		if id == "" {
			return
		}
		lk.plateTimepoints[id] = stringField(data, "timepoint")
		if pl != nil {
			if lk.plateTimepoints[id] == "" {
				lk.plateTimepoints[id] = pl.Timepoint
			}
			if len(pl.Samples) > 0 {
				sm := map[string]string{}
				for w, s := range pl.Samples {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(s) != "" {
						sm[uw] = strings.TrimSpace(s)
					}
				}
				lk.plateSamples[id] = sm
			}
			if len(pl.Replicates) > 0 {
				rm := map[string]int{}
				for w, r := range pl.Replicates {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && r > 0 {
						rm[uw] = r
					}
				}
				lk.plateReps[id] = rm
			}
			if len(pl.Roles) > 0 {
				rlm := map[string]string{}
				for w, r := range pl.Roles {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(r) != "" {
						rlm[uw] = strings.TrimSpace(r)
					}
				}
				lk.plateRoles[id] = rlm
			}
		}
	}
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			recordPlate(m.ID, m.Data, m.Plate)
		case "step":
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok && stringField(bm, "kind") == "plate" {
						recordPlate(stringField(bm, "id"), bm, nil)
					}
				}
			}
		}
	}
	return lk
}

func (lk platePlanLookup) plannedWellMeta(plateID, well, effTP string, targetTable *existingTableOption) (planGroupID, planGroupName, planRole, planSampleID, planTP string, planRep int) {
	uw := strings.ToUpper(strings.TrimSpace(well))
	if plateID != "" && uw != "" {
		if lk.graph != nil {
			if u, ok := lk.graph.UnitByPlateWell[plateID+":"+uw]; ok {
				planGroupID = u.GroupID
				planGroupName = firstNonEmpty(u.GroupName, u.GroupID)
				planRole = firstNonEmpty(u.Role, lk.groupRoles[u.GroupID])
				if u.Blank {
					planRole = "blank"
				}
				planSampleID = u.SampleID
				planRep = u.RepIndex
			}
		}
		if sm := lk.plateSamples[plateID]; sm != nil && sm[uw] != "" && planSampleID == "" {
			planSampleID = sm[uw]
		}
		if rm := lk.plateReps[plateID]; rm != nil && rm[uw] > 0 {
			planRep = rm[uw]
		}
		if rlm := lk.plateRoles[plateID]; rlm != nil && rlm[uw] != "" {
			planRole = rlm[uw]
		}
		planTP = lk.plateTimepoints[plateID]
	}
	if targetTable != nil && targetTable.Data != nil && uw != "" {
		if rows, ok := targetTable.Data["rows"].([]any); ok {
			for _, rr := range rows {
				rm, _ := rr.(map[string]any)
				if rm == nil {
					continue
				}
				rw := strings.ToUpper(strings.TrimSpace(firstNonEmpty(stringField(rm, "well"), stringField(rm, "well_id"))))
				if rw != uw {
					continue
				}
				rtp := strings.TrimSpace(stringField(rm, "timepoint"))
				if rtp != "" && effTP != "" && !strings.EqualFold(rtp, effTP) {
					continue
				}
				if g := stringField(rm, "group"); g != "" && planGroupName == "" {
					planGroupName = g
					if sg, ok := lk.groupByLower[strings.ToLower(strings.TrimSpace(g))]; ok {
						planGroupID = sg.ID
						planGroupName = sg.Name
						if planRole == "" {
							planRole = sg.Role
						}
					}
				}
				if rl := stringField(rm, "role"); rl != "" && planRole == "" {
					planRole = rl
				}
				if s := firstNonEmpty(stringField(rm, "sample_id"), stringField(rm, "sample")); s != "" && planSampleID == "" {
					planSampleID = s
				}
				if rtp != "" && planTP == "" {
					planTP = rtp
				}
				if rp, ok := asFloat(firstNonEmpty(stringField(rm, "tech_replicate"), stringField(rm, "replicate"))); ok && rp > 0 && planRep == 0 {
					planRep = int(rp)
				}
				break
			}
		}
	}
	return
}

func inferStandardRoleFromGroupLabel(grp string) string {
	switch strings.ToLower(strings.TrimSpace(grp)) {
	case "control", "ctrl", "对照组", "对照":
		return "control"
	case "treatment", "trt", "treat", "给药组", "处理组":
		return "treatment"
	case "blank", "空白", "空白组":
		return "blank"
	case "vehicle", "溶剂对照", "溶媒对照":
		return "vehicle"
	case "positive_control", "pos", "阳性对照":
		return "positive_control"
	case "negative_control", "neg", "阴性对照":
		return "negative_control"
	case "standard", "std", "标准品":
		return "standard"
	case "ntc":
		return "ntc"
	}
	return ""
}

func existingTableBatches(data map[string]any) []map[string]any {
	if data == nil {
		return nil
	}
	var out []map[string]any
	if raw, ok := data["import_batches"].([]any); ok {
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				cp := map[string]any{}
				for k, v := range m {
					cp[k] = v
				}
				out = append(out, cp)
			}
		}
	}
	if len(out) == 0 {
		if legacySHA := stringField(data, "source_sha256"); legacySHA != "" {
			short := legacySHA
			if len(short) > 8 {
				short = short[:8]
			}
			rows, _ := data["rows"].([]any)
			b := map[string]any{
				"batch_id":      "batch-000-" + short,
				"source_asset":  stringField(data, "source_asset"),
				"source_name":   stringField(data, "source_name"),
				"source_sha256": legacySHA,
				"imported_at":   stringField(data, "imported_at"),
				"row_count":     len(rows),
			}
			if inst := stringField(data, "instrument"); inst != "" {
				b["instrument"] = inst
			}
			out = append(out, b)
		}
	}
	return out
}

func existingOverwriteHistory(data map[string]any) []map[string]any {
	if data == nil {
		return nil
	}
	var out []map[string]any
	if raw, ok := data["overwrite_history"].([]any); ok {
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				cp := map[string]any{}
				for k, v := range m {
					cp[k] = v
				}
				out = append(out, cp)
			}
		}
	}
	return out
}

func isPlateWellEmpty(w labio.PlateWellReading, fromLongTable bool) bool {
	if fromLongTable {
		return false
	}
	if w.Value != nil || w.Raw != "" {
		return false
	}
	for _, mr := range w.MetricRaws {
		if strings.TrimSpace(mr) != "" {
			return false
		}
	}
	return true
}

func rowCompositeIdentity(plateID string, row map[string]any) (well, sampleID, timepoint, replicate string) {
	well = strings.ToUpper(strings.TrimSpace(firstNonEmpty(stringField(row, "well"), stringField(row, "well_id"))))
	sampleID = strings.TrimSpace(firstNonEmpty(stringField(row, "sample_id"), stringField(row, "sample")))
	timepoint = strings.TrimSpace(firstNonEmpty(stringField(row, "timepoint"), stringField(row, "time")))
	tech := strings.TrimSpace(firstNonEmpty(stringField(row, "tech_replicate"), stringField(row, "technical_replicate"), stringField(row, "tech_rep"), stringField(row, "replicate"), stringField(row, "rep")))
	bio := strings.TrimSpace(firstNonEmpty(stringField(row, "bio_replicate"), stringField(row, "biological_replicate"), stringField(row, "bio_rep")))
	switch {
	case bio != "" && tech != "":
		replicate = "bio:" + bio + "/tech:" + tech
	case bio != "":
		replicate = "bio:" + bio
	default:
		replicate = tech
	}
	_ = plateID
	return well, sampleID, timepoint, replicate
}

func formatMeasurementIdentity(plateID, well, sampleID, timepoint, replicate, metricKey string) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s",
		strings.TrimSpace(plateID),
		strings.ToUpper(strings.TrimSpace(well)),
		strings.TrimSpace(sampleID),
		strings.TrimSpace(timepoint),
		strings.TrimSpace(replicate),
		strings.TrimSpace(metricKey),
	)
}

func isNonEmptyTableValue(v any) bool {
	if v == nil {
		return false
	}
	return strings.TrimSpace(fmt.Sprint(v)) != ""
}

type mergeRowsReport struct {
	MergedRows             []any
	OverwriteConflicts     []ImportOverwriteConflict
	OverwriteHistory       []map[string]any
	FillBlankCount         int
	AppendedTimepointCount int
	RemeasurementCount     int
	NewRowCount            int
}

func mergeImportedRowsByIdentity(
	plateID string,
	existingRowsRaw []any,
	existingOverwrites []map[string]any,
	importedRows []map[string]any,
	metricKeys []string,
	batchID string,
	recordedAt string,
	conflictResolution string,
	allowOverwrite bool,
) mergeRowsReport {
	rep := mergeRowsReport{
		MergedRows:       make([]any, 0, len(existingRowsRaw)+len(importedRows)),
		OverwriteHistory: append([]map[string]any(nil), existingOverwrites...),
	}
	metricSet := map[string]bool{}
	for _, mk := range metricKeys {
		if strings.TrimSpace(mk) != "" {
			metricSet[mk] = true
		}
	}

	for _, rr := range existingRowsRaw {
		if rm, ok := rr.(map[string]any); ok {
			cp := map[string]any{}
			for k, v := range rm {
				cp[k] = v
			}
			rep.MergedRows = append(rep.MergedRows, cp)
		}
	}

	metaOverrideOnConflict := map[string]bool{
		"group": true, "role": true, "sample_id": true, "timepoint": true,
		"replicate": true, "tech_replicate": true, "bio_replicate": true,
	}

	for _, ir := range importedRows {
		irWell, irSample, irTP, irRep := rowCompositeIdentity(plateID, ir)
		matchIdx := -1
		plannedSlot := false

		// Pass 1: exact composite measurement identity (plate_id + well + sample_id + timepoint + replicate)
		for idx, raw := range rep.MergedRows {
			dst, _ := raw.(map[string]any)
			if dst == nil {
				continue
			}
			dWell, dSample, dTP, dRep := rowCompositeIdentity(plateID, dst)
			if dWell == irWell &&
				strings.EqualFold(dSample, irSample) &&
				strings.EqualFold(dTP, irTP) &&
				dRep == irRep {
				matchIdx = idx
				break
			}
		}

		// Pass 2: planned unfilled slot for (plate_id, well) where blank metadata & blank metric cells allow filling in-place
		if matchIdx == -1 && irWell != "" {
			for idx, raw := range rep.MergedRows {
				dst, _ := raw.(map[string]any)
				if dst == nil {
					continue
				}
				dWell, dSample, dTP, dRep := rowCompositeIdentity(plateID, dst)
				if dWell != irWell {
					continue
				}
				sampleCompat := dSample == "" || irSample == "" || strings.EqualFold(dSample, irSample)
				tpCompat := dTP == "" || irTP == "" || strings.EqualFold(dTP, irTP)
				repCompat := dRep == "" || irRep == "" || dRep == irRep
				if !sampleCompat || !tpCompat || !repCompat {
					continue
				}
				allBlankForIncoming := true
				for mk := range metricSet {
					if isNonEmptyTableValue(ir[mk]) && isNonEmptyTableValue(dst[mk]) {
						allBlankForIncoming = false
						break
					}
				}
				if allBlankForIncoming {
					matchIdx = idx
					plannedSlot = true
					break
				}
			}
		}

		if matchIdx >= 0 {
			dst := rep.MergedRows[matchIdx].(map[string]any)
			dWell, dSample, dTP, dRep := rowCompositeIdentity(plateID, dst)
			effSample := firstNonEmpty(irSample, dSample)
			effTP := firstNonEmpty(irTP, dTP)
			effRep := firstNonEmpty(irRep, dRep)

			for k, v := range ir {
				if metricSet[k] {
					if !isNonEmptyTableValue(v) {
						continue
					}
					if !isNonEmptyTableValue(dst[k]) {
						dst[k] = v
						rep.FillBlankCount++
					} else {
						ident := formatMeasurementIdentity(plateID, irWell, effSample, effTP, effRep, k)
						oldStr := strings.TrimSpace(fmt.Sprint(dst[k]))
						newStr := strings.TrimSpace(fmt.Sprint(v))
						rep.OverwriteConflicts = append(rep.OverwriteConflicts, ImportOverwriteConflict{
							Identity:  ident,
							PlateID:   plateID,
							Well:      irWell,
							SampleID:  effSample,
							Timepoint: effTP,
							Replicate: effRep,
							Metric:    k,
							OldValue:  oldStr,
							NewValue:  newStr,
						})
						if allowOverwrite {
							rep.OverwriteHistory = append(rep.OverwriteHistory, map[string]any{
								"identity":    ident,
								"plate_id":    plateID,
								"well":        irWell,
								"sample_id":   effSample,
								"timepoint":   effTP,
								"replicate":   effRep,
								"metric":      k,
								"old_value":   dst[k],
								"new_value":   v,
								"batch_id":    batchID,
								"recorded_at": recordedAt,
							})
							dst[k] = v
						}
					}
					continue
				}
				if k == "import_batch_id" {
					if !isNonEmptyTableValue(dst[k]) {
						dst[k] = v
					}
					continue
				}
				if !isNonEmptyTableValue(dst[k]) {
					dst[k] = v
				} else if conflictResolution == "use_imported" && metaOverrideOnConflict[k] && isNonEmptyTableValue(v) {
					dst[k] = v
				}
			}
			_ = plannedSlot
			_ = dWell
			continue
		}

		// Appending a new row: classify whether it's a re-measurement (same timepoint), a new timepoint, or a brand-new well.
		seenSameTP := false
		seenDiffTP := false
		seenWellOrSample := false
		for _, raw := range rep.MergedRows {
			dst, _ := raw.(map[string]any)
			if dst == nil {
				continue
			}
			dWell, dSample, dTP, _ := rowCompositeIdentity(plateID, dst)
			if dWell == irWell || (irSample != "" && strings.EqualFold(dSample, irSample)) {
				seenWellOrSample = true
				if irTP != "" && dTP != "" {
					if strings.EqualFold(irTP, dTP) {
						seenSameTP = true
					} else {
						seenDiffTP = true
					}
				}
			}
		}
		switch {
		case seenSameTP:
			rep.RemeasurementCount++
		case seenDiffTP:
			rep.AppendedTimepointCount++
		case seenWellOrSample:
			rep.RemeasurementCount++
		default:
			rep.NewRowCount++
		}
		cp := map[string]any{}
		for k, v := range ir {
			cp[k] = v
		}
		rep.MergedRows = append(rep.MergedRows, cp)
	}
	return rep
}

func buildImportedRowsFromDraft(draft *plateImportDraft, doc *asterdoc.Document, targetTable *existingTableOption, batchID string) (rows []map[string]any, metaFlags [7]bool) {
	if draft == nil || draft.Parsed == nil {
		return nil, metaFlags
	}
	containerRef := strings.TrimSpace(draft.SelectedPlate)
	if containerRef == plateImportIndependentPlate {
		containerRef = ""
	}
	lk := buildPlatePlanLookup(doc)
	globalTP := strings.TrimSpace(draft.Timepoint)
	var hasSampleID, hasGroup, hasRole, hasTimepoint, hasReplicate, hasBioRep, hasTechRep bool

	for _, w := range draft.Parsed.Ordered {
		if isPlateWellEmpty(w, draft.Parsed.FromLongTable) {
			continue
		}
		well := strings.ToUpper(strings.TrimSpace(w.Coord))
		impTP := firstNonEmpty(strings.TrimSpace(w.Timepoint), globalTP)
		impRep := w.TechReplicate
		if impRep == 0 {
			impRep = w.Replicate
		}
		impRole := strings.TrimSpace(w.Role)
		impGroup := strings.TrimSpace(w.Group)
		impSample := strings.TrimSpace(w.SampleID)

		planGID, planGName, planRole, planSample, planTP, planRep := lk.plannedWellMeta(containerRef, well, impTP, targetTable)

		finalGroup := firstNonEmpty(impGroup, planGName)
		finalSample := firstNonEmpty(impSample, planSample)
		finalTP := firstNonEmpty(impTP, planTP)
		finalRep := impRep
		if finalRep == 0 {
			finalRep = planRep
		}
		finalRole := firstNonEmpty(impRole, planRole)

		switch draft.ConflictResolution {
		case "use_plan":
			finalGroup = firstNonEmpty(planGName, impGroup)
			finalSample = firstNonEmpty(planSample, impSample)
			finalTP = firstNonEmpty(planTP, impTP)
			if planRep > 0 {
				finalRep = planRep
			}
			finalRole = firstNonEmpty(planRole, impRole)
		case "use_imported":
			finalGroup = firstNonEmpty(impGroup, planGName)
			finalSample = firstNonEmpty(impSample, planSample)
			finalTP = firstNonEmpty(impTP, planTP)
			if impRep > 0 {
				finalRep = impRep
			}
			if impRole != "" {
				finalRole = impRole
			} else if impGroup != "" && (planGID != "" || planGName != "") &&
				!strings.EqualFold(impGroup, planGID) && !strings.EqualFold(impGroup, planGName) {
				// Imported group overrode planned group: NEVER carry over old planned role (e.g., control).
				if sg, ok := lk.groupByLower[strings.ToLower(impGroup)]; ok {
					finalRole = sg.Role
				} else {
					finalRole = inferStandardRoleFromGroupLabel(impGroup)
				}
			}
		default:
			if impGroup != "" && (planGID != "" || planGName != "") &&
				!strings.EqualFold(impGroup, planGID) && !strings.EqualFold(impGroup, planGName) {
				if sg, ok := lk.groupByLower[strings.ToLower(impGroup)]; ok && impRole == "" {
					finalRole = sg.Role
				} else if impRole == "" {
					finalRole = inferStandardRoleFromGroupLabel(impGroup)
				}
			}
		}

		row := map[string]any{
			"well": well,
		}
		if batchID != "" {
			row["import_batch_id"] = batchID
		}
		if finalSample != "" {
			row["sample_id"] = finalSample
			hasSampleID = true
		}
		if finalGroup != "" {
			row["group"] = finalGroup
			hasGroup = true
		}
		if finalRole != "" {
			row["role"] = finalRole
			hasRole = true
		}
		if finalTP != "" {
			row["timepoint"] = finalTP
			hasTimepoint = true
		}
		// P0-04: Only export bio_replicate when explicitly declared in imported data!
		if w.BioReplicate > 0 {
			row["bio_replicate"] = w.BioReplicate
			hasBioRep = true
		}
		if w.TechReplicate > 0 {
			row["tech_replicate"] = w.TechReplicate
			hasTechRep = true
		} else if finalRep > 0 {
			row["replicate"] = finalRep
			hasReplicate = true
		}

		if draft.Parsed.FromLongTable && len(w.MetricRaws) > 0 {
			for _, ms := range draft.ColumnMappings {
				tk := strings.TrimSpace(ms.TargetKey)
				if tk == "" {
					continue
				}
				if mv, ok := w.MetricValues[ms.SourceColumn]; ok && mv != nil {
					row[tk] = *mv
				} else if mr := strings.TrimSpace(w.MetricRaws[ms.SourceColumn]); mr != "" {
					row[tk] = mr
				}
			}
		} else if len(draft.ColumnMappings) > 0 {
			tk := strings.TrimSpace(draft.ColumnMappings[0].TargetKey)
			if tk != "" {
				if w.Value != nil {
					row[tk] = *w.Value
				} else if w.Raw != "" {
					row[tk] = w.Raw
				}
			}
		}
		rows = append(rows, row)
	}
	metaFlags = [7]bool{hasSampleID, hasGroup, hasRole, hasTimepoint, hasReplicate, hasBioRep, hasTechRep}
	return rows, metaFlags
}

func refreshPlateImportAnalysis(draft *plateImportDraft, doc *asterdoc.Document) {
	if draft == nil || draft.Parsed == nil {
		return
	}
	draft.Conflicts = nil
	draft.OverwriteConflicts = nil
	draft.DuplicateBatchID = ""
	draft.FillBlankCount = 0
	draft.AppendedTimepointCount = 0
	draft.RemeasurementCount = 0
	draft.NewRowCount = 0

	containerRef := strings.TrimSpace(draft.SelectedPlate)
	if containerRef == plateImportIndependentPlate {
		containerRef = ""
	}
	var targetTable *existingTableOption
	if draft.TargetMode == plateImportModeFill {
		targetTable = findExistingTableByID(draft.ExistingTables, draft.TargetTableID)
	}

	lk := buildPlatePlanLookup(doc)
	globalTP := strings.TrimSpace(draft.Timepoint)
	seenConflict := map[string]bool{}
	addConflict := func(well, field, plannedVal, importedVal, plannedRole string) {
		key := well + "\x00" + field
		if seenConflict[key] {
			return
		}
		seenConflict[key] = true
		draft.Conflicts = append(draft.Conflicts, ImportMetadataConflict{
			Well:          well,
			Field:         field,
			PlannedValue:  plannedVal,
			ImportedValue: importedVal,
			PlannedRole:   plannedRole,
		})
	}

	for _, w := range draft.Parsed.Ordered {
		if isPlateWellEmpty(w, draft.Parsed.FromLongTable) {
			continue
		}
		well := strings.ToUpper(strings.TrimSpace(w.Coord))
		effTP := firstNonEmpty(strings.TrimSpace(w.Timepoint), globalTP)
		effRep := w.TechReplicate
		if effRep == 0 {
			effRep = w.Replicate
		}
		planGID, planGName, planRole, planSample, planTP, planRep := lk.plannedWellMeta(containerRef, well, effTP, targetTable)

		if w.Group != "" && (planGName != "" || planGID != "") {
			if !strings.EqualFold(w.Group, planGName) && !strings.EqualFold(w.Group, planGID) {
				addConflict(well, "group", firstNonEmpty(planGName, planGID), w.Group, planRole)
			}
		}
		if w.SampleID != "" && planSample != "" && !strings.EqualFold(w.SampleID, planSample) {
			addConflict(well, "sample_id", planSample, w.SampleID, planRole)
		}
		if effTP != "" && planTP != "" && !strings.EqualFold(effTP, planTP) {
			addConflict(well, "timepoint", planTP, effTP, planRole)
		}
		if effRep > 0 && planRep > 0 && effRep != planRep {
			addConflict(well, "replicate", strconv.Itoa(planRep), strconv.Itoa(effRep), planRole)
		}
		if w.Role != "" && planRole != "" && !strings.EqualFold(w.Role, planRole) {
			addConflict(well, "role", planRole, w.Role, planRole)
		}
	}

	if targetTable != nil && targetTable.Data != nil {
		batches := existingTableBatches(targetTable.Data)
		for _, b := range batches {
			if strings.EqualFold(stringField(b, "source_sha256"), draft.SourceSHA256) && draft.SourceSHA256 != "" {
				draft.DuplicateBatchID = firstNonEmpty(stringField(b, "batch_id"), "batch-000")
				break
			}
		}

		metricKeys := make([]string, 0, len(draft.ColumnMappings))
		for _, m := range draft.ColumnMappings {
			if tk := strings.TrimSpace(m.TargetKey); tk != "" {
				metricKeys = append(metricKeys, tk)
			}
		}
		importedRows, _ := buildImportedRowsFromDraft(draft, doc, targetTable, "")
		existingRowsRaw, _ := targetTable.Data["rows"].([]any)
		plateID := firstNonEmpty(containerRef, targetTable.ContainerRef, stringField(targetTable.Data, "plate_id"))
		rep := mergeImportedRowsByIdentity(
			plateID,
			existingRowsRaw,
			existingOverwriteHistory(targetTable.Data),
			importedRows,
			metricKeys,
			"",
			"",
			draft.ConflictResolution,
			false,
		)
		draft.OverwriteConflicts = rep.OverwriteConflicts
		draft.FillBlankCount = rep.FillBlankCount
		draft.AppendedTimepointCount = rep.AppendedTimepointCount
		draft.RemeasurementCount = rep.RemeasurementCount
		draft.NewRowCount = rep.NewRowCount
	}
}

func (a *app) commitPlateImportDraft(draft *plateImportDraft) (string, error) {
	c := ui.Current()
	fail := func(err error) (string, error) {
		if draft != nil && err != nil {
			draft.ErrorMsg = err.Error()
		}
		return "", err
	}
	if a == nil || a.docStore == nil || a.vault == nil {
		return fail(errors.New("vault doc store unavailable"))
	}
	if draft == nil || draft.Parsed == nil {
		return fail(errors.New("导入草稿无效"))
	}
	if len(draft.Plates) >= 2 && strings.TrimSpace(draft.SelectedPlate) == "" {
		return fail(errors.New("文档包含多块孔板，请显式选择目标孔板或独立表"))
	}
	containerRef := strings.TrimSpace(draft.SelectedPlate)
	if containerRef == plateImportIndependentPlate {
		containerRef = ""
	}

	ld, err := a.docStore.Open(draft.RelPath)
	if err != nil {
		return fail(err)
	}

	// P0-01: Optimistic concurrency check against PreviewDocHash
	curDocHash := docSourceSHA256(ld.Source)
	if strings.TrimSpace(draft.PreviewDocHash) != "" && curDocHash != draft.PreviewDocHash {
		draft.DocChangedConcurrently = true
		return fail(errors.New("目标文档在预览后已被其他操作修改，已保留当前草稿，请刷新预览后重新确认导入"))
	}
	draft.DocChangedConcurrently = false

	// Refresh plates/tables from live document while preserving user target choice
	_, liveTables := collectDocPlatesAndTables(ld.Parsed)
	var targetTable *existingTableOption
	if draft.TargetMode == plateImportModeFill {
		targetTable = findExistingTableByID(liveTables, draft.TargetTableID)
		if targetTable == nil {
			return fail(fmt.Errorf("未找到目标数据表 %q", draft.TargetTableID))
		}
	}

	// P0-06: Decouple ADR-0003 plan_snapshot freeze from ModeEdit vs ModeLab via ImportIntent.
	isLabMode := draft.IsLabMode || a.isPathInLabMode(draft.RelPath)
	intent := draft.Intent
	if intent == "" {
		intent = ImportIntentActualReadings
	}
	if intent == ImportIntentPlannedStructure && isLabMode {
		return fail(errors.New("实验执行模式 (ModeLab) 下禁止写入计划结构，请切回编辑模式或选择导入实测读数"))
	}
	if intent == ImportIntentActualReadings && isLabMode && targetTable == nil {
		return fail(errors.New("实验执行模式下不可新建数据表结构，请先选择已有数据表或切回编辑模式"))
	}

	// P0-02: Validate per-column mappings (target key, uniqueness, UCUM unit, unit compatibility)
	if len(draft.ColumnMappings) == 0 {
		return fail(errors.New("缺少列映射配置"))
	}
	existingColByKey := map[string]map[string]any{}
	if targetTable != nil && targetTable.Data != nil {
		if cols, ok := targetTable.Data["columns"].([]any); ok {
			for _, rc := range cols {
				if cm, ok := rc.(map[string]any); ok {
					existingColByKey[stringField(cm, "key")] = cm
				}
			}
		}
	}
	seenTargetKeys := map[string]bool{}
	metricKeys := make([]string, 0, len(draft.ColumnMappings))
	for i := range draft.ColumnMappings {
		m := &draft.ColumnMappings[i]
		tk := strings.TrimSpace(m.TargetKey)
		if tk == "" {
			return fail(fmt.Errorf("目标数据表包含多列，请为导入列 %q 显式选择目标列", m.SourceColumn))
		}
		if isTidyMetaColumnKey(tk) {
			return fail(fmt.Errorf("目标列 %q 为保留元数据字段，不可作为指标列", tk))
		}
		if seenTargetKeys[tk] {
			return fail(fmt.Errorf("多个导入列重复映射到目标列 %q", tk))
		}
		seenTargetKeys[tk] = true
		vk := firstNonEmpty(strings.TrimSpace(m.ValueKind), "number")
		switch vk {
		case "number", "text", "categorical":
		default:
			return fail(fmt.Errorf("列 %q 的值类型 %q 无效", tk, vk))
		}
		m.ValueKind = vk
		if uErr := asterdoc.ValidateUCUMUnit(m.Unit); uErr != nil {
			return fail(fmt.Errorf("列 %q 单位无效：%w", tk, uErr))
		}
		if ec, exists := existingColByKey[tk]; exists {
			existUnit := strings.TrimSpace(stringField(ec, "unit"))
			wantUnit := strings.TrimSpace(m.Unit)
			if existUnit != "" && wantUnit != "" && !strings.EqualFold(existUnit, wantUnit) {
				return fail(fmt.Errorf("目标列 %q 已有单位 %q，与导入映射单位 %q 不一致", tk, existUnit, wantUnit))
			}
		}
		metricKeys = append(metricKeys, tk)
	}

	// P0-03 & P0-01: Re-run SciGraph conflict & merge checks against live document
	refreshPlateImportAnalysis(draft, ld.Parsed)
	if len(draft.Conflicts) > 0 && draft.ConflictResolution != "use_plan" && draft.ConflictResolution != "use_imported" {
		c0 := draft.Conflicts[0]
		return fail(fmt.Errorf("检测到 %d 项实验设计元数据冲突（如 %s %s: 计划=%q vs 导入=%q），请先选择「以实验计划为准」或「以导入文件为准」",
			len(draft.Conflicts), c0.Well, c0.Field, c0.PlannedValue, c0.ImportedValue))
	}
	if draft.DuplicateBatchID != "" && !draft.AllowDuplicateImport {
		short := draft.SourceSHA256
		if len(short) > 12 {
			short = short[:12]
		}
		return fail(fmt.Errorf("检测到重复导入：该文件 (%s...) 已在批次 %s 中导入，请确认是否为刻意重复导入", short, draft.DuplicateBatchID))
	}
	if len(draft.OverwriteConflicts) > 0 && !draft.AllowOverwriteExisting {
		o0 := draft.OverwriteConflicts[0]
		return fail(fmt.Errorf("默认合并仅填充空白单元格；覆盖已有非空读数（%s: %s=%s -> %s）需要显式确认 AllowOverwriteExisting",
			o0.Identity, o0.Metric, o0.OldValue, o0.NewValue))
	}

	// Step 5: Archive raw instrument file via vault.ImportAssetBytes into ./assets/
	assetRel := draft.ArchivedAssetRel
	if assetRel == "" {
		rel, impErr := a.vault.ImportAssetBytes(draft.RawBytes, draft.SourceName)
		if impErr != nil {
			return fail(fmt.Errorf("归档原始数据文件失败：%w", impErr))
		}
		assetRel = rel
		draft.ArchivedAssetRel = rel
	}
	if draft.SourceSHA256 == "" {
		sum := sha256.Sum256(draft.RawBytes)
		draft.SourceSHA256 = hex.EncodeToString(sum[:])
	}
	importedAt := time.Now().UTC().Format(time.RFC3339)

	// P0-05: Generate unique batch_id for this import batch
	var existingBatches []map[string]any
	if targetTable != nil {
		existingBatches = existingTableBatches(targetTable.Data)
	}
	usedBatchIDs := map[string]bool{}
	for _, b := range existingBatches {
		if bid := stringField(b, "batch_id"); bid != "" {
			usedBatchIDs[bid] = true
		}
	}
	shortSHA := draft.SourceSHA256
	if len(shortSHA) > 8 {
		shortSHA = shortSHA[:8]
	}
	batchIdx := len(existingBatches) + 1
	batchID := fmt.Sprintf("batch-%03d-%s", batchIdx, shortSHA)
	for usedBatchIDs[batchID] {
		batchIdx++
		batchID = fmt.Sprintf("batch-%03d-%s", batchIdx, shortSHA)
	}

	importedRows, metaFlags := buildImportedRowsFromDraft(draft, ld.Parsed, targetTable, batchID)
	if len(importedRows) == 0 {
		return fail(errors.New("未识别到有效孔位读数"))
	}
	hasSampleID, hasGroup, hasRole, hasTimepoint, hasReplicate, hasBioRep, hasTechRep := metaFlags[0], metaFlags[1], metaFlags[2], metaFlags[3], metaFlags[4], metaFlags[5], metaFlags[6]

	buildColumns := func(existingCols []any) []any {
		colList := make([]any, 0, len(existingCols)+8+len(draft.ColumnMappings))
		seen := map[string]int{}
		for _, rc := range existingCols {
			if cm, ok := rc.(map[string]any); ok {
				cp := map[string]any{}
				for k, v := range cm {
					cp[k] = v
				}
				ck := stringField(cp, "key")
				if ck != "" {
					seen[ck] = len(colList)
				}
				colList = append(colList, cp)
			}
		}
		ensureCol := func(key, label, valueKind, unit string) {
			if idx, ok := seen[key]; ok {
				if unit != "" {
					if cm, ok := colList[idx].(map[string]any); ok && stringField(cm, "unit") == "" {
						cm["unit"] = unit
					}
				}
				return
			}
			col := map[string]any{
				"key":        key,
				"label":      label,
				"value_kind": valueKind,
			}
			if unit != "" {
				col["unit"] = unit
			}
			seen[key] = len(colList)
			colList = append(colList, col)
		}
		ensureCol("well", "孔位", "text", "")
		if hasSampleID {
			ensureCol("sample_id", "样本", "text", "")
		}
		if hasGroup {
			ensureCol("group", "分组", "categorical", "")
		}
		if hasRole {
			ensureCol("role", "角色", "categorical", "")
		}
		if hasTimepoint {
			ensureCol("timepoint", "时间点", "text", "")
		}
		if hasBioRep {
			ensureCol("bio_replicate", "生物学重复", "number", "")
		}
		if hasTechRep {
			ensureCol("tech_replicate", "技术重复", "number", "")
		}
		if hasReplicate {
			ensureCol("replicate", "重复", "number", "")
		}
		ensureCol("import_batch_id", "导入批次", "text", "")
		for _, ms := range draft.ColumnMappings {
			ensureCol(strings.TrimSpace(ms.TargetKey), firstNonEmpty(strings.TrimSpace(ms.TargetLabel), ms.TargetKey), ms.ValueKind, strings.TrimSpace(ms.Unit))
		}
		return colList
	}

	newBatch := map[string]any{
		"batch_id":      batchID,
		"source_asset":  assetRel,
		"source_name":   draft.SourceName,
		"source_sha256": draft.SourceSHA256,
		"imported_at":   importedAt,
		"row_count":     len(importedRows),
	}
	if draft.Parsed.Instrument != "" {
		newBatch["instrument"] = draft.Parsed.Instrument
	}
	nextBatches := append(existingBatches, newBatch)
	batchesAny := make([]any, len(nextBatches))
	for i, b := range nextBatches {
		batchesAny[i] = b
	}

	var platFmt, excPct int
	if a.shell != nil {
		platFmt = a.shell.DefaultPlateFormat
		excPct = a.shell.DefaultExcessPct
	}

	baseSource := ld.Source
	// P0-06: Committing actual_readings MUST ALWAYS freeze plan_snapshot & promote stage,
	// regardless of whether the UI tab is in ModeEdit or ModeLab.
	if intent == ImportIntentActualReadings {
		pinned, pinErr := a.ensureExecutionStartedAndPinned(draft.RelPath, ld.Source)
		if pinErr != nil {
			return fail(pinErr)
		}
		baseSource = pinned
	}

	var res astercmd.BatchResult
	if targetTable != nil {
		existingCols, _ := targetTable.Data["columns"].([]any)
		mergedCols := buildColumns(existingCols)

		existingRowsRaw, _ := targetTable.Data["rows"].([]any)
		plateID := firstNonEmpty(containerRef, targetTable.ContainerRef, stringField(targetTable.Data, "plate_id"))
		mergeRep := mergeImportedRowsByIdentity(
			plateID,
			existingRowsRaw,
			existingOverwriteHistory(targetTable.Data),
			importedRows,
			metricKeys,
			batchID,
			importedAt,
			draft.ConflictResolution,
			draft.AllowOverwriteExisting,
		)

		updateProps := map[string]any{
			"columns":        mergedCols,
			"rows":           mergeRep.MergedRows,
			"source_asset":   assetRel,
			"source_name":    draft.SourceName,
			"source_sha256":  draft.SourceSHA256,
			"imported_at":    importedAt,
			"import_batches": batchesAny,
		}
		if len(mergeRep.OverwriteHistory) > 0 {
			owAny := make([]any, len(mergeRep.OverwriteHistory))
			for i, ow := range mergeRep.OverwriteHistory {
				owAny[i] = ow
			}
			updateProps["overwrite_history"] = owAny
		}
		if containerRef != "" {
			updateProps["container_ref"] = containerRef
		} else if len(draft.Plates) >= 2 {
			updateProps["container_ref"] = nil
		}
		if draft.Parsed.Instrument != "" {
			updateProps["instrument"] = draft.Parsed.Instrument
		}
		res = astercmd.ExecuteBatch(baseSource, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": targetTable.ID,
					"step_id":   targetTable.StepID,
					"props":     updateProps,
				},
			}},
		})
	} else {
		rowsAny := make([]any, len(importedRows))
		for i, r := range importedRows {
			rowsAny[i] = r
		}
		props := map[string]any{
			"columns":        buildColumns(nil),
			"rows":           rowsAny,
			"source_asset":   assetRel,
			"source_name":    draft.SourceName,
			"source_sha256":  draft.SourceSHA256,
			"imported_at":    importedAt,
			"import_batches": batchesAny,
		}
		if containerRef != "" {
			props["container_ref"] = containerRef
		}
		if draft.Parsed.Instrument != "" {
			props["instrument"] = draft.Parsed.Instrument
		}
		cmdMode := astercmd.ModeEdit
		if isLabMode {
			cmdMode = astercmd.ModeLab
		}
		res = astercmd.ExecuteBatch(baseSource, astercmd.BatchRequest{
			Mode:        cmdMode,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":  "data_table",
					"title": firstNonEmpty(strings.TrimSpace(draft.TableTitle), "酶标仪导入读数"),
					"props": props,
				},
			}},
		})
	}

	if !res.OK {
		if res.Error != nil {
			return fail(res.Error)
		}
		return fail(errors.New("导入数据表失败"))
	}

	// Step 7: Commit atomically; on save failure retain pending draft, do NOT show success toast, allow safe retry!
	takeEditSnap := intent == ImportIntentPlannedStructure && !isLabMode
	if err := a.commitDocumentEdit(draft.RelPath, res.NextSource, takeEditSnap); err != nil {
		return fail(err)
	}
	delete(a.cachedAssays, draft.RelPath)
	if ldAfter, openErr := a.docStore.Open(draft.RelPath); openErr == nil && ldAfter != nil {
		if ldAfter.Parsed != nil {
			_ = asterdoc.BuildSciGraph(ldAfter.Parsed)
		}
		a.syncActiveDocCompanionState(draft.RelPath, ldAfter.Source, ldAfter.Parsed)
	}
	a.setPlateImportDraft(nil)
	if c != nil {
		addPageToast("已导入仪器数据并归档原文件", components.ToastSuccess)
	}
	return res.NextSource, nil
}

func (a *app) renderPlateImportDialog(relPath string) {
	c := ui.Current()
	draft := a.currentPlateImportDraft()
	if draft == nil || !draft.Open || draft.RelPath != relPath {
		return
	}
	var curDoc *asterdoc.Document
	if a.docStore != nil {
		if ld, err := a.docStore.Open(relPath); err == nil && ld != nil {
			curDoc = ld.Parsed
		}
	}
	refreshAnalysis := func() {
		refreshPlateImportAnalysis(draft, curDoc)
	}

	tok := theme.GetTokens(c.Theme())
	open := draft.Open
	ui.Box().Key("plate-import-dlg:" + relPath).Children(func() {
		components.Dialog(&open, components.DialogOptions{Label: "导入仪器读数"}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 12).Padding(float32(tok.Spacing16)).Gap(float32(tok.Spacing12)).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.IconBox(tok, lucide.Table2(), tok.Accent)
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("导入仪器数据并归档溯源").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(draft.SourceName).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					})
					kit.Badge(strings.ToUpper(firstNonEmpty(draft.Preview.Format, "CSV")), components.BadgeOptions{Tone: components.BadgeNeutral})
				})

				// Step 2: Parse & Preview summary
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4))).Children(func() {
					summaryLine := fmt.Sprintf("识别 %d 行 · %d 孔位 · 列: %s",
						draft.Preview.RowCount, draft.Preview.WellCount, strings.Join(draft.Preview.Columns, ", "))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(summaryLine).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if draft.Preview.MissingCount > 0 || draft.Preview.OverflowCount > 0 || draft.Preview.ZeroCount > 0 {
						statLine := fmt.Sprintf("缺失 %d · 超量程 %d · 零值 %d",
							draft.Preview.MissingCount, draft.Preview.OverflowCount, draft.Preview.ZeroCount)
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(statLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if draft.TargetMode == plateImportModeFill && (draft.FillBlankCount > 0 || draft.AppendedTimepointCount > 0 || draft.RemeasurementCount > 0 || draft.NewRowCount > 0) {
						mergeLine := fmt.Sprintf("合并预判：填补空白 %d · 新时间点追加 %d · 复测追加 %d · 新增孔位 %d",
							draft.FillBlankCount, draft.AppendedTimepointCount, draft.RemeasurementCount, draft.NewRowCount)
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(mergeLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(draft.Parsed.Ordered) > 0 {
						var samples []string
						for _, w := range draft.Parsed.Ordered {
							if w.Value == nil && w.Raw == "" {
								continue
							}
							valDisp := w.Raw
							if w.Value != nil {
								valDisp = strconv.FormatFloat(*w.Value, 'g', -1, 64)
							}
							samples = append(samples, w.Coord+":"+valDisp)
							if len(samples) >= 4 {
								break
							}
						}
						if len(samples) > 0 {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("预览："+strings.Join(samples, "  ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						}
					}
				})

				// P0-06: Explicit ImportIntent selector
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("导入语义与快照边界 (ADR-0003)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						actualVar := components.ButtonOutline
						if draft.Intent == "" || draft.Intent == ImportIntentActualReadings {
							actualVar = components.ButtonSecondary
						}
						if components.Button("实测读数 (锁定计划快照)", actualVar).Clicked() {
							draft.Intent = ImportIntentActualReadings
							draft.ErrorMsg = ""
						}
						if !draft.IsLabMode {
							planVar := components.ButtonOutline
							if draft.Intent == ImportIntentPlannedStructure {
								planVar = components.ButtonSecondary
							}
							if components.Button("计划结构 (仅编辑模式)", planVar).Clicked() {
								draft.Intent = ImportIntentPlannedStructure
								draft.ErrorMsg = ""
							}
						}
					})
				})

				// Step 3: Explicit plate binding
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("目标孔板绑定").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch len(draft.Plates) {
					case 0:
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("当前文档暂无孔板模块，将作为独立数据表导入。").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					case 1:
						p := draft.Plates[0]
						pVal := draft.SelectedPlate
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						sel := components.Select(c.Key("imp-plate-1"), &pVal)
						sel.Trigger.Children(func() {
							lbl := "不绑定孔板（独立表）"
							if pVal == p.ID {
								lbl = fmt.Sprintf("自动绑定：%s (%d 孔)", p.Title, p.Format)
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
						})
						sel.Popup(func(pe ui.Element) {
							sel.Item(p.ID).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Textf("%s (%d 孔)", p.Title, p.Format).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
							})
							sel.Item(plateImportIndependentPlate).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("不绑定孔板（独立表）").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
							})
						})
						if sel.Trigger.Changed() {
							draft.SelectedPlate = pVal
							draft.ConflictResolution = ""
							refreshAnalysis()
						}
					default:
						pVal := draft.SelectedPlate
						sel := components.Select(c.Key("imp-plate-multi"), &pVal)
						sel.Trigger.Children(func() {
							lbl := "请选择目标孔板（必选）"
							if pVal == plateImportIndependentPlate {
								lbl = "不绑定孔板（独立表）"
							} else {
								for _, p := range draft.Plates {
									if p.ID == pVal {
										lbl = fmt.Sprintf("%s (%d 孔)", p.Title, p.Format)
										break
									}
								}
							}
							col := tok.Text
							if pVal == "" {
								col = tok.WarningText
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(col))
						})
						sel.Popup(func(pe ui.Element) {
							for _, p := range draft.Plates {
								p := p
								sel.Item(p.ID).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Textf("%s (%d 孔 · %s)", p.Title, p.Format, p.ID).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
								})
							}
							sel.Item(plateImportIndependentPlate).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("不绑定孔板（独立表）").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
							})
						})
						if sel.Trigger.Changed() {
							draft.SelectedPlate = pVal
							draft.ConflictResolution = ""
							draft.ErrorMsg = ""
							refreshAnalysis()
						}
					}
				})

				// Step 4: Fill existing planned data_table OR create new data_table
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("写入目标").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						if len(draft.ExistingTables) > 0 {
							fillVar := components.ButtonOutline
							if draft.TargetMode == plateImportModeFill {
								fillVar = components.ButtonSecondary
							}
							if components.Button("写入已有数据表", fillVar).Clicked() {
								draft.TargetMode = plateImportModeFill
								if draft.TargetTableID == "" {
									draft.TargetTableID = draft.ExistingTables[0].ID
								}
								draft.ColumnMappings = buildColumnMappingsForTarget(draft.Parsed, findExistingTableByID(draft.ExistingTables, draft.TargetTableID), draft.ColumnMappings)
								refreshAnalysis()
							}
						}
						newVar := components.ButtonOutline
						if draft.TargetMode == plateImportModeCreate {
							newVar = components.ButtonSecondary
						}
						if components.Button("创建新数据表", newVar).Clicked() {
							draft.TargetMode = plateImportModeCreate
							draft.ColumnMappings = buildColumnMappingsForTarget(draft.Parsed, nil, draft.ColumnMappings)
							refreshAnalysis()
						}
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if draft.TargetMode == plateImportModeFill && len(draft.ExistingTables) > 0 {
						tVal := draft.TargetTableID
						tSel := components.Select(c.Key("imp-target-tbl"), &tVal)
						tSel.Trigger.Children(func() {
							lbl := "选择已有数据表"
							for _, tb := range draft.ExistingTables {
								if tb.ID == tVal {
									stateLbl := fmt.Sprintf("已有 %d 行", tb.RowCount)
									if tb.PlannedEmpty {
										stateLbl = "计划空表"
									}
									lbl = fmt.Sprintf("%s (%s)", tb.Title, stateLbl)
									break
								}
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
						})
						tSel.Popup(func(pe ui.Element) {
							for _, tb := range draft.ExistingTables {
								tb := tb
								stateLbl := fmt.Sprintf("已有 %d 行", tb.RowCount)
								if tb.PlannedEmpty {
									stateLbl = "计划空表"
								}
								tSel.Item(tb.ID).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Textf("%s (%s · %s)", tb.Title, stateLbl, tb.ID).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
								})
							}
						})
						if tSel.Trigger.Changed() {
							draft.TargetTableID = tVal
							draft.ColumnMappings = buildColumnMappingsForTarget(draft.Parsed, findExistingTableByID(draft.ExistingTables, tVal), draft.ColumnMappings)
							refreshAnalysis()
						}
					} else {
						components.TextBox(&draft.TableTitle, components.TextBoxOptions{}).Placeholder("新数据表标题")
					}
				})

				// P0-02: Per-column metric/unit/value_kind mapping controls + global optional timepoint
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("逐列指标与单位映射 (UCUM)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Grow(1))
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.5)).Children(func() {
							components.TextBox(&draft.Timepoint, components.TextBoxOptions{}).Placeholder("全局时间点(可选)")
						})
					})
					var targetNumCols []map[string]any
					if draft.TargetMode == plateImportModeFill {
						targetNumCols = tableNumericColumns(findExistingTableByID(draft.ExistingTables, draft.TargetTableID))
					}
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for idx := range draft.ColumnMappings {
						idx := idx
						mp := &draft.ColumnMappings[idx]
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Key(fmt.Sprintf("imp-col-map:%d:%s", idx, mp.SourceColumn)).
							Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(mp.SourceColumn).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Width(float32(tok.Spacing48)*2.0), style.SingleLine(true), style.Ellipsis("…"))
							if draft.TargetMode == plateImportModeFill && len(targetNumCols) > 0 {
								kVal := mp.TargetKey
								kSel := components.Select(c.Key(fmt.Sprintf("imp-col-tgt:%d", idx)), &kVal)
								kSel.Trigger.Children(func() {
									lbl := "请选择目标列"
									col := tok.WarningText
									if kVal != "" {
										lbl = kVal
										col = tok.Text
										for _, nc := range targetNumCols {
											if stringField(nc, "key") == kVal {
												lbl = firstNonEmpty(stringField(nc, "label"), kVal)
												break
											}
										}
									}
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"))
								})
								kSel.Popup(func(pe ui.Element) {
									for _, nc := range targetNumCols {
										nk := stringField(nc, "key")
										nl := firstNonEmpty(stringField(nc, "label"), nk)
										nu := stringField(nc, "unit")
										disp := nl
										if nu != "" {
											disp += " [" + nu + "]"
										}
										kSel.Item(nk).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(disp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
										})
									}
									newKey := sanitizeImportColKey(mp.SourceColumn)
									kSel.Item(newKey).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text("新建列 ("+newKey+")").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									})
								})
								if kSel.Trigger.Changed() {
									mp.TargetKey = kVal
									for _, nc := range targetNumCols {
										if stringField(nc, "key") == kVal {
											if mp.Unit == "" {
												mp.Unit = stringField(nc, "unit")
											}
											mp.TargetLabel = firstNonEmpty(stringField(nc, "label"), mp.TargetLabel)
											break
										}
									}
									refreshAnalysis()
								}
							}
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								components.TextBox(&mp.TargetLabel, components.TextBoxOptions{}).Placeholder("指标名")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.7)).Children(func() {
								components.TextBox(&mp.Unit, components.TextBoxOptions{}).Placeholder("单位(如AU)")
							})
							vkVal := firstNonEmpty(mp.ValueKind, "number")
							vkSel := components.Select(c.Key(fmt.Sprintf("imp-col-vk:%d", idx)), &vkVal)
							vkSel.Trigger.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(vkVal).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
							vkSel.Popup(func(pe ui.Element) {
								for _, opt := range []string{"number", "text", "categorical"} {
									opt := opt
									vkSel.Item(opt).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(opt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
									})
								}
							})
							if vkSel.Trigger.Changed() {
								mp.ValueKind = vkVal
							}
						})
					}
				})

				// P0-03: SciGraph Metadata Conflict Resolution
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(draft.Conflicts) > 0 {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Warning), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("检测到 %d 项实验设计元数据冲突（请选择裁决方式）", len(draft.Conflicts)).
							Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.WarningText))
						limit := len(draft.Conflicts)
						if limit > 3 {
							limit = 3
						}
						for i := 0; i < limit; i++ {
							cf := draft.Conflicts[i]
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("· %s %s：计划=%q vs 导入=%q", cf.Well, cf.Field, cf.PlannedValue, cf.ImportedValue).
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						}
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							planBtnVar := components.ButtonOutline
							if draft.ConflictResolution == "use_plan" {
								planBtnVar = components.ButtonSecondary
							}
							if components.Button("以实验计划为准", planBtnVar).Clicked() {
								draft.ConflictResolution = "use_plan"
								draft.ErrorMsg = ""
								refreshAnalysis()
							}
							impBtnVar := components.ButtonOutline
							if draft.ConflictResolution == "use_imported" {
								impBtnVar = components.ButtonSecondary
							}
							if components.Button("以导入文件为准", impBtnVar).Clicked() {
								draft.ConflictResolution = "use_imported"
								draft.ErrorMsg = ""
								refreshAnalysis()
							}
						})
					})
				}

				// P0-01: Duplicate re-import & Overwrite confirmation gates
				if draft.DuplicateBatchID != "" {
					components.Checkbox(&draft.AllowDuplicateImport, fmt.Sprintf("检测到与批次 %s 相同 SHA-256 的文件，仍要重复导入", draft.DuplicateBatchID))
				}
				if len(draft.OverwriteConflicts) > 0 {
					components.Checkbox(&draft.AllowOverwriteExisting, fmt.Sprintf("允许覆盖 %d 个已有非空读数并记录覆盖审计历史", len(draft.OverwriteConflicts)))
				}

				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("原文件将归档至 ./assets/ 并写入批次 SHA-256 与导入时间戳。").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))

				if draft.ErrorMsg != "" {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, draft.ErrorMsg, "", nil)
				}

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button("取消", components.ButtonGhost).Clicked() {
						a.setPlateImportDraft(nil)
					}
					if draft.DocChangedConcurrently && components.Button("刷新文档状态", components.ButtonOutline).Clicked() {
						if ldNow, lErr := a.docStore.Open(draft.RelPath); lErr == nil && ldNow != nil {
							draft.PreviewDocHash = docSourceSHA256(ldNow.Source)
							draft.Plates, draft.ExistingTables = collectDocPlatesAndTables(ldNow.Parsed)
							draft.DocChangedConcurrently = false
							draft.ErrorMsg = ""
							curDoc = ldNow.Parsed
							refreshAnalysis()
						}
					}
					confirmLbl := "确认导入"
					if draft.ErrorMsg != "" {
						confirmLbl = "重试导入"
					}
					if components.Button(confirmLbl, components.ButtonPrimary).Clicked() {
						_, _ = a.commitPlateImportDraft(draft)
					}
				})
			})
		})
	})
	if !open {
		a.setPlateImportDraft(nil)
	}
}

func (a *app) shareDocument(relPath string, doc *asterdoc.Document) error {
	if a == nil || a.vault == nil || doc == nil {
		return errors.New("文档未就绪")
	}
	title := docDisplayTitle(doc, relPath)
	shareDir := filepath.Join(a.vault.Root, ".asterlab", "cache", "share")
	_ = os.MkdirAll(shareDir, 0o755)
	pdfPath := filepath.Join(shareDir, sanitizeExportStem(title)+".pdf")
	f, err := os.Create(pdfPath)
	exportBytesPath := ""
	exportFilter := mygo.FileFilter{Name: "PDF", Extensions: []string{"pdf"}}
	if err == nil {
		pdfErr := asterdoc.ExportDocumentPDF(f, doc, asterdoc.DocumentPDFOptions{
			Title:   title,
			BaseDir: a.vault.Root,
		})
		_ = f.Close()
		if pdfErr == nil {
			exportBytesPath = pdfPath
		} else {
			_ = os.Remove(pdfPath)
		}
	}
	if exportBytesPath == "" {
		// Fallback to sharing raw .asterml if headless environment has no CJK PDF font.
		asterPath := filepath.Join(shareDir, sanitizeExportStem(title)+".asterml")
		if wErr := asterdoc.WriteFileAtomic(asterPath, []byte(doc.Source)); wErr != nil {
			return wErr
		}
		exportBytesPath = asterPath
		exportFilter = mygo.FileFilter{Name: "AsterML", Extensions: []string{"asterml"}}
	}
	err = a.ShareFile(exportBytesPath, title)
	if errors.Is(err, errors.ErrUnsupported) {
		raw, rErr := os.ReadFile(exportBytesPath)
		if rErr != nil {
			return rErr
		}
		_, err = a.saveExportBytes(filepath.Base(exportBytesPath), "保存分享文件", exportFilter, raw)
		return err
	}
	return err
}

func isTidyMetaColumnKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "", "id", "plate_id", "well", "well_id", "sample", "sample_id", "group", "role",
		"timepoint", "time", "replicate", "rep", "bio_replicate", "biological_replicate",
		"bio_rep", "tech_replicate", "technical_replicate", "tech_rep", "replicate_kind",
		"import_batch_id", "excluded", "exclude_reason", "reason", "note", "qualifier":
		return true
	}
	return false
}

func classifyRawCellValue(rawVal any, hasVal bool) (val float64, status string, missing bool, rawStr string) {
	if !hasVal || rawVal == nil {
		return 0, "missing", true, ""
	}
	switch v := rawVal.(type) {
	case float64:
		if math.IsInf(v, 0) {
			return 0, "overflow", true, fmt.Sprint(v)
		}
		if math.IsNaN(v) {
			return 0, "missing", true, "NaN"
		}
		if v == 0 {
			return 0, "zero", false, "0"
		}
		return v, "ok", false, ""
	case float32:
		f := float64(v)
		if math.IsInf(f, 0) {
			return 0, "overflow", true, fmt.Sprint(v)
		}
		if math.IsNaN(f) {
			return 0, "missing", true, "NaN"
		}
		if f == 0 {
			return 0, "zero", false, "0"
		}
		return f, "ok", false, ""
	case int:
		if v == 0 {
			return 0, "zero", false, "0"
		}
		return float64(v), "ok", false, ""
	case int64:
		if v == 0 {
			return 0, "zero", false, "0"
		}
		return float64(v), "ok", false, ""
	default:
		s := strings.TrimSpace(fmt.Sprint(rawVal))
		if labio.IsOverflowValue(s) {
			return 0, "overflow", true, s
		}
		if labio.IsMissingValue(s) {
			return 0, "missing", true, s
		}
		if f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64); err == nil {
			if math.IsInf(f, 0) {
				return 0, "overflow", true, s
			}
			if math.IsNaN(f) {
				return 0, "missing", true, s
			}
			if f == 0 {
				return 0, "zero", false, "0"
			}
			return f, "ok", false, ""
		}
		return 0, "missing", true, s
	}
}

func buildTidyObservationsFromDoc(doc *asterdoc.Document, docTitle, onlyTableID string) []labio.TidyObservation {
	if doc == nil {
		return nil
	}
	groupNames := map[string]string{}
	groupRoles := map[string]string{}
	groupIndepN := map[string]int{}
	groupByLower := map[string]asterdoc.SciGroup{}
	for _, g := range doc.GroupList() {
		name := firstNonEmpty(g.Name, g.ID)
		groupNames[g.ID] = name
		groupRoles[g.ID] = g.Role
		sg := asterdoc.SciGroup{ID: g.ID, Name: name, Role: g.Role}
		if g.ID != "" {
			groupByLower[strings.ToLower(strings.TrimSpace(g.ID))] = sg
		}
		if g.Name != "" {
			groupByLower[strings.ToLower(strings.TrimSpace(g.Name))] = sg
		}
	}
	experimentalUnit := ""
	for _, m := range doc.Modules {
		switch m.Kind {
		case "experiment":
			if u := strings.TrimSpace(stringField(m.Data, "experimental_unit")); u != "" {
				experimentalUnit = u
			}
		case "group":
			if n, ok := asFloat(m.Data["independent_n"]); ok && n > 0 {
				if gid := stringField(m.Data, "id"); gid != "" {
					groupIndepN[gid] = int(n)
				}
			}
		case "group_table":
			if rows, ok := m.Data["rows"].([]any); ok {
				for _, rr := range rows {
					if rm, ok := rr.(map[string]any); ok {
						if n, ok := asFloat(rm["independent_n"]); ok && n > 0 {
							if gid := stringField(rm, "id"); gid != "" {
								groupIndepN[gid] = int(n)
							}
						}
					}
				}
			}
		}
	}
	graph := asterdoc.BuildSciGraph(doc)

	type plateMeta struct {
		plate          *asterdoc.Plate
		timepoint      string
		excludedSet    map[string]bool
		excludeReasons map[string]string
		samples        map[string]string
		replicates     map[string]int
		roles          map[string]string
		explicitBio    map[string]int // well -> explicit bio_replicate from plate layers/bio_replicates
		verifiedBio    map[string]int // groupID + "\x00" + unitKey -> 1-based bio replicate ONLY when backed by SciGraph experimental_unit + independent_n
	}
	platesByID := map[string]plateMeta{}
	recordPlate := func(id string, data map[string]any, pl *asterdoc.Plate) {
		if id == "" {
			return
		}
		pm := plateMeta{
			plate:          pl,
			timepoint:      stringField(data, "timepoint"),
			excludedSet:    map[string]bool{},
			excludeReasons: map[string]string{},
			samples:        map[string]string{},
			replicates:     map[string]int{},
			roles:          map[string]string{},
			explicitBio:    map[string]int{},
			verifiedBio:    map[string]int{},
		}
		if pl != nil {
			if pm.timepoint == "" {
				pm.timepoint = pl.Timepoint
			}
			for _, w := range pl.ExcludedWells {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					pm.excludedSet[uw] = true
				}
			}
			for w, s := range pl.Samples {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(s) != "" {
					pm.samples[uw] = strings.TrimSpace(s)
				}
			}
			for w, r := range pl.Replicates {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && r > 0 {
					pm.replicates[uw] = r
				}
			}
			for w, r := range pl.Roles {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(r) != "" {
					pm.roles[uw] = strings.TrimSpace(r)
				}
			}
		}
		if brMap, ok := data["bio_replicates"].(map[string]any); ok {
			for w, bv := range brMap {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					if n, ok := asFloat(bv); ok && n > 0 {
						pm.explicitBio[uw] = int(n)
					}
				}
			}
		}
		if layersMap, ok := data["layers"].(map[string]any); ok {
			if brLayer, ok := layersMap["bio_replicate"].(map[string]any); ok {
				for w, bv := range brLayer {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
						if n, ok := asFloat(bv); ok && n > 0 {
							pm.explicitBio[uw] = int(n)
						}
					}
				}
			}
		}
		if erMap, ok := data["exclude_reasons"].(map[string]any); ok {
			for w, rv := range erMap {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					if rStr := strings.TrimSpace(fmt.Sprint(rv)); rStr != "" && rStr != "<nil>" {
						pm.excludeReasons[uw] = rStr
					}
				}
			}
		}
		if ewRaw, ok := data["excluded_wells"].([]any); ok {
			for _, w := range ewRaw {
				if uw := strings.ToUpper(strings.TrimSpace(fmt.Sprint(w))); uw != "" {
					pm.excludedSet[uw] = true
				}
			}
		}
		// P0-04 Anti-pseudoreplication: NEVER auto-infer BioReplicate purely from distinct SampleIDs.
		// Populate verifiedBio ONLY when backed by a verified SciGraph experimental-unit relationship:
		// explicit experimental_unit + group independent_n > 0 matching distinct biological units in that group.
		if experimentalUnit != "" && graph != nil {
			wellsByGroup := map[string][]string{}
			for _, u := range graph.Units {
				if u.PlateID == id && !u.Blank && !u.Excluded && u.GroupID != "" {
					wellsByGroup[u.GroupID] = append(wellsByGroup[u.GroupID], u.WellID)
				}
			}
			expUnitLower := strings.ToLower(strings.TrimSpace(experimentalUnit))
			isWellUnit := expUnitLower == "well" || expUnitLower == "孔" || strings.Contains(expUnitLower, "单孔")
			for gid, wells := range wellsByGroup {
				indN := groupIndepN[gid]
				if indN <= 0 {
					continue
				}
				sort.Strings(wells)
				distinctUnits := make([]string, 0, len(wells))
				seenUnit := map[string]bool{}
				allHaveExplicitSample := true
				for _, w := range wells {
					sid := pm.samples[w]
					if sid == "" || strings.EqualFold(sid, w) {
						allHaveExplicitSample = false
						if isWellUnit {
							sid = w
						} else {
							continue
						}
					}
					if !seenUnit[sid] {
						seenUnit[sid] = true
						distinctUnits = append(distinctUnits, sid)
					}
				}
				if (allHaveExplicitSample || isWellUnit) && len(distinctUnits) == indN {
					for i, unitKey := range distinctUnits {
						pm.verifiedBio[gid+"\x00"+unitKey] = i + 1
					}
				}
			}
		}
		platesByID[id] = pm
	}

	var dataTables []map[string]any
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			recordPlate(m.ID, m.Data, m.Plate)
		case "data_table":
			dataTables = append(dataTables, m.Data)
		case "step":
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					bm, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					switch stringField(bm, "kind") {
					case "plate":
						recordPlate(stringField(bm, "id"), bm, nil)
					case "data_table":
						dataTables = append(dataTables, bm)
					}
				}
			}
		}
	}

	type tidyMetricCol struct {
		key      string
		label    string
		unit     string
		dataKind string
		formula  string
	}

	var out []labio.TidyObservation
	onlyID := strings.TrimSpace(onlyTableID)
	for _, dt := range dataTables {
		tableID := stringField(dt, "id")
		if onlyID != "" && tableID != onlyID {
			continue
		}

		// NEVER fall back to defaultPlateID / graph.PrimaryPlate().
		plateID := firstNonEmpty(stringField(dt, "container_ref"), stringField(dt, "plate_id"))
		if plateID == "" {
			if sr := stringField(dt, "source_ref"); strings.HasPrefix(sr, "@plate.") {
				plateID = strings.TrimPrefix(sr, "@plate.")
			}
		}
		pm, hasPlateMeta := platesByID[plateID]

		rows, _ := dt["rows"].([]any)
		var metricCols []tidyMetricCol
		seenMetricKeys := map[string]bool{}
		if cols, ok := dt["columns"].([]any); ok {
			for _, rc := range cols {
				cm, _ := rc.(map[string]any)
				if cm == nil {
					continue
				}
				k := stringField(cm, "key")
				if isTidyMetaColumnKey(k) {
					continue
				}
				vk := stringField(cm, "value_kind")
				switch vk {
				case "number":
					seenMetricKeys[k] = true
					dk := firstNonEmpty(stringField(cm, "data_kind"), "raw")
					metricCols = append(metricCols, tidyMetricCol{
						key:      k,
						label:    firstNonEmpty(stringField(cm, "label"), k),
						unit:     stringField(cm, "unit"),
						dataKind: dk,
					})
				case "formula":
					seenMetricKeys[k] = true
					metricCols = append(metricCols, tidyMetricCol{
						key:      k,
						label:    firstNonEmpty(stringField(cm, "label"), k),
						unit:     stringField(cm, "unit"),
						dataKind: "derived",
						formula:  stringField(cm, "formula"),
					})
				}
			}
		}
		if len(metricCols) == 0 {
			// Fallback: inspect undeclared numeric/overflow keys in deterministic sorted order.
			candKeys := map[string]bool{}
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					for k, v := range rm {
						if isTidyMetaColumnKey(k) || seenMetricKeys[k] {
							continue
						}
						if _, ok := asFloat(v); ok || labio.IsOverflowValue(fmt.Sprint(v)) {
							candKeys[k] = true
						}
					}
				}
			}
			sorted := make([]string, 0, len(candKeys))
			for k := range candKeys {
				sorted = append(sorted, k)
			}
			sort.Strings(sorted)
			for _, k := range sorted {
				lbl := k
				if len(sorted) == 1 && k == "value" {
					lbl = firstNonEmpty(stringField(dt, "title"), k)
				}
				metricCols = append(metricCols, tidyMetricCol{
					key:      k,
					label:    lbl,
					dataKind: "raw",
				})
			}
		}
		if len(metricCols) == 0 {
			metricCols = append(metricCols, tidyMetricCol{
				key:      "value",
				label:    firstNonEmpty(stringField(dt, "title"), "value"),
				dataKind: "raw",
			})
		}

		for _, rr := range rows {
			rm, _ := rr.(map[string]any)
			if rm == nil {
				continue
			}
			well := strings.ToUpper(strings.TrimSpace(firstNonEmpty(stringField(rm, "well"), stringField(rm, "well_id"))))
			var grp, groupID, unitGroupName, role, sampleID, excludeReason string
			var bioRep, techRep int
			var excluded bool

			if plateID != "" && well != "" {
				var unit asterdoc.SciUnit
				hasUnit := false
				if graph != nil {
					unit, hasUnit = graph.UnitByPlateWell[plateID+":"+well]
				}
				if hasUnit {
					groupID = unit.GroupID
					unitGroupName = firstNonEmpty(unit.GroupName, unit.GroupID)
					grp = unitGroupName
					role = groupRoles[unit.GroupID]
					if unit.Blank {
						role = "blank"
					}
					sampleID = unit.SampleID
					techRep = unit.RepIndex
					if unit.Excluded {
						excluded = true
					}
				}
				if hasPlateMeta {
					if pm.samples[well] != "" && sampleID == "" {
						sampleID = pm.samples[well]
					}
					if pm.replicates[well] > 0 {
						techRep = pm.replicates[well]
					}
					if pm.roles[well] != "" && role == "" {
						role = pm.roles[well]
					}
					if pm.excludedSet[well] {
						excluded = true
					}
					if r := pm.excludeReasons[well]; r != "" {
						excludeReason = r
					}
					if eb := pm.explicitBio[well]; eb > 0 {
						bioRep = eb
					} else {
						unitKey := sampleID
						if unitKey == "" {
							unitKey = well
						}
						if bi := pm.verifiedBio[groupID+"\x00"+unitKey]; bi > 0 {
							bioRep = bi
						}
					}
				}
			}

			if g := stringField(rm, "group"); g != "" {
				sameAsUnit := (groupID != "" && strings.EqualFold(g, groupID)) ||
					(unitGroupName != "" && strings.EqualFold(g, unitGroupName))
				if sameAsUnit {
					grp = unitGroupName
				} else if sg, ok := groupByLower[strings.ToLower(strings.TrimSpace(g))]; ok {
					grp = sg.Name
					role = sg.Role
				} else {
					// Row group overrides plate group without matching doc group: NEVER inherit stale unit role (e.g., control).
					grp = g
					role = ""
				}
			}
			if r := stringField(rm, "role"); r != "" {
				role = r
			}
			if sid := firstNonEmpty(stringField(rm, "sample_id"), stringField(rm, "sample")); sid != "" {
				sampleID = sid
			}
			// P0-04: NEVER auto-infer BioReplicate from distinct SampleIDs; only accept explicit declaration or verified SciGraph relationship.
			if br, ok := asFloat(firstNonEmpty(stringField(rm, "bio_replicate"), stringField(rm, "biological_replicate"), stringField(rm, "bio_rep"))); ok && br > 0 {
				bioRep = int(br)
			}

			if tr, ok := asFloat(firstNonEmpty(stringField(rm, "tech_replicate"), stringField(rm, "technical_replicate"), stringField(rm, "tech_rep"))); ok && tr > 0 {
				techRep = int(tr)
			} else if rv, ok := asFloat(firstNonEmpty(stringField(rm, "replicate"), stringField(rm, "rep"))); ok && rv > 0 {
				techRep = int(rv)
			}

			tp := firstNonEmpty(stringField(rm, "timepoint"), stringField(rm, "time"))
			if tp == "" && hasPlateMeta {
				tp = pm.timepoint
			}

			if exB, ok := rm["excluded"].(bool); ok && exB {
				excluded = true
			} else if exS := strings.ToLower(stringField(rm, "excluded")); exS == "true" || exS == "1" {
				excluded = true
			}
			if r := firstNonEmpty(stringField(rm, "exclude_reason"), stringField(rm, "reason")); r != "" {
				excludeReason = r
			}
			if excluded && excludeReason == "" {
				excludeReason = "excluded_well"
			}

			// Collect numeric variables for formula evaluation
			rowVars := map[string]float64{}
			for k, v := range rm {
				if num, ok := asFloat(v); ok && !math.IsNaN(num) && !math.IsInf(num, 0) {
					rowVars[k] = num
				}
			}

			for _, mc := range metricCols {
				var val float64
				var status, rawStr string
				var missing bool

				if mc.dataKind == "derived" && mc.formula != "" {
					if evalRes, evalErr := asterdoc.EvalFormula(mc.formula, rowVars); evalErr == nil && !math.IsNaN(evalRes) && !math.IsInf(evalRes, 0) {
						val = evalRes
						if val == 0 {
							status = "zero"
						} else {
							status = "ok"
						}
					} else {
						rawVal, hasVal := rm[mc.key]
						val, status, missing, rawStr = classifyRawCellValue(rawVal, hasVal)
					}
				} else {
					rawVal, hasVal := rm[mc.key]
					if !hasVal && mc.key == "value" && len(metricCols) == 1 {
						for _, alt := range []string{"value", "reading", "od450", "ct"} {
							if v, ok := rm[alt]; ok {
								rawVal, hasVal = v, true
								break
							}
						}
					}
					val, status, missing, rawStr = classifyRawCellValue(rawVal, hasVal)
				}

				if qual := strings.TrimSpace(stringField(rm, "qualifier")); qual != "" {
					if labio.IsOverflowValue(qual) {
						status = "overflow"
						missing = true
						if rawStr == "" {
							rawStr = qual
						}
					} else if labio.IsMissingValue(qual) {
						status = "missing"
						missing = true
						if rawStr == "" {
							rawStr = qual
						}
					}
				}

				repKind := "unclassified"
				switch {
				case bioRep > 0 && techRep > 0:
					repKind = "biological_and_technical"
				case bioRep > 0:
					repKind = "biological"
				case techRep > 0:
					repKind = "technical"
				}

				out = append(out, labio.TidyObservation{
					Experiment:    docTitle,
					TableID:       tableID,
					PlateID:       plateID,
					SampleID:      sampleID,
					Well:          well,
					Group:         grp,
					Role:          role,
					BioReplicate:  bioRep,
					TechReplicate: techRep,
					ReplicateKind: repKind,
					Replicate:     techRep,
					Timepoint:     tp,
					Metric:        mc.label,
					Value:         val,
					ValueStatus:   status,
					Missing:       missing,
					RawValue:      rawStr,
					Unit:          mc.unit,
					DataKind:      mc.dataKind,
					Excluded:      excluded,
					ExcludeReason: excludeReason,
				})
			}
		}
	}
	return out
}

func buildDocxDocumentFromAsterDoc(doc *asterdoc.Document, title, vaultRoot string) labio.DocxDocument {
	out := labio.DocxDocument{Title: title}
	if doc == nil {
		return out
	}
	if fm, _, ok := asterdoc.ScanFrontmatter(doc.Source); ok {
		if fm.ScheduledDate != "" {
			out.Metadata = append(out.Metadata, labio.DocxMetaKV{Key: "计划日期", Value: fm.ScheduledDate})
		}
		if fm.Stage != "" {
			out.Metadata = append(out.Metadata, labio.DocxMetaKV{Key: "阶段状态", Value: fm.Stage})
		}
	}
	fnDoc := asterdoc.ParseFootnotes(doc.Source)
	fnNumByID := map[string]int{}
	if fnDoc != nil {
		for _, e := range fnDoc.Entries {
			out.Footnotes = append(out.Footnotes, e.Body)
			fnNumByID[e.ID] = len(out.Footnotes)
		}
	}

	segs := asterdoc.SplitDocumentSegments(doc.Source, doc)
	var curSec *labio.DocxSection
	ensureSec := func() *labio.DocxSection {
		if curSec == nil {
			out.Sections = append(out.Sections, labio.DocxSection{Heading: "实验内容", Level: 1})
			curSec = &out.Sections[len(out.Sections)-1]
		}
		return curSec
	}
	for _, seg := range segs {
		switch seg.Kind {
		case asterdoc.SegmentProse:
			for _, ln := range strings.Split(seg.Text, "\n") {
				tr := strings.TrimSpace(ln)
				if tr == "" || strings.HasPrefix(tr, "[^") && strings.Contains(tr, "]:") {
					continue
				}
				if hs, isStep := asterdoc.ParseHeadingStepLine(tr); isStep {
					lvl := 1
					if hs.Level > 1 {
						lvl = 2
					}
					out.Sections = append(out.Sections, labio.DocxSection{Heading: hs.Title, Level: lvl})
					curSec = &out.Sections[len(out.Sections)-1]
					continue
				}
				if strings.HasPrefix(tr, "#") {
					lvl := len(tr) - len(strings.TrimLeft(tr, "#"))
					if lvl < 1 {
						lvl = 1
					} else if lvl > 3 {
						lvl = 3
					}
					heading := strings.TrimSpace(strings.TrimLeft(tr, "#"))
					if heading != "" {
						out.Sections = append(out.Sections, labio.DocxSection{Heading: heading, Level: lvl})
						curSec = &out.Sections[len(out.Sections)-1]
					}
					continue
				}
				sec := ensureSec()
				if strings.HasPrefix(tr, "- ") || strings.HasPrefix(tr, "* ") {
					sec.Bullets = append(sec.Bullets, strings.TrimSpace(tr[2:]))
					continue
				}
				var fnIDs []int
				for id, num := range fnNumByID {
					if strings.Contains(tr, "[^"+id+"]") {
						fnIDs = append(fnIDs, num)
					}
				}
				sec.Paragraphs = append(sec.Paragraphs, labio.DocxPara{Text: tr, FootnoteIDs: fnIDs})
			}
		case asterdoc.SegmentModule:
			if seg.Module == nil {
				continue
			}
			sec := ensureSec()
			appendModuleToDocxSection(sec, seg.Module.Kind, seg.Module.Data, seg.Module.Plate, vaultRoot)
		}
	}
	return out
}

func appendModuleToDocxSection(sec *labio.DocxSection, kind string, data map[string]any, plate *asterdoc.Plate, vaultRoot string) {
	switch kind {
	case "step":
		title := stringField(data, "title")
		if title != "" {
			sec.Paragraphs = append(sec.Paragraphs, labio.DocxPara{Text: title})
		}
		if blks, ok := data["blocks"].([]any); ok {
			for _, raw := range blks {
				if bm, ok := raw.(map[string]any); ok {
					appendModuleToDocxSection(sec, stringField(bm, "kind"), bm, nil, vaultRoot)
				}
			}
		}
	case "group_table":
		tbl := labio.DocxTable{Caption: stringField(data, "title"), Headers: []string{"组别", "角色", "条件", "样本量"}}
		if rows, ok := data["rows"].([]any); ok {
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					nStr := firstNonEmpty(fmt.Sprint(rm["independent_n"]), fmt.Sprint(rm["technical_repeats"]))
					if nStr == "<nil>" {
						nStr = ""
					}
					tbl.Rows = append(tbl.Rows, []string{stringField(rm, "name"), stringField(rm, "role"), stringField(rm, "condition"), nStr})
				}
			}
		}
		sec.Tables = append(sec.Tables, tbl)
	case "param_table":
		tbl := labio.DocxTable{Caption: stringField(data, "title"), Headers: []string{"参数", "设定值", "单位", "实测值"}}
		if rows, ok := data["rows"].([]any); ok {
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					tbl.Rows = append(tbl.Rows, []string{stringField(rm, "label"), stringField(rm, "value"), stringField(rm, "unit"), stringField(rm, "actual")})
				}
			}
		}
		sec.Tables = append(sec.Tables, tbl)
	case "data_table":
		var headers, keys []string
		if cols, ok := data["columns"].([]any); ok {
			for _, rc := range cols {
				if cm, ok := rc.(map[string]any); ok {
					keys = append(keys, stringField(cm, "key"))
					headers = append(headers, firstNonEmpty(stringField(cm, "label"), stringField(cm, "key")))
				}
			}
		}
		if len(headers) == 0 {
			headers = []string{"well", "value"}
			keys = []string{"well", "value"}
		}
		tbl := labio.DocxTable{Caption: stringField(data, "title"), Headers: headers}
		if rows, ok := data["rows"].([]any); ok {
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					rowVals := make([]string, len(keys))
					for i, k := range keys {
						rowVals[i] = stringField(rm, k)
					}
					tbl.Rows = append(tbl.Rows, rowVals)
				}
			}
		}
		sec.Tables = append(sec.Tables, tbl)
	case "plate":
		if plate != nil {
			tbl := labio.DocxTable{Caption: firstNonEmpty(plate.Title, fmt.Sprintf("%d 孔板布局", plate.Format)), Headers: []string{"组别", "分配孔位"}}
			for g, ws := range plate.Groups {
				tbl.Rows = append(tbl.Rows, []string{g, strings.Join(ws, ", ")})
			}
			if len(tbl.Rows) > 0 {
				sec.Tables = append(sec.Tables, tbl)
			}
		}
	case "figure":
		src := stringField(data, "src")
		capText := firstNonEmpty(stringField(data, "caption"), stringField(data, "title"))
		if src != "" && vaultRoot != "" && strings.EqualFold(filepath.Ext(src), ".png") {
			abs := filepath.Join(vaultRoot, filepath.FromSlash(strings.TrimPrefix(src, "./")))
			if b, err := os.ReadFile(abs); err == nil {
				sec.Figures = append(sec.Figures, labio.DocxFigure{Caption: capText, PNGBytes: b})
			}
		} else if capText != "" {
			sec.Paragraphs = append(sec.Paragraphs, labio.DocxPara{Text: "[附图] " + capText})
		}
	}
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func (a *app) renderPlanVsActualReviewView(

	tok theme.Tokens,
	tab shell.WorkspaceTab,
	ld *vault.LiveDocument,
	docTitle, docDate, docStatus string,
	applyLiveSource func(string),
) {
	now := time.Now()
	fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	var pinnedPlanDoc *asterdoc.Document
	if strings.TrimSpace(fm.PlanSnapshot) != "" {
		if snapSrc, ok := a.loadPinnedPlanSnapshot(tab.FilePath, fm.PlanSnapshot); ok {
			if pDoc, err := asterdoc.Parse(snapSrc); err == nil {
				pinnedPlanDoc = pDoc
			}
		}
	}
	rev := asterdoc.BuildPlanVsActualReview(ld.Parsed, pinnedPlanDoc, fm.PlanSnapshot, now)
	actualProj := rev.ActualProj

	ui.ScrollView().Key("review-scroll:"+tab.ID).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .MaxWidth(float32(tok.Spacing48) * 18) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.MaxWidth(float32(tok.Spacing48)*18), style.Padding(float32(tok.Spacing24)), style.Gap(float32(tok.Spacing16))).Children(func() {
				// 1. Header + Explicit Experiment Completion Action
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(docTitle).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						meta := "计划 vs 实际回顾"
						switch rev.SnapshotState {
						case asterdoc.PlanSnapshotLocked:
							meta += " · 原计划快照已锁定"
						case asterdoc.PlanSnapshotMissing:
							meta += " · 原计划快照缺失（无法对照初始计划）"
						default:
							meta += " · 尚未触发执行冻结（原计划不可用）"
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						repBtn := components.Button("导出报告 ▾", components.ButtonSecondary)
						components.MenuButton(repBtn, func(m *components.Menu) {
							if m.Item("导出 Tidy CSV（全部数据表）…").Chosen() && ld.Parsed != nil {
								if err := a.exportDocumentTidyCSV(tab.FilePath, ld.Parsed, ""); err != nil {
									addPageToast("导出 Tidy CSV 失败："+err.Error(), components.ToastWarning)
								}
							}
							if m.Item("导出 Word 报告 (.docx)…").Chosen() && ld.Parsed != nil {
								if err := a.exportDocumentDocx(tab.FilePath, ld.Parsed); err != nil {
									addPageToast("导出 Word 失败："+err.Error(), components.ToastWarning)
								}
							}
							if m.Item("导出 PDF 执行单…").Chosen() && ld.Parsed != nil {
								a.startDocumentPDFExport(docTitle, "", "", a.vault.Root, ld.Parsed)
							}
						})
						if docStatus != "completed" {
							if components.Button("✓ 标记实验完成", components.ButtonPrimary).Clicked() {
								next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, "completed")
								applyLiveSource(next)
							}
						} else {
							components.Badge("已完成", components.BadgeOptions{Tone: components.BadgeSuccess})
							if components.Button("重新打开执行", components.ButtonGhost).Clicked() {
								next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, "in_progress")
								applyLiveSource(next)
							}
						}
					})
				})

				if rev.SnapshotState == asterdoc.PlanSnapshotMissing {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning,
						"原计划快照缺失或损坏，以下仅展示当前方案与实际执行记录，不能替代初始计划对照。", "", nil)
				}

				// 2. Summary Strip (strictly separates Original Planned Start vs Current Planned Start vs Actual)
				doneSteps := 0
				for _, st := range actualProj.Steps {
					if st.Status == asterdoc.StepCompleted {
						doneSteps++
					}
				}
				origStartStr := "原计划不可用"
				if rev.SnapshotState == asterdoc.PlanSnapshotLocked {
					if !rev.OriginalPlannedStart.IsZero() {
						origStartStr = rev.OriginalPlannedStart.Format("2006-01-02 15:04")
					} else {
						origStartStr = "未排期"
					}
				}
				actualStartStr := "尚未开始"
				if !rev.ActualStart.IsZero() {
					actualStartStr = rev.ActualStart.Format("2006-01-02 15:04")
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing24))).Children(func() {
					renderMetric := func(lbl, val string) {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(val).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
						})
					}
					renderMetric("原计划开始", origStartStr)
					if !rev.CurrentPlannedStart.IsZero() && !rev.CurrentPlannedStart.Equal(rev.OriginalPlannedStart) {
						renderMetric("当前排期", rev.CurrentPlannedStart.Format("2006-01-02 15:04"))
					}
					renderMetric("实际开始", actualStartStr)
					renderMetric("步骤完成", fmt.Sprintf("%d / %d", doneSteps, len(actualProj.Steps)))
					renderMetric("现场观察", fmt.Sprintf("%d 条", len(actualProj.Observations)))
				})

				// 3. Step-by-Step Plan vs Actual Comparison (including renamed, added, deleted steps)
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, st := range rev.Steps {
					st := st
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Key("rev-step:"+st.StepID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							titleTxt := st.Number + " " + st.Title
							if st.Renamed && st.OriginalTitle != "" {
								titleTxt += fmt.Sprintf("（原名：%s）", st.OriginalTitle)
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(titleTxt).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
							if st.DeletedFromCurrent {
								components.Badge("原计划已删除", components.BadgeOptions{Tone: components.BadgeWarning})
							} else {
								if st.AddedAfterFreeze {
									components.Badge("执行中新增", components.BadgeOptions{Tone: components.BadgeNeutral})
								}
								stLbl := "待执行"
								stTone := components.BadgeNeutral
								switch st.Status {
								case asterdoc.StepCompleted:
									stLbl, stTone = "已完成", components.BadgeSuccess
								case asterdoc.StepInProgress:
									stLbl, stTone = "进行中", components.BadgeAccent
								case asterdoc.StepSkipped:
									stLbl, stTone = "已跳过", components.BadgeWarning
								}
								components.Badge(stLbl, components.BadgeOptions{Tone: stTone})
							}
						})

						// Planned vs Actual timestamps (never substitutes current plan for missing baseline)
						planTime := "原计划不可用"
						switch {
						case rev.SnapshotState != asterdoc.PlanSnapshotLocked:
							planTime = "原计划不可用"
						case st.AddedAfterFreeze:
							planTime = "执行中新增步骤"
						case st.HasOriginal && !st.OriginalPlannedAt.IsZero():
							planTime = st.OriginalPlannedAt.Format("01-02 15:04")
						case st.HasOriginal:
							planTime = "未排期"
						}
						actTime := "未记录"
						if st.DeletedFromCurrent {
							actTime = "已在当前方案中删除"
						} else if !st.ActualAt.IsZero() {
							actTime = st.ActualAt.Format("01-02 15:04")
						} else if !st.ForecastAt.IsZero() {
							actTime = "预计 " + st.ForecastAt.Format("01-02 15:04")
						}
						metaLine := fmt.Sprintf("原计划：%s · 实际：%s", planTime, actTime)
						if st.ChecksTotal > 0 {
							metaLine += fmt.Sprintf(" · 核对 %d/%d", st.ChecksDone, st.ChecksTotal)
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(metaLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))

						for oi, obs := range st.Observations {
							obs := obs
							bg := tok.Elevated
							fg := tok.Text
							tag := "观察"
							if obs.Kind == "deviation" {
								bg = tok.WarningBg
								fg = tok.WarningText
								tag = "偏离"
							}
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Key(fmt.Sprintf("rev-obs:%s:%d", st.StepID, oi)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(tag).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg))
								if obs.Timestamp != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(obs.Timestamp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(obs.Content).Style(style.FontSize(float32(tok.TextData)), style.TextColor(fg), style.Grow(1), style.MinWidth(0))
							})
						}
					})
				}

				// 4. Recorded Data Table Readouts Summary (if present)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ld.Parsed != nil {
					for _, m := range ld.Parsed.Modules {
						if m.Kind != "data_table" {
							continue
						}
						rows, _ := m.Data["rows"].([]any)
						title := firstNonEmpty(fmt.Sprint(m.Data["title"]), m.ID)
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Key("rev-dt:"+m.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("实测数据表 · "+title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							ui.Spacer()
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%d 条读数", len(rows)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						})
					}
				}
			})
		})
	})
}
