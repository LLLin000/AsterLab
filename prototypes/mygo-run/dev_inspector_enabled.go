package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/devfeedback"
	"asterlab-mygo-prototype/internal/diag"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/updater"
	"asterlab-mygo-prototype/internal/vault"

	mygo "github.com/egoist/mygo"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
)

// devInspectorState holds built-in visual screenshot/annotation feedback session state.
// Off by default for regular lab work; users can toggle FeedbackMode anytime.
type devInspectorState struct {
	pickActive      bool
	dragging        bool
	capturePending  bool
	hoverX          float32
	hoverY          float32
	startX          float32
	startY          float32
	curX            float32
	curY            float32
	delayUntil      time.Time
	delayScheduled  bool
	draftHydrated   bool
	resolvedOutBase string
	liveMDPath      string

	// Draft annotation popup after picking a UI element or dragging a pixel box.
	draftOpen       bool
	draftRect       devfeedback.Rect
	draftPickKind   string
	draftRegion     devfeedback.RegionHint
	draftWinW       float32
	draftWinH       float32
	draftImgW       int
	draftImgH       int
	draftFullPNG    []byte
	draftCropPNG    []byte
	draftCategory   string
	draftSeverity   string
	draftSuggestion string
	draftInspector  string
	draftCaptureErr string

	// Recorded session queue & export / remote upload status.
	issues              []devfeedback.Issue
	nextID              int
	queueOpen           bool
	testerName          string
	uploading           bool
	uploadID            string
	pendingCrashLog     string
	pendingCrashSummary string
	exportBanner        string
	exportZip           string
	exportErr           string
}

var devCategories = []string{"样式/间距", "文字裁切", "交互逻辑", "功能Bug"}
var devSeverities = []string{"P1", "P2", "P3"}

func (a *app) isFeedbackModeActive() bool {
	return a.shell != nil && a.shell.FeedbackMode
}

func (a *app) setFeedbackMode(on bool) {
	if a.shell == nil {
		return
	}
	if !on {
		a.devInsp.pickActive = false
		a.devInsp.dragging = false
		a.devInsp.delayScheduled = false
		a.devInsp.delayUntil = time.Time{}
	}
	if a.shell.FeedbackMode == on {
		return
	}
	a.shell.FeedbackMode = on
	a.saveVaultSettingsFromShell()
}

func (a *app) devInspectorPaletteCommands() []shell.PaletteCommand {
	return []shell.PaletteCommand{
		{
			ID:       "feedback-mode-toggle",
			Title:    "开启 / 关闭可视化截图标注反馈模式",
			Subtitle: "在右下角显示悬浮反馈工具条，支持红框截图批注并直传开发者",
			OnRun: func() {
				a.setFeedbackMode(!a.isFeedbackModeActive())
			},
		},
		{
			ID:       "dev-ui-pick",
			Title:    "框选页面细节并反馈 (Ctrl+Shift+D)",
			Subtitle: "点击或框选任意像素/组件细节，自动红框截图并实时落盘",
			OnRun: func() {
				a.toggleDevPickMode()
			},
		},
		{
			ID:       "dev-ui-delay-pick",
			Title:    "延迟 2 秒框选反馈（用于截取弹窗 / 菜单）(Ctrl+Shift+Y)",
			Subtitle: "2 秒后在所有打开的弹窗最顶层自动进入红框拾取模式",
			OnRun: func() {
				a.scheduleDelayedDevPick(2 * time.Second)
			},
		},
		{
			ID:       "dev-ui-queue",
			Title:    "打开截图标注反馈队列与提交面板",
			Subtitle: "查看实时落盘的反馈记录，一键直传开发者或导出 .zip",
			OnRun: func() {
				a.setFeedbackMode(true)
				a.devInsp.pickActive = false
				a.devInsp.draftOpen = false
				a.devInsp.queueOpen = true
			},
		},
	}
}

func (a *app) toggleDevPickMode() {
	if a.devInsp.capturePending {
		return
	}
	a.setFeedbackMode(true)
	if a.devInsp.pickActive {
		a.devInsp.pickActive = false
		a.devInsp.dragging = false
		return
	}
	a.devInsp.queueOpen = false
	a.devInsp.draftOpen = false
	a.devInsp.exportErr = ""
	a.devInsp.pickActive = true
	a.devInsp.dragging = false
}

// scheduleDelayedDevPick lets the user open any modal dialog, dropdown menu,
// or hover popover and automatically activates the top-most modal pick overlay
// right over the open surface after delay.
func (a *app) scheduleDelayedDevPick(delay time.Duration) {
	a.setFeedbackMode(true)
	st := &a.devInsp
	st.queueOpen = false
	st.draftOpen = false
	st.pickActive = false
	st.exportErr = ""
	st.delayUntil = time.Now().Add(delay)
	st.delayScheduled = true
	st.exportBanner = fmt.Sprintf("%.0f 秒后自动拾取：请立刻打开目标弹窗 / 面板…", delay.Seconds())
	time.AfterFunc(delay, func() {
		defer diag.RecoverAndLog("dev-delay-pick")
		mygo.RunOnMain(func() {
			defer diag.RecoverAndLog("dev-delay-pick-main")
			if !a.devInsp.delayScheduled {
				return
			}
			a.devInsp.delayScheduled = false
			a.devInsp.delayUntil = time.Time{}
			a.devInsp.exportBanner = ""
			a.devInsp.pickActive = true
			a.devInsp.dragging = false
			if a.shell != nil {
				// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
				a.shell.Invalidate()
			}
		})
	})
}

func (a *app) resetDevFeedbackDirCache() {
	a.devInsp.resolvedOutBase = ""
	a.devInsp.draftHydrated = false
}

func (a *app) resolveDevFeedbackDir() (string, error) {
	if a.devInsp.resolvedOutBase != "" {
		if dir, err := devfeedback.ResolveWritableOutputDir(a.devInsp.resolvedOutBase); err == nil {
			return dir, nil
		}
	}
	var candidates []string
	// 1. Active Vault's `.asterlab/cache/beta-feedback` FIRST: user explicitly owns their Vault
	//    directory (predictable location, avoids corporate DLP blocks on C:\Users\*, auto-purged
	//    right after upload or Save export so nothing piles up).
	if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
		candidates = append(candidates, filepath.Join(a.vault.Root, vault.SystemDirName, "cache", "beta-feedback"))
	}
	// 2. Beside executable when not inside a macOS .app bundle
	if exePath, err := os.Executable(); err == nil && strings.TrimSpace(exePath) != "" {
		exeDir := filepath.Dir(exePath)
		slashDir := filepath.ToSlash(exeDir)
		if !strings.Contains(slashDir, ".app/Contents/MacOS") {
			candidates = append(candidates, filepath.Join(exeDir, "feedback"))
		}
	}
	// 3. OS user cache directory fallback
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" {
		candidates = append(candidates, filepath.Join(cacheDir, "AsterLab", "beta-feedback"))
	}
	// 4. OS temp dir fallback
	if tmpDir := strings.TrimSpace(os.TempDir()); tmpDir != "" {
		candidates = append(candidates, filepath.Join(tmpDir, "AsterLab-BetaFeedback"))
	}

	dir, err := devfeedback.ResolveWritableOutputDir(candidates...)
	if err == nil {
		a.devInsp.resolvedOutBase = dir
	}
	return dir, err
}

func (a *app) hydrateDevDraftOnce() {
	if a.devInsp.draftHydrated {
		return
	}
	a.devInsp.draftHydrated = true
	baseDir, err := a.resolveDevFeedbackDir()
	if err == nil {
		if rawName, rErr := os.ReadFile(filepath.Join(baseDir, "tester.txt")); rErr == nil {
			a.devInsp.testerName = strings.TrimSpace(string(rawName))
		}
		liveDir := devfeedback.LiveSessionDir(baseDir)
		restored, lErr := devfeedback.LoadRealtimeSession(liveDir)
		if lErr != nil || len(restored) == 0 {
			restored, _ = devfeedback.LoadDraft(baseDir)
		}
		if len(restored) > 0 {
			a.devInsp.issues = restored
			a.devInsp.liveMDPath = filepath.Join(liveDir, "feedback.md")
			maxNum := len(restored)
			for _, it := range restored {
				if strings.HasPrefix(it.ID, "UI-") {
					if n, convErr := strconv.Atoi(strings.TrimPrefix(it.ID, "UI-")); convErr == nil && n > maxNum {
						maxNum = n
					}
				}
			}
			a.devInsp.nextID = maxNum
			a.devInsp.exportBanner = fmt.Sprintf("已自动恢复上次落盘的 %d 条记录", len(restored))
		}
	}
	if rec := diag.PendingCrash(""); rec != nil {
		a.devInsp.pendingCrashSummary = rec.Summary
		a.devInsp.pendingCrashLog = diag.ReadLatestCrashLog("")
		if a.devInsp.pendingCrashLog != "" {
			if len(a.devInsp.issues) > 0 {
				a.devInsp.exportBanner = fmt.Sprintf("⚠ 检测到上次异常退出，已保留 %d 条批注与崩溃堆栈 → 点「队列」一键上报", len(a.devInsp.issues))
			} else {
				a.devInsp.exportBanner = "⚠ 检测到上次异常退出，已捕获崩溃堆栈 → 点「队列」一键上报开发者"
			}
		}
	}
}

func (a *app) buildDevSessionMeta(winW, winH float32, tok theme.Tokens) devfeedback.SessionMeta {
	pageName, _, tabTitle, activeFile, activeMode, _, _, _, _, uiScale := a.devContextSnapshot(winW, winH, tok)
	vaultRoot := ""
	if a.vault != nil {
		vaultRoot = a.vault.Root
	}
	return devfeedback.SessionMeta{
		SessionID:   time.Now().Format("20060102-150405"),
		ExportedAt:  time.Now().Format(time.RFC3339),
		TesterName:  strings.TrimSpace(a.devInsp.testerName),
		AppVersion:  updater.Version,
		Commit:      updater.Commit,
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		WindowW:     winW,
		WindowH:     winH,
		UIScale:     uiScale,
		DarkTheme:   tok.Dark,
		VaultRoot:   diag.SanitizeText(vaultRoot),
		ActiveTab:   tabTitle,
		ActiveFile:  activeFile,
		ActiveMode:  activeMode,
		PageName:    pageName,
		HasCrashLog: strings.TrimSpace(a.devInsp.pendingCrashLog) != "",
		CrashLog:    a.devInsp.pendingCrashLog,
	}
}

func tabKindString(k shell.TabKind) string {
	switch k {
	case shell.TabCalendar:
		return "calendar"
	case shell.TabFile:
		return "file"
	case shell.TabPantry:
		return "pantry"
	default:
		return ""
	}
}

func viewModeString(m shell.ViewMode) string {
	switch m {
	case shell.ModeEdit:
		return "live"
	case shell.ModeLab:
		return "lab"
	case shell.ModeSource:
		return "source"
	default:
		return "live"
	}
}

func (a *app) devContextSnapshot(winW, winH float32, tok theme.Tokens) (pageName, tabKind, tabTitle, activeFile, activeMode string, leftW, rightW float32, leftOpen, rightOpen bool, uiScale float32) {
	uiScale = 1.0
	leftW = 284
	rightW = float32(tok.Spacing48) * 6.2
	if winW > 0 && winW < 1100 {
		leftW = 220
		rightW = 220
	}
	if a.shell == nil {
		return
	}
	pageName = a.shell.PageName()
	leftOpen = a.shell.LeftExpanded()
	rightOpen = a.shell.RightOpen
	if s := theme.EffectiveScale(); s > 0 {
		uiScale = s
	}
	if tab := a.shell.ActiveTab(); tab != nil {
		tabKind = tabKindString(tab.Kind)
		tabTitle = tab.Title
		activeFile = tab.FilePath
		activeMode = viewModeString(tab.Mode)
		if a.vault != nil && activeFile != "" {
			if rel, err := filepath.Rel(a.vault.Root, activeFile); err == nil {
				activeFile = filepath.ToSlash(rel)
			}
		}
	}
	return
}

// beginDraftFromPickAsync exits pick mode cleanly FIRST, waits one frame so MyGo finishes
// HandleInput and removes the crosshair overlay (preventing CapturePage() re-entrancy crashes!),
// captures the unobstructed window screenshot safely off-event, annotates off the UI thread,
// and opens the draft annotation card on the main thread.
func (a *app) beginDraftFromPickAsync(rect devfeedback.Rect, pickKind string, winW, winH float32, tok theme.Tokens) {
	st := &a.devInsp
	st.pickActive = false
	st.dragging = false
	st.capturePending = true
	st.draftRect = rect
	st.draftPickKind = pickKind
	st.draftWinW = winW
	st.draftWinH = winH
	st.draftCategory = "样式/间距"
	st.draftSeverity = "P2"
	st.draftSuggestion = ""
	st.draftInspector = ""
	st.draftCaptureErr = ""
	st.draftFullPNG = nil
	st.draftCropPNG = nil
	st.draftImgW = 0
	st.draftImgH = 0

	pageName, tabKind, _, _, _, leftW, rightW, leftOpen, rightOpen, _ := a.devContextSnapshot(winW, winH, tok)
	cx := rect.X + rect.W*0.5
	cy := rect.Y + rect.H*0.5
	st.draftRegion = devfeedback.DetectRegion(cx, cy, winW, winH, leftW, rightW, leftOpen, rightOpen, pageName, tabKind)

	var win *mygo.Window
	if a.shell != nil {
		win = a.shell.MyGoWindow()
	}
	if win == nil {
		st.capturePending = false
		st.draftCaptureErr = "无头窗口模式（未捕获像素截图，仍可记录坐标与建议）"
		st.draftOpen = true
		return
	}

	// Capture safely AFTER HandleInput returns and overlay unmounts (fixes MyGo re-entrancy crash!).
	go func() {
		defer diag.RecoverAndLog("dev-async-capture")
		time.Sleep(60 * time.Millisecond)

		var (
			fullPNG, cropPNG []byte
			imgW, imgH       int
			capErrStr        string
		)
		rawPNG, err := win.CapturePage()
		if err != nil {
			capErrStr = fmt.Sprintf("窗口截图失败: %v", err)
		} else if len(rawPNG) > 0 {
			fPNG, cPNG, w, h, annErr := devfeedback.AnnotateAndCrop(rawPNG, rect, winW, winH)
			if annErr != nil {
				capErrStr = fmt.Sprintf("红框标注失败: %v", annErr)
			} else {
				fullPNG, cropPNG, imgW, imgH = fPNG, cPNG, w, h
			}
		}

		mygo.RunOnMain(func() {
			defer diag.RecoverAndLog("dev-async-capture-main")
			a.devInsp.capturePending = false
			a.devInsp.draftFullPNG = fullPNG
			a.devInsp.draftCropPNG = cropPNG
			a.devInsp.draftImgW = imgW
			a.devInsp.draftImgH = imgH
			a.devInsp.draftCaptureErr = capErrStr
			a.devInsp.draftOpen = true
			if a.shell != nil {
				// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
				a.shell.Invalidate()
			}
		})
	}()
}

func (a *app) commitDraftIssue(tok theme.Tokens) {
	st := &a.devInsp
	st.nextID++
	pageName, _, tabTitle, activeFile, activeMode, _, _, _, rightOpen, uiScale := a.devContextSnapshot(st.draftWinW, st.draftWinH, tok)
	it := devfeedback.Issue{
		ID:               fmt.Sprintf("UI-%02d", st.nextID),
		CreatedAt:        time.Now().Format(time.RFC3339),
		Category:         st.draftCategory,
		Severity:         st.draftSeverity,
		PickKind:         st.draftPickKind,
		RectDIP:          st.draftRect,
		WindowW:          st.draftWinW,
		WindowH:          st.draftWinH,
		ImageW:           st.draftImgW,
		ImageH:           st.draftImgH,
		Region:           st.draftRegion,
		PageName:         pageName,
		ActiveTab:        tabTitle,
		ActiveFile:       activeFile,
		ActiveMode:       activeMode,
		RightDrawerOpen:  rightOpen,
		DarkTheme:        tok.Dark,
		UIScale:          uiScale,
		InspectorSnippet: strings.TrimSpace(st.draftInspector),
		Suggestion:       strings.TrimSpace(st.draftSuggestion),
		FullPNG:          st.draftFullPNG,
		CropPNG:          st.draftCropPNG,
	}
	st.issues = append(st.issues, it)
	st.draftOpen = false

	// Immediately persist this issue + PNGs + feedback.md to disk (never silently swallow errors!).
	baseDir, dirErr := a.resolveDevFeedbackDir()
	if dirErr != nil {
		st.exportErr = fmt.Sprintf("实时落盘失败（仅存内存）: %v", dirErr)
		st.exportBanner = ""
		return
	}
	liveDir := devfeedback.LiveSessionDir(baseDir)
	sess := a.buildDevSessionMeta(st.draftWinW, st.draftWinH, tok)
	mdPath, saveErr := devfeedback.AppendRealtimeIssue(liveDir, sess, st.issues, it)
	if saveErr != nil {
		st.exportErr = fmt.Sprintf("实时落盘失败（仅存内存）: %v", saveErr)
		st.exportBanner = ""
		return
	}
	st.liveMDPath = mdPath
	st.exportErr = ""
	st.exportBanner = fmt.Sprintf("✓ 已实时落盘 %s（共 %d 条）→ %s", it.ID, len(st.issues), liveDir)
}

func (a *app) syncLiveSessionAfterMutation(tok theme.Tokens) {
	c := ui.Current()
	baseDir, err := a.resolveDevFeedbackDir()
	if err != nil {
		a.devInsp.exportErr = fmt.Sprintf("同步落盘失败: %v", err)
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, winH := c.Size()
	liveDir := devfeedback.LiveSessionDir(baseDir)
	if _, err := devfeedback.SyncRealtimeSession(liveDir, a.buildDevSessionMeta(winW, winH, tok), a.devInsp.issues); err != nil {
		a.devInsp.exportErr = fmt.Sprintf("同步落盘失败: %v", err)
	}
}

func (a *app) cleanupDevTempFiles(tempFolder, tempZip string, clearLiveSession bool) {
	if strings.TrimSpace(tempFolder) != "" {
		_ = os.RemoveAll(tempFolder)
	}
	if strings.TrimSpace(tempZip) != "" {
		_ = os.Remove(tempZip)
	}
	if !clearLiveSession {
		return
	}
	if baseDir, err := a.resolveDevFeedbackDir(); err == nil && baseDir != "" {
		_ = os.RemoveAll(devfeedback.LiveSessionDir(baseDir))
		_ = devfeedback.ClearDraft(baseDir)
	}
	a.devInsp.issues = nil
	a.devInsp.nextID = 0
	a.devInsp.liveMDPath = ""
	a.devInsp.exportZip = ""
}

func (a *app) exportDevFeedbackBundle(tok theme.Tokens) {
	c := ui.Current()
	st := &a.devInsp
	if len(st.issues) == 0 && strings.TrimSpace(st.pendingCrashLog) == "" {
		st.exportErr = "当前尚未记录任何 UI 问题，请先按 Ctrl+Shift+D 拾取页面元素"
		return
	}
	defaultName := "AsterLab-Feedback-" + time.Now().Format("20060102-150405") + ".zip"
	startDir := ""
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		startDir = filepath.Join(home, "Downloads", defaultName)
	}
	// Let the user choose where to save the exported .zip via native OS Save dialog.
	destZip, saveErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.FocusedWindow(),
		Title:       "导出 UI 反馈包 (.zip)",
		DefaultPath: startDir,
		Filters:     []mygo.FileFilter{{Name: "ZIP 压缩包", Extensions: []string{"zip"}}},
	})
	if saveErr != nil {
		st.exportErr = fmt.Sprintf("打开保存对话框失败: %v", saveErr)
		return
	}
	destZip = strings.TrimSpace(destZip)
	if destZip == "" {
		return // user cancelled
	}
	if !strings.HasSuffix(strings.ToLower(destZip), ".zip") {
		destZip += ".zip"
	}

	tmpFolder, tmpZip, err := a.buildExportZipOnDisk(tok)
	if err != nil {
		st.exportErr = fmt.Sprintf("打包失败: %v", err)
		return
	}
	rawZip, rErr := os.ReadFile(tmpZip)
	if rErr != nil {
		a.cleanupDevTempFiles(tmpFolder, tmpZip, false)
		st.exportErr = fmt.Sprintf("读取临时包失败: %v", rErr)
		return
	}
	if wErr := os.WriteFile(destZip, rawZip, 0o644); wErr != nil {
		a.cleanupDevTempFiles(tmpFolder, tmpZip, false)
		st.exportErr = fmt.Sprintf("写入目标路径失败: %v", wErr)
		return
	}

	exportedCount := len(st.issues)
	hasCrash := strings.TrimSpace(st.pendingCrashLog) != ""
	// Clean temporary scratch once exported safely to user's chosen location.
	a.cleanupDevTempFiles(tmpFolder, tmpZip, true)
	if hasCrash {
		diag.DismissPendingCrash("")
		st.pendingCrashLog = ""
		st.pendingCrashSummary = ""
	}
	st.exportErr = ""
	clipErr := devfeedback.CopyFileToSystemClipboard(destZip)
	if clipErr == nil && (runtime.GOOS == "windows" || runtime.GOOS == "darwin") {
		st.exportBanner = fmt.Sprintf("✓ 已导出 %d 条至 %s 并复制文件（已清理临时缓存）", exportedCount, filepath.Base(destZip))
	} else {
		c.WriteClipboard(destZip)
		st.exportBanner = fmt.Sprintf("✓ 已导出 %d 条至 %s（已清理临时缓存）", exportedCount, filepath.Base(destZip))
	}
	revealInFileManager(destZip, filepath.Dir(destZip))
}

func (a *app) buildExportZipOnDisk(tok theme.Tokens) (string, string, error) {
	c := ui.Current()
	st := &a.devInsp
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, winH := c.Size()
	sess := a.buildDevSessionMeta(winW, winH, tok)
	outBase, dirErr := a.resolveDevFeedbackDir()
	if dirErr != nil {
		return "", "", fmt.Errorf("无法找到可写导出目录: %w", dirErr)
	}
	if strings.TrimSpace(st.testerName) != "" {
		_ = os.WriteFile(filepath.Join(outBase, "tester.txt"), []byte(strings.TrimSpace(st.testerName)+"\n"), 0o644)
	}
	rawLogs := diag.RecentLines(180)
	cleanLogs := make([]string, 0, len(rawLogs))
	for _, line := range rawLogs {
		cleanLogs = append(cleanLogs, diag.SanitizeText(line))
	}
	return devfeedback.ExportSession(outBase, sess, st.issues, cleanLogs)
}

func (a *app) devUploadConfigured() bool {
	endpoint := strings.TrimSpace(devfeedback.DefaultUploadEndpoint)
	if env := strings.TrimSpace(os.Getenv("ASTERLAB_FEEDBACK_ENDPOINT")); env != "" {
		endpoint = env
	}
	key := strings.TrimSpace(devfeedback.DefaultUploadKey)
	if env := strings.TrimSpace(os.Getenv("ASTERLAB_FEEDBACK_KEY")); env != "" {
		key = env
	}
	return endpoint != "" && key != ""
}

func (a *app) uploadDevFeedbackBundleAsync(tok theme.Tokens) {
	st := &a.devInsp
	if st.uploading {
		return
	}
	if len(st.issues) == 0 && strings.TrimSpace(st.pendingCrashLog) == "" {
		st.exportErr = "当前尚未记录任何 UI 问题或崩溃日志"
		return
	}
	endpoint := strings.TrimSpace(devfeedback.DefaultUploadEndpoint)
	if env := strings.TrimSpace(os.Getenv("ASTERLAB_FEEDBACK_ENDPOINT")); env != "" {
		endpoint = env
	}
	key := strings.TrimSpace(devfeedback.DefaultUploadKey)
	if env := strings.TrimSpace(os.Getenv("ASTERLAB_FEEDBACK_KEY")); env != "" {
		key = env
	}
	if endpoint == "" || key == "" {
		st.exportErr = "当前本地编译包未内置上报口令，请改用旁边的「导出 .zip…」发给开发者"
		return
	}

	tmpFolder, tmpZip, err := a.buildExportZipOnDisk(tok)
	if err != nil {
		st.exportErr = fmt.Sprintf("打包失败: %v", err)
		return
	}
	tester := strings.TrimSpace(st.testerName)
	if tester == "" {
		tester = "内测用户"
	}
	issueCount := len(st.issues)
	hasCrash := strings.TrimSpace(st.pendingCrashLog) != ""
	var sumLines []string
	for i, it := range st.issues {
		if i >= 5 {
			sumLines = append(sumLines, fmt.Sprintf("…共 %d 条", len(st.issues)))
			break
		}
		txt := strings.TrimSpace(it.Suggestion)
		if txt == "" {
			txt = it.Region.Label
		}
		sumLines = append(sumLines, fmt.Sprintf("- %s: %s", it.ID, txt))
	}
	summary := strings.Join(sumLines, "\n")

	st.uploading = true
	st.exportErr = ""
	st.exportBanner = "正在提交反馈包给开发者…"

	go func() {
		defer diag.RecoverAndLog("dev-feedback-upload")
		resp, upErr := devfeedback.UploadBundle(endpoint, key, tmpZip, tester, updater.Version, issueCount, hasCrash, summary)
		mygo.RunOnMain(func() {
			defer diag.RecoverAndLog("dev-feedback-upload-main")
			a.devInsp.uploading = false
			if upErr != nil {
				// Keep live-session intact as fallback; remove only the transient export folder/zip.
				a.cleanupDevTempFiles(tmpFolder, tmpZip, false)
				a.devInsp.exportErr = fmt.Sprintf("直传失败（本地暂存已保留，请改点「导出 .zip…」）: %v", upErr)
				a.devInsp.exportBanner = ""
			} else {
				// Upload confirmed -> purge temporary local scratch so disk never accumulates stale bundles.
				a.cleanupDevTempFiles(tmpFolder, tmpZip, true)
				a.devInsp.exportErr = ""
				a.devInsp.uploadID = resp.ID
				a.devInsp.exportBanner = fmt.Sprintf("✓ 已提交给开发者！编号 %s（共 %d 条，已清理本地缓存）", resp.ID, issueCount)
				if hasCrash {
					diag.DismissPendingCrash("")
					a.devInsp.pendingCrashLog = ""
					a.devInsp.pendingCrashSummary = ""
				}
			}
			if a.shell != nil {
				// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
				a.shell.Invalidate()
			}
		})
	}()
}

func revealInFileManager(zipPath, folderPath string) {
	switch runtime.GOOS {
	case "windows":
		if zipPath != "" {
			_ = exec.Command("explorer.exe", "/select,"+zipPath).Start()
		} else if folderPath != "" {
			_ = exec.Command("explorer.exe", folderPath).Start()
		}
	case "darwin":
		if zipPath != "" {
			_ = exec.Command("open", "-R", zipPath).Start()
		}
	default:
		if folderPath != "" {
			_ = exec.Command("xdg-open", folderPath).Start()
		}
	}
}

func (a *app) renderDevInspectorOverlay() {
	c := ui.Current()
	defer diag.RecoverAndLog("dev-overlay")
	st := &a.devInsp

	// Global feedback shortcuts: Ctrl+Shift+D toggles immediate UI pick mode;
	// Ctrl+Shift+Y triggers 2-second delayed pick for open modals/menus.
	// TODO(mygo 1.0): c.OnWindowShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyD, func() {
		a.toggleDevPickMode()
	})
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyY, func() {
		a.scheduleDelayedDevPick(2 * time.Second)
	})
	if st.pickActive {
		c.OnWindowShortcut(0, ui.KeyEscape, func() {
			st.pickActive = false
			st.dragging = false
		})
	}

	activeSurface := a.isFeedbackModeActive() || st.pickActive || st.delayScheduled || st.draftOpen || st.queueOpen
	if activeSurface {
		a.hydrateDevDraftOnce()
	}

	// 1. Live Full-Window Pick / Drag-Box Capture Overlay (.Modal() sits ABOVE any open app Dialog!)
	if st.pickActive {
		a.renderDevPickOverlay(theme.GetTokens(c.Theme()))
		return
	}

	// While async CapturePage() is grabbing the unobstructed window frame, hide feedback chrome completely!
	if st.capturePending {
		return
	}

	tok := theme.GetTokens(c.Theme())

	// 2. Floating Compact Feedback Pill (bottom-right, ONLY when FeedbackMode or active flow is on)
	if activeSurface {
		a.renderDevFloatingPill(tok)
	}

	// 3 & 4. Always keep Dialog wrappers mounted (nil body when closed) so closing/canceling
	// completes MyGo's modal exit lifecycle cleanly without corrupting modal state.
	a.renderDevDraftDialog(tok)
	a.renderDevQueueDialog(tok)
}

func (a *app) renderDevPickOverlay(tok theme.Tokens) {
	c := ui.Current()
	st := &a.devInsp
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, winH := c.Size()
	pageName, tabKind, _, _, _, leftW, rightW, leftOpen, rightOpen, _ := a.devContextSnapshot(winW, winH, tok)

	ui.Overlay(func() {
		// .Modal() ensures this capture layer sits ABOVE open Settings / Pantry / Dialog panels (UI-13).
		// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.03)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		capture := ui.Box().Key("dev-pick-surface").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(tok.Accent.Alpha(0.03))).Modal().
			HandleInput(func(ev ui.InputEvent) bool {
				defer diag.RecoverAndLog("dev-pick-input")
				// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
				switch ev.Kind {
				case ui.InputPointerMove:
					st.hoverX, st.hoverY = ev.X, ev.Y
					if st.dragging {
						st.curX, st.curY = ev.X, ev.Y
					}
					return true
				case ui.InputPointerDown:
					if ev.Button != 0 {
						st.pickActive = false
						st.dragging = false
						return true
					}
					st.dragging = true
					st.startX, st.startY = ev.X, ev.Y
					st.curX, st.curY = ev.X, ev.Y
					st.hoverX, st.hoverY = ev.X, ev.Y
					return true
				case ui.InputPointerUp:
					if !st.dragging {
						return true
					}
					st.dragging = false
					st.curX, st.curY = ev.X, ev.Y
					dx := abs32Dev(st.curX - st.startX)
					dy := abs32Dev(st.curY - st.startY)
					pickKind := "click"
					rx, ry, rw, rh := st.startX, st.startY, float32(0), float32(0)
					if dx >= 6 || dy >= 6 {
						pickKind = "drag_box"
						rx = min32Dev(st.startX, st.curX)
						ry = min32Dev(st.startY, st.curY)
						rw = dx
						rh = dy
					}
					a.beginDraftFromPickAsync(devfeedback.Rect{X: rx, Y: ry, W: rw, H: rh}, pickKind, winW, winH, tok)
					return true
				}
				return false
			})

		capture.Children(func() {
			// Crisp crosshair guides following cursor.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.hoverX > 0 && st.hoverY > 0 {
				// TODO(mygo 1.0): .Top(st.hoverY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Danger.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(st.hoverY), mygostyle.Width(mygostyle.Fill), mygostyle.Height(1), mygostyle.Background(tok.Danger.Alpha(0.35)))
				// TODO(mygo 1.0): .Left(st.hoverX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Danger.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(st.hoverX), mygostyle.Top(0), mygostyle.Width(1), mygostyle.Height(mygostyle.Fill), mygostyle.Background(tok.Danger.Alpha(0.35)))
			}

			// Live red drag marquee rectangle.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.dragging {
				rx := min32Dev(st.startX, st.curX)
				ry := min32Dev(st.startY, st.curY)
				rw := abs32Dev(st.curX - st.startX)
				rh := abs32Dev(st.curY - st.startY)
				if rw >= 4 || rh >= 4 {
					// TODO(mygo 1.0): .Left(rx) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Top(ry) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Width(rw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(rh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Danger.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(rx), mygostyle.Top(ry), mygostyle.Width(rw), mygostyle.Height(rh), mygostyle.Background(tok.Danger.Alpha(0.14)), mygostyle.BorderWidth(2), mygostyle.BorderColor(tok.Danger))
				}
			}

			// Top HUD banner showing live region & instructions.
			reg := devfeedback.DetectRegion(st.hoverX, st.hoverY, winW, winH, leftW, rightW, leftOpen, rightOpen, pageName, tabKind)
			hudText := fmt.Sprintf("反馈拾取模式 · 点击或拖拽框选页面细节 · 当前: %s (%.0f, %.0f) · Esc / 右键退出",
				reg.Label, st.hoverX, st.hoverY)
			// TODO(mygo 1.0): .Top(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Left(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(float32(tok.Spacing12)), mygostyle.Left(float32(tok.Spacing16)), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Danger)).
				Children(func() {
					components.Text(hudText).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Surface)
				})
		})
	})
}

func (a *app) renderDevFloatingPill(tok theme.Tokens) {
	c := ui.Current()
	st := &a.devInsp
	ui.Overlay(func() {
		// TODO(mygo 1.0): .Right(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Bottom(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("dev-floating-pill").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(float32(tok.Spacing16)), mygostyle.Bottom(float32(tok.Spacing12)), mygostyle.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Accent.Alpha(0.75)), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).
			Children(func() {
				kit.Badge("反馈模式", components.BadgeOptions{Tone: components.BadgeAccent})
				if components.Button("拾取细节 (Ctrl+Shift+D)", components.ButtonGhost).Clicked() {
					a.toggleDevPickMode()
				}
				delayLbl := "延迟2s(截弹窗)"
				if st.delayScheduled {
					rem := time.Until(st.delayUntil).Seconds()
					if rem < 0 {
						rem = 0
					}
					delayLbl = fmt.Sprintf("%.1fs后拾取…", rem)
				}
				if components.Button(delayLbl, components.ButtonGhost).Clicked() {
					a.scheduleDelayedDevPick(2 * time.Second)
				}
				queueLabel := fmt.Sprintf("队列 (%d)", len(st.issues))
				if strings.TrimSpace(st.pendingCrashLog) != "" {
					queueLabel = fmt.Sprintf("⚠ 队列 (%d+崩溃)", len(st.issues))
				}
				if components.Button(queueLabel, components.ButtonSecondary).Clicked() {
					st.queueOpen = !st.queueOpen
				}
				if len(st.issues) > 0 || strings.TrimSpace(st.pendingCrashLog) != "" {
					if components.Button("导出 .zip…", components.ButtonGhost).Clicked() && !st.uploading {
						a.exportDevFeedbackBundle(tok)
					}
					if a.devUploadConfigured() {
						btnLbl := "提交给开发者"
						if st.uploading {
							btnLbl = "上传中…"
						}
						if components.Button(btnLbl, components.ButtonPrimary).Clicked() && !st.uploading {
							a.uploadDevFeedbackBundleAsync(tok)
						}
					}
				}
				if st.exportBanner != "" {
					components.Text(st.exportBanner).FontSize(float32(tok.TextMeta)).TextColor(tok.Success)
				}
				if st.exportErr != "" {
					components.Text(st.exportErr).FontSize(float32(tok.TextMeta)).TextColor(tok.Danger)
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.IconButton(c.Key("fb-pill-close"), lucide.X(), "退出反馈模式", components.IconButtonCompact).Clicked() {
					a.setFeedbackMode(false)
				}
			})
	})
}

func (a *app) renderDevDraftDialog(tok theme.Tokens) {
	c := ui.Current()
	st := &a.devInsp
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !st.draftOpen {
		ui.Box().Key("dev-draft-dlg-host").Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			components.Dialog(c.Key("dev-draft-dlg"), &st.draftOpen, components.DialogOptions{
				Label: "记录 UI 细节问题",
			}, nil)
		})
		return
	}
	open := st.draftOpen
	ui.Box().Key("dev-draft-dlg-host").Children(func() {
		components.Dialog(c.Key("dev-draft-dlg"), &open, components.DialogOptions{
			Label: "记录 UI 细节问题",
		}, func(panel ui.Element) {
			panel.Width(540).Padding(float32(tok.Spacing16)).Gap(float32(tok.Spacing12)).
				Background(tok.Surface).Border(1, tok.BorderStrong)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					kit.Badge("可视化反馈拾取", components.BadgeOptions{Tone: components.BadgeAccent})
					components.Text(st.draftRegion.Label).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
					ui.Spacer()
					coord := fmt.Sprintf("(%.0f, %.0f, %.0f×%.0f DIP)", st.draftRect.X, st.draftRect.Y, st.draftRect.W, st.draftRect.H)
					components.Text(coord).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
				})

				if st.draftCaptureErr != "" {
					components.Text(st.draftCaptureErr).FontSize(float32(tok.TextMeta)).TextColor(tok.Warning)
				} else if len(st.draftFullPNG) > 0 {
					components.Text(fmt.Sprintf("✓ 已捕获无遮挡红框全图 + 2x 局部放大图 (%d×%d px) · 保存即实时落盘", st.draftImgW, st.draftImgH)).
						FontSize(float32(tok.TextMeta)).TextColor(tok.Success)
				}

				// Category chips
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					components.Text("分类:").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
					for _, cat := range devCategories {
						style := components.ButtonSecondary
						if st.draftCategory == cat {
							style = components.ButtonPrimary
						}
						if components.Button(c.Key("cat-"+cat), cat, style).Clicked() {
							st.draftCategory = cat
						}
					}
				})

				// Severity chips
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Wrap(true), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					components.Text("严重度:").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
					for _, sev := range devSeverities {
						style := components.ButtonSecondary
						if st.draftSeverity == sev {
							style = components.ButtonPrimary
						}
						if components.Button(c.Key("sev-"+sev), sev, style).Clicked() {
							st.draftSeverity = sev
						}
					}
				})

				// Suggestion input
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing4))).Children(func() {
					components.Text("修改建议（具体说明你看到的界面问题与期望效果）").
						FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text)
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.draftSuggestion in a *ui.Signal and pass it
					ui.TextInput(&st.draftSuggestion).
						Placeholder("例如：此处按钮右边文字被裁切，建议加宽内边距或缩短文案…").Key("dev-suggestion-input").
						Style(mygostyle.Width(mygostyle.Fill))

				})

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.End), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button(c.Key("dev-draft-cancel"), "取消", components.ButtonGhost).Clicked() {
						open = false
					}
					if components.Button(c.Key("dev-draft-save-cont"), "保存并继续拾取", components.ButtonSecondary).Clicked() {
						a.commitDraftIssue(tok)
						open = false
						st.pickActive = true
					}
					if components.Button(c.Key("dev-draft-save"), "保存此条", components.ButtonPrimary).Clicked() {
						a.commitDraftIssue(tok)
						open = false
					}
				})
			})
		})
	})
	st.draftOpen = open
}

func (a *app) renderDevQueueDialog(tok theme.Tokens) {
	c := ui.Current()
	st := &a.devInsp
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !st.queueOpen {
		ui.Box().Key("dev-queue-dlg-host").Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			components.Dialog(c.Key("dev-queue-dlg"), &st.queueOpen, components.DialogOptions{
				Label: "可视化截图标注反馈队列",
			}, nil)
		})
		return
	}
	open := st.queueOpen
	ui.Box().Key("dev-queue-dlg-host").Children(func() {
		components.Dialog(c.Key("dev-queue-dlg"), &open, components.DialogOptions{
			Label: "可视化截图标注反馈队列",
		}, func(panel ui.Element) {
			panel.Width(640).Padding(float32(tok.Spacing16)).Gap(float32(tok.Spacing12)).
				Background(tok.Surface).Border(1, tok.BorderStrong)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing12))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					components.Text(fmt.Sprintf("已记录 %d 条 UI 反馈（每条实时落盘）", len(st.issues))).
						FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
					ui.Spacer()
					if st.liveMDPath != "" {
						if components.Button("打开实时目录", components.ButtonGhost).Clicked() {
							revealInFileManager(st.liveMDPath, filepath.Dir(st.liveMDPath))
						}
					}
					if components.Button("延迟2s截弹窗", components.ButtonGhost).Clicked() {
						a.scheduleDelayedDevPick(2 * time.Second)
					}
					if components.Button("+ 继续拾取", components.ButtonSecondary).Clicked() {
						st.queueOpen = false
						st.pickActive = true
					}
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if strings.TrimSpace(st.pendingCrashLog) != "" {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.DangerBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Danger), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
						msg := "检测到上次会话异常退出，已自动捕获完整脱敏崩溃堆栈，提交或导出时将一并附带。"
						if st.pendingCrashSummary != "" {
							msg = fmt.Sprintf("检测到上次异常退出（%s）— 已保留批注并自动附带崩溃日志。", st.pendingCrashSummary)
						}
						components.Text(msg).FontSize(float32(tok.TextMeta)).TextColor(tok.DangerText).Grow(1).MinWidth(0)
					})
				}

				// Tester name row so incoming bundles in the private feedback repo are easy to identify
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					components.Text("测试者昵称:").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).Shrink(0)
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(mygostyle.Width(float32(tok.Spacing48) * 4)).Children(func() {
						components.TextBox(c.Key("dev-tester-name"), &st.testerName, components.TextBoxOptions{}).
							Placeholder("如：小王 / Alice（方便开发者归类回复）")
					})
					ui.Spacer()
					if st.liveMDPath != "" {
						components.Text("实时落盘已开启").FontSize(float32(tok.TextMeta)).TextColor(tok.Success)
					}
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(st.issues) == 0 {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing16)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated)).Children(func() {
						components.Text("暂无记录。点击「+ 继续拾取」或按 Ctrl+Shift+D 框选页面细节即可开始记录。").
							FontSize(float32(tok.TextBody)).TextColor(tok.TextMuted)
					})
				} else {
					ui.ScrollView().Key("dev-queue-scroll").Style(mygostyle.Width(mygostyle.Fill), mygostyle.MaxHeight(320)).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
							deleteIdx := -1
							for idx, it := range st.issues {
								i := idx
								item := it
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Key("dev-issue-"+item.ID).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), mygostyle.Radius(float32(tok.ControlRadius)), mygostyle.Background(tok.Elevated), mygostyle.BorderWidth(1), mygostyle.BorderColor(tok.Border), mygostyle.Gap(float32(tok.Spacing4))).
									Children(func() {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
											kit.Badge(item.ID, components.BadgeOptions{Tone: components.BadgeAccent})
											kit.Badge(item.Severity, components.BadgeOptions{Tone: components.BadgeWarning})
											kit.Badge(item.Category, components.BadgeOptions{Tone: components.BadgeNeutral})
											components.Text(item.Region.Label).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text)
											ui.Spacer()
											if components.Button(c.Key("del-"+item.ID), "删除", components.ButtonGhost).Clicked() {
												deleteIdx = i
											}
										})
										sugg := item.Suggestion
										if sugg == "" {
											sugg = "（未填写建议）"
										}
										components.Text(sugg).FontSize(float32(tok.TextBody)).TextColor(tok.Text)
									})
							}
							if deleteIdx >= 0 && deleteIdx < len(st.issues) {
								st.issues = append(st.issues[:deleteIdx], st.issues[deleteIdx+1:]...)
								a.syncLiveSessionAfterMutation(tok)
							}
						})
					})
				}

				if st.exportErr != "" {
					components.Text(st.exportErr).FontSize(float32(tok.TextMeta)).TextColor(tok.Danger)
				}
				if st.exportBanner != "" {
					components.Text(st.exportBanner).FontSize(float32(tok.TextMeta)).TextColor(tok.Success)
				}

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.End), mygostyle.Gap(float32(tok.Spacing8))).Children(func() {
					if len(st.issues) > 0 {
						if components.Button("清空队列", components.ButtonGhost).Clicked() {
							st.issues = nil
							st.exportBanner = ""
							st.exportErr = ""
							a.syncLiveSessionAfterMutation(tok)
						}
					}
					if components.Button(c.Key("dev-queue-close"), "关闭", components.ButtonSecondary).Clicked() {
						open = false
					}
					if len(st.issues) > 0 || strings.TrimSpace(st.pendingCrashLog) != "" {
						if components.Button(c.Key("dev-queue-export"), "导出 .zip…", components.ButtonSecondary).Clicked() && !st.uploading {
							a.exportDevFeedbackBundle(tok)
						}
						if a.devUploadConfigured() {
							upLbl := "一键提交给开发者"
							if st.uploading {
								upLbl = "正在上传…"
							}
							if components.Button(c.Key("dev-queue-upload"), upLbl, components.ButtonPrimary).Clicked() && !st.uploading {
								a.uploadDevFeedbackBundleAsync(tok)
							}
						}
					}
				})
			})
		})
	})
	st.queueOpen = open
}

func min32Dev(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func abs32Dev(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
