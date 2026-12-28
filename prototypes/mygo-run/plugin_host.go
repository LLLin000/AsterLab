package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	appplugins "asterlab-mygo-prototype/internal/plugins"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/updater"
	"asterlab-mygo-prototype/internal/vault"
)

type externalMDState struct {
	absPath     string
	source      string
	doc         *asterdoc.Document
	view        *asterdoc.View
	mtime       time.Time
	dirty       bool
	lastSavedAt time.Time
	loadErr     string
}

// initPluginHost initializes AsterLab's versioned AsterPlugin v1 Registry and
// registers bundled optional plugins (such as PaperForge) in dormant-by-default
// mode: zero goroutines, zero child processes, and zero UI chrome appear until
// explicitly enabled by the user in Settings -> 插件.
func (a *app) initPluginHost(opts ...appplugins.PaperForgeOptions) {
	if a == nil {
		return
	}
	a.closePluginHost()

	var pfOpts appplugins.PaperForgeOptions
	if len(opts) > 0 {
		pfOpts = opts[0]
	}

	bridge := appplugins.NewHostBridge(appplugins.HostCallbacks{
		HostVersion: func() string { return updater.Version },
		WorkspaceKey: func() string {
			if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
				return strings.TrimSpace(a.vault.Root)
			}
			if a.shell != nil {
				return strings.TrimSpace(a.shell.VaultPathInput)
			}
			return ""
		},
		ActiveTheme: func() pluginsdk.ThemeInfo {
			if a.shell == nil {
				return pluginsdk.ThemeInfo{}
			}
			isDark := a.shell.ThemeSource == "dark" || a.shell.ThemePreset == theme.PresetDarkroom
			return pluginsdk.ThemeInfo{
				Dark:   isDark,
				Preset: a.shell.ThemePreset,
			}
		},
		InsertAtCursor:       a.insertTextIntoActiveEditor,
		OpenExternalMarkdown: a.openExternalMarkdownTab,
		CopyToWorkspaceData:  a.copyFileToWorkspaceData,
		OpenSystemPath:       a.openPluginSystemPath,
		ResolveModelRole:     a.resolveHostModelRole,
		TranslateText:        a.translateViaHostModel,
		OpenQuickSwitcher:    a.openPluginQuickSwitcher,
		OpenSettingsCategory: a.openPluginSettingsCategory,
		OpenPluginSidebar:    a.openPluginSidebar,
		Notify: func(msg string) {
			if a.shell == nil || strings.TrimSpace(msg) == "" {
				return
			}
			a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: strings.TrimSpace(msg)})
			a.invalidateUI()
		},
		EmitStateChanged: func() {
			a.invalidateUI()
		},
	})

	reg := pluginsdk.NewRegistry(bridge)
	pf := appplugins.NewPaperForgePlugin(pfOpts)
	if err := reg.Register(pf); err != nil {
		log.Printf("plugin host: register paperforge failed: %v", err)
	}
	a.plugins = reg
	a.paperForgePlugin = pf
	if a.shell != nil {
		a.shell.SetPluginRegistry(reg)
	}
}

func (a *app) closePluginHost() {
	if a == nil {
		return
	}
	if a.plugins != nil {
		_ = a.plugins.CloseAll()
		a.plugins = nil
	}
	a.paperForgePlugin = nil
	if a.shell != nil {
		a.shell.SetPluginRegistry(nil)
	}
}

func (a *app) handlePluginURIWithErr(rawURI string) (bool, error) {
	if a == nil || a.plugins == nil {
		return false, nil
	}
	raw := strings.TrimSpace(rawURI)
	if raw == "" {
		return false, nil
	}
	handled, err := a.plugins.SafeHandleURI(context.Background(), raw)
	if err != nil {
		if a.shell != nil {
			msg := "无法打开插件链接：" + err.Error()
			if errors.Is(err, pluginsdk.ErrPluginDisabled) {
				msg = "对应插件尚未启用，请先在「设置 → 插件」中开启"
			}
			a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: msg})
		}
		a.invalidateUI()
		return true, err
	}
	if !handled {
		return false, nil
	}
	a.invalidateUI()
	return true, nil
}

func (a *app) handlePluginURI(rawURI string) bool {
	handled, _ := a.handlePluginURIWithErr(rawURI)
	return handled
}

func (a *app) resolveHostModelRole(role string) string {
	if a == nil || a.shell == nil {
		return ""
	}
	return a.shell.ResolveModelRole(role)
}

func (a *app) translateViaHostModel(ctx context.Context, text string) (string, error) {
	if a == nil || a.shell == nil {
		return "", errors.New("未配置翻译模型")
	}
	return a.shell.TranslateViaModelRole(ctx, text)
}

func (a *app) openPluginQuickSwitcher(initialTab, initialQuery string) error {
	if a == nil || a.shell == nil {
		return errors.New("工作区外壳尚未就绪")
	}
	a.shell.OpenPaletteWith(initialTab, initialQuery)
	a.invalidateUI()
	return nil
}

func (a *app) openPluginSettingsCategory(categoryID string) error {
	if a == nil || a.shell == nil {
		return errors.New("工作区外壳尚未就绪")
	}
	a.shell.OpenSettingsCategory(categoryID)
	a.invalidateUI()
	return nil
}

func (a *app) openPluginSidebar(pluginID string) error {
	if a == nil || a.shell == nil {
		return errors.New("工作区外壳尚未就绪")
	}
	err := a.shell.OpenPluginSidebar(pluginID)
	a.invalidateUI()
	return err
}

func (a *app) openPluginSystemPath(pathOrURL string) error {
	raw := strings.TrimSpace(pathOrURL)
	if raw == "" {
		return errors.New("路径为空")
	}
	if u, err := url.Parse(raw); err == nil {
		switch strings.ToLower(strings.TrimSpace(u.Scheme)) {
		case "http", "https", "zotero", "mailto":
			return mygo.Shell.OpenExternal(u.String())
		}
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(abs)
}

// insertTextIntoActiveEditor inserts text (for example a literature citation)
// into the currently focused editable Markdown document (either a Vault note
// in Design mode or an external Markdown tab). Refuses read-only/Lab/sealed/
// non-Markdown tabs honestly without silent fallback.
func (a *app) insertTextIntoActiveEditor(text string) error {
	snippet := strings.TrimSpace(text)
	if snippet == "" {
		return errors.New("插入内容为空")
	}
	if a == nil || a.shell == nil {
		return errors.New("当前没有打开的文档")
	}
	tab := a.shell.ActiveTab()
	if tab == nil || strings.TrimSpace(tab.FilePath) == "" {
		return errors.New("当前没有打开可编辑的 Markdown 文档")
	}

	switch tab.Kind {
	case shell.TabExternalFile:
		st := a.loadOrRefreshExternalMD(tab.FilePath)
		if st == nil || st.loadErr != "" {
			if st != nil && st.loadErr != "" {
				return errors.New(st.loadErr)
			}
			return errors.New("外部笔记尚未加载")
		}
		next := appendInlineOrLine(st.source, snippet)
		if err := a.commitExternalMarkdownEdit(st.absPath, next); err != nil {
			return err
		}
		a.invalidateUI()
		return nil

	case shell.TabFile:
		if a.docStore == nil || a.vault == nil {
			return errors.New("实验库尚未就绪")
		}
		if !vault.IsNoteFileName(tab.FilePath) {
			return errors.New("当前标签页不是可编辑的 Markdown 笔记")
		}
		if a.isDocumentSealed(tab.FilePath) {
			return errors.New("当前实验文档已签章锁定，无法插入")
		}
		if tab.Mode == shell.ModeLab {
			return errors.New("执行保护模式下不可直接插入，请切回设计模式")
		}
		ld, err := a.docStore.Open(tab.FilePath)
		if err != nil {
			return err
		}
		next := appendInlineOrLine(ld.Source, snippet)
		if err := a.commitDocumentEdit(tab.FilePath, next, true); err != nil {
			return err
		}
		if v := a.activeLiveViewForTab(*tab); v != nil {
			if latest, oErr := a.docStore.Open(tab.FilePath); oErr == nil && latest != nil {
				v.Doc = latest.Parsed
				v.SyncDocEngineSource(latest.Source)
				v.Invalidate()
			}
		}
		a.invalidateUI()
		return nil

	default:
		return errors.New("当前没有打开可编辑的 Markdown 文档")
	}
}

func appendInlineOrLine(src, snippet string) string {
	if strings.TrimSpace(src) == "" {
		return snippet + "\n"
	}
	// If snippet is a short inline citation (no newlines), append cleanly at end of last text block.
	if !strings.Contains(snippet, "\n") {
		trimmedRight := strings.TrimRight(src, " \t\r\n")
		if trimmedRight == "" {
			return snippet + "\n"
		}
		return trimmedRight + " " + snippet + "\n"
	}
	next := src
	if !strings.HasSuffix(next, "\n") {
		next += "\n"
	}
	return next + "\n" + snippet + "\n"
}

// copyFileToWorkspaceData copies an external plugin file (e.g. an exported
// figure or literature note) explicitly requested by the user into the active
// project folder (.md) or `<project>/data/` (images/tables/attachments).
func (a *app) copyFileToWorkspaceData(srcPath, suggestedName string) (string, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return "", errors.New("请先打开一个本地实验库")
	}
	raw, err := os.ReadFile(strings.TrimSpace(srcPath))
	if err != nil {
		return "", fmt.Errorf("读取源文件失败：%w", err)
	}
	name := filepath.Base(strings.TrimSpace(suggestedName))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = filepath.Base(strings.TrimSpace(srcPath))
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "", errors.New("无效的目标文件名")
	}

	projectDir := a.activeProjectFolderRel()
	ext := strings.ToLower(filepath.Ext(name))
	var targetDirRel string
	if ext == ".md" || ext == ".markdown" {
		targetDirRel = projectDir
	} else {
		if projectDir != "" {
			targetDirRel = filepath.ToSlash(filepath.Join(projectDir, "data"))
		} else {
			targetDirRel = "data"
		}
	}

	targetDirAbs := a.vault.Root
	if targetDirRel != "" {
		targetDirAbs = filepath.Join(a.vault.Root, filepath.FromSlash(targetDirRel))
	}
	if err := os.MkdirAll(targetDirAbs, 0o755); err != nil {
		return "", err
	}

	finalName := uniqueFileNameInDir(targetDirAbs, name)
	destAbs := filepath.Join(targetDirAbs, finalName)
	if err := atomicWriteBytesFile(destAbs, raw); err != nil {
		return "", err
	}
	relPath := finalName
	if targetDirRel != "" {
		relPath = filepath.ToSlash(filepath.Join(targetDirRel, finalName))
	}
	a.refreshVaultTreeAndCalendar()
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已复制到工作区：" + relPath})
	}
	a.invalidateUI()
	return relPath, nil
}

func (a *app) activeProjectFolderRel() string {
	if a == nil {
		return ""
	}
	dirFromRel := func(rel string) string {
		clean := strings.TrimSpace(rel)
		if clean == "" {
			return ""
		}
		dir := filepath.ToSlash(filepath.Dir(clean))
		if dir != "." && dir != "/" {
			return strings.Trim(dir, "/")
		}
		return ""
	}
	if a.shell != nil {
		if tab := a.shell.ActiveTab(); tab != nil && tab.Kind == shell.TabFile {
			if d := dirFromRel(tab.FilePath); d != "" {
				return d
			}
		}
		if d := dirFromRel(a.shell.CurrentDocRelPath); d != "" {
			return d
		}
		if pane := a.shell.ActivePane(); pane != nil {
			for i := len(pane.Tabs) - 1; i >= 0; i-- {
				t := pane.Tabs[i]
				if t.Kind == shell.TabFile {
					if d := dirFromRel(t.FilePath); d != "" {
						return d
					}
				}
			}
		}
	}
	if a.vault != nil {
		if d := strings.Trim(strings.TrimSpace(a.vault.Config.DefaultProjectDir), "/"); d != "" {
			return d
		}
		if d := strings.Trim(strings.TrimSpace(a.vault.Config.LastProjectDir), "/"); d != "" {
			return d
		}
	}
	return ""
}

func uniqueFileNameInDir(dir, base string) string {
	if _, err := os.Stat(filepath.Join(dir, base)); errors.Is(err, os.ErrNotExist) {
		return base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 2; i < 1000; i++ {
		cand := fmt.Sprintf("%s-%d%s", stem, i, ext)
		if _, err := os.Stat(filepath.Join(dir, cand)); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
	return fmt.Sprintf("%s-%d%s", stem, time.Now().Unix(), ext)
}

// openExternalMarkdownTab opens a Markdown file located outside the AsterLab
// Vault (for example ~/.paperforge/notes/<citekey>.md) in a dedicated editable
// TabExternalFile tab with zero Vault writes or indexing side effects.
func (a *app) openExternalMarkdownTab(absPath string) error {
	if a == nil || a.shell == nil {
		return errors.New("工作区外壳尚未就绪")
	}
	raw := strings.TrimSpace(absPath)
	if raw == "" {
		return errors.New("文件路径为空")
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(abs))
	if ext != ".md" && ext != ".markdown" {
		return errors.New("仅支持以纯 Markdown (.md) 打开外部笔记")
	}
	st := a.loadOrRefreshExternalMD(abs)
	if st != nil && st.loadErr != "" {
		return errors.New(st.loadErr)
	}
	a.shell.OpenExternalFileTab(abs, filepath.Base(abs))
	a.invalidateUI()
	return nil
}

func (a *app) loadOrRefreshExternalMD(absPath string) *externalMDState {
	if a == nil {
		return nil
	}
	clean, err := filepath.Abs(strings.TrimSpace(absPath))
	if err != nil {
		return &externalMDState{absPath: absPath, loadErr: err.Error()}
	}
	if a.extDocs == nil {
		a.extDocs = map[string]*externalMDState{}
	}
	st := a.extDocs[clean]
	info, statErr := os.Stat(clean)
	if statErr != nil {
		if st == nil {
			st = &externalMDState{absPath: clean}
			a.extDocs[clean] = st
		}
		st.loadErr = fmt.Sprintf("无法读取外部笔记：%v", statErr)
		return st
	}
	if st != nil && st.loadErr == "" && !st.dirty && !info.ModTime().After(st.mtime) && st.doc != nil {
		return st
	}
	rawBytes, rErr := os.ReadFile(clean)
	if rErr != nil {
		if st == nil {
			st = &externalMDState{absPath: clean}
			a.extDocs[clean] = st
		}
		st.loadErr = fmt.Sprintf("读取外部笔记失败：%v", rErr)
		return st
	}
	src := strings.ReplaceAll(string(rawBytes), "\r\n", "\n")
	doc, _ := asterdoc.Parse(src)
	if doc == nil {
		doc = &asterdoc.Document{Source: src}
	}
	if st == nil {
		st = &externalMDState{absPath: clean}
		a.extDocs[clean] = st
	}
	st.source = src
	st.doc = doc
	st.mtime = info.ModTime()
	st.dirty = false
	st.loadErr = ""
	if st.view != nil {
		st.view.Doc = doc
		st.view.SyncDocEngineSource(src)
		st.view.Invalidate()
	}
	return st
}

func (a *app) commitExternalMarkdownEdit(absPath, nextSrc string) error {
	clean, err := filepath.Abs(strings.TrimSpace(absPath))
	if err != nil {
		return err
	}
	normalized := strings.ReplaceAll(nextSrc, "\r\n", "\n")
	if err := atomicWriteBytesFile(clean, []byte(normalized)); err != nil {
		return err
	}
	info, _ := os.Stat(clean)
	doc, _ := asterdoc.Parse(normalized)
	if doc == nil {
		doc = &asterdoc.Document{Source: normalized}
	}
	if a.extDocs == nil {
		a.extDocs = map[string]*externalMDState{}
	}
	st := a.extDocs[clean]
	if st == nil {
		st = &externalMDState{absPath: clean}
		a.extDocs[clean] = st
	}
	st.source = normalized
	st.doc = doc
	if info != nil {
		st.mtime = info.ModTime()
	}
	st.dirty = false
	st.lastSavedAt = time.Now()
	st.loadErr = ""
	if st.view != nil {
		st.view.Doc = doc
		st.view.SyncDocEngineSource(normalized)
		st.view.Invalidate()
	}
	return nil
}

func (a *app) flushExternalMarkdownDocs() {
	if a == nil || len(a.extDocs) == 0 {
		return
	}
	for absPath, st := range a.extDocs {
		if st == nil || !st.dirty {
			continue
		}
		_ = a.commitExternalMarkdownEdit(absPath, st.source)
	}
}

func atomicWriteBytesFile(absPath string, data []byte) error {
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".asterlab-ext-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func shortExternalDisplayPath(absPath string) string {
	clean := filepath.Clean(strings.TrimSpace(absPath))
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		homeClean := filepath.Clean(home)
		if strings.HasPrefix(clean, homeClean+string(filepath.Separator)) {
			return "~" + filepath.ToSlash(strings.TrimPrefix(clean, homeClean))
		}
	}
	return filepath.ToSlash(clean)
}

func (a *app) renderExternalMarkdownTab(pane *shell.PaneNode, tab shell.WorkspaceTab) {
	c := ui.Current()
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	mobileLayout := a.shell != nil && a.shell.PeekMobileLayout()

	st := a.loadOrRefreshExternalMD(tab.FilePath)
	if st == nil || st.loadErr != "" {
		errText := "无法打开外部 Markdown 笔记"
		if st != nil && st.loadErr != "" {
			errText = st.loadErr
		}
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Padding(float32(tok.Spacing24)),
			style.Gap(float32(tok.Spacing12)),
		).Children(func() {
			ui.Text(errText).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Danger))
			components.Button("关闭标签页", components.ButtonOutline).OnClick(func() {
				if a.shell != nil && pane != nil {
					a.shell.CloseTabInPane(pane.ID, tab.ID)
				}
			})
		})
		return
	}

	if st.view == nil {
		st.view = &asterdoc.View{
			Registry:    asterdoc.BuiltinRegistry(),
			UnifiedLive: true,
			Mode:        asterdoc.ModeDesign,
			ReadOnly:    false,
			Allowed:     map[string]bool{asterdoc.PermDocumentEdit: true},
			AsyncDecode: a.windowReady,
			OnAsyncInvalidate: func() {
				if a.shell != nil {
					a.shell.Invalidate()
				}
			},
		}
	}
	v := st.view
	v.Doc = st.doc
	v.DocumentTitle = strings.TrimSuffix(filepath.Base(st.absPath), filepath.Ext(st.absPath))
	v.BaseDir = filepath.Dir(st.absPath)
	v.MobileCompact = mobileLayout
	v.Mode = asterdoc.ModeDesign
	v.LabMode = false
	v.ReadOnly = false
	v.ShowAdvancedPrimitives = false
	v.OnOpenPluginURI = func(rawURI string) bool {
		return a.handlePluginURI(rawURI)
	}
	v.OnOpenVaultLink = func(relPath string) {
		a.openVaultFileInActivePane(relPath, "")
	}
	absCap := st.absPath
	v.OnChange = func(nextSrc string) {
		if nextSrc == st.source {
			return
		}
		if err := a.commitExternalMarkdownEdit(absCap, nextSrc); err != nil {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存外部笔记失败：" + err.Error()})
			}
			return
		}
		a.invalidateUI()
	}

	ui.Column().Key("ext-md-tab:"+tab.ID).Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Canvas),
	).Children(func() {
		// Minimal external-note header strip: zero experiment Design/Run clutter,
		// clearly marks external provenance and keeps actions restrained.
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Icon(lucide.BookOpen()).Style(
				style.Width(float32(tok.Spacing16)),
				style.Height(float32(tok.Spacing16)),
				style.TextColor(tok.Accent),
				style.NoShrink(true),
			)
			ui.Text(filepath.Base(st.absPath)).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
			)
			ui.Box().Style(
				style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.RecessedWell),
				style.NoShrink(true),
			).Children(func() {
				ui.Text("外部笔记").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
				)
			})
			if !mobileLayout {
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(shortExternalDisplayPath(st.absPath)).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				})
			} else {
				ui.Spacer()
			}
			saveLabel := "自动保存"
			if !st.lastSavedAt.IsZero() {
				saveLabel = "已保存"
			}
			ui.Text(saveLabel).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
				style.NoShrink(true),
			)
			if !mobileLayout {
				openBtn := ui.ButtonBase().Key("ext-md-sys-open").Label("外部打开").Style(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.RecessedWell),
					style.NoShrink(true),
				)
				openBtn.Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Icon(lucide.ExternalLink()).Style(
							style.Width(float32(tok.TextMeta)),
							style.Height(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
						)
						ui.Text("外部打开").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
					})
				})
				openBtn.OnClick(func() {
					_ = a.openPluginSystemPath(absCap)
				})
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		// Pure white-paper Markdown editor body (atomic write directly back to absPath).
		padH := float32(tok.Spacing32)
		padV := float32(tok.Spacing24)
		if mobileLayout {
			padH = float32(tok.Spacing16)
			padV = float32(tok.Spacing16)
		}
		scrollEl := ui.Column().Key("ext-md-scroll:"+tab.ID).Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
			style.Overflow(style.Scroll),
			style.Align(style.Center),
		)
		scrollEl.Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.MaxWidth(float32(tok.Spacing48)*17),
				style.Padding(padV, padH, float32(tok.Spacing48), padH),
			).Children(func() {
				v.Render()
			})
		})
	})
}
