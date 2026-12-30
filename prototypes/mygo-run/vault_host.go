package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterNous/pkg/tx"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/astercore"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/diag"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/internal/vivarium"
)

const releaseBlankTemplateDoc = `---
title: 空白实验
stage: planned
---

`

func isBlankTemplateRelPath(rel string) bool {
	sl := strings.ToLower(filepath.ToSlash(strings.TrimSpace(rel)))
	return sl == "空白实验.md" || strings.HasSuffix(sl, "/空白实验.md")
}

func isLegacyBloatedBlankTemplate(src string) bool {
	return strings.Contains(src, "新空白实验（AsterML v2）") ||
		strings.Contains(src, "id: exp-blank") ||
		strings.Contains(src, "experimental_unit: sample") ||
		strings.Contains(src, "blk-blank-note") ||
		strings.Contains(src, "分组与器材已核对完毕")
}

func defaultTemplateSeeds() map[string]string {
	return map[string]string{
		"空白实验.md": releaseBlankTemplateDoc,
	}
}

func classicWetLabTemplateSeeds() map[string]string {
	return map[string]string{
		"CCK-8 细胞活力测定.md": `---
title: CCK-8 细胞活力测定
stage: planned
tags: [CCK-8, 细胞活力]
---

# CCK-8 细胞活力测定

> [!info] 测定要点
> 96 孔板外围孔加入无菌 PBS 防止边缘蒸发，每组保留无细胞培养基空白对照用于扣本底。

<step day="0" duration="45m" mode="hands_on">
### 细胞接种与贴壁

- [ ] 消化计数并按 $5 \times 10^3$ cells/孔接种于 96 孔板（100 µL/孔）
- [ ] 外围孔加入 100 µL 无菌 PBS 防止边缘蒸发
- [ ] 37 °C、5% CO₂ 培养箱过夜贴壁
</step>

<step day="1" duration="30m" mode="hands_on">
### 加药处理与 CCK-8 显色

- [ ] 按分组梯度配制药物工作液并更换培养基
- [ ] 每孔加入 10 µL CCK-8 检测试剂，37 °C 避光孵育 1–2 h
- [ ] 酶标仪 450 nm 测定吸光度 OD 值并保存原始 CSV
</step>
`,
		"Western Blot 蛋白免疫印迹.md": `---
title: Western Blot 蛋白免疫印迹
stage: planned
tags: [Western Blot, 蛋白免疫印迹]
---

# Western Blot 蛋白免疫印迹

> [!info] 测定要点
> 裂解全程冰上操作并现配蛋白酶/磷酸酶抑制剂；同一批膜优先完成内参显影核对。

<step day="0" duration="1h" mode="hands_on">
### 蛋白裂解与定量

- [ ] 预冷 PBS 润洗细胞后加入含蛋白酶/磷酸酶抑制剂的 RIPA 裂解液
- [ ] 4 °C 12000 rpm 离心 15 min，取上清 BCA 定量
- [ ] 加入 5× Loading Buffer，95 °C 变性 5 min
</step>

<step day="0" duration="3h" mode="hands_on">
### 电泳、转膜与封闭

- [ ] 上样 20–30 µg 总蛋白，恒压电泳分离
- [ ] 冰浴湿法转膜至 PVDF 膜，5% 脱脂奶粉室温封闭 1 h
- [ ] 稀释一抗，4 °C 摇床过夜孵育
</step>

<step day="1" duration="1h30m" mode="hands_on">
### 洗膜、二抗孵育与显影

- [ ] TBST 洗膜 3×10 min，室温孵育二抗 1 h
- [ ] TBST 洗膜 3×10 min 后 ECL 化学发光显影并归档原图
</step>
`,
		"RT-qPCR 相对定量.md": `---
title: RT-qPCR 相对定量
stage: planned
tags: [RT-qPCR, 基因表达]
---

# RT-qPCR 相对定量

> [!info] 测定要点
> 全程使用无 RNase 耗材并冰上操作；每个靶基因设置无模板阴性对照（NTC）与至少 3 个复孔。

<step day="0" duration="1h30m" mode="hands_on">
### 总 RNA 提取与逆转录

- [ ] 按试剂盒提取总 RNA，测定 A260/A280 与浓度
- [ ] 统一投入 1 µg 总 RNA 去除基因组 DNA 并完成逆转录
</step>

<step day="0" duration="2h" mode="hands_on">
### qPCR 扩增与 ΔΔCt 分析

- [ ] 配制 20 µL 反应体系（每组至少 3 个复孔，含 NTC 阴性对照）
- [ ] 核对熔解曲线单峰，以 GAPDH/β-actin 为内参计算 $2^{-\Delta\Delta C_t}$
</step>
`,
		"标准细胞换液与传代.md": `---
title: 标准细胞换液与传代
stage: planned
tags: [细胞培养, 传代]
---

# 标准细胞换液与传代

> [!info] 操台要点
> 培养基与 PBS 提前 37 °C 水浴预温，记录传代比例、代次与汇合度。

<step day="0" duration="30m" mode="hands_on">
### 细胞状态检查与传代

- [ ] 镜检细胞汇合度与形态，确认无污染及支原体异常
- [ ] 弃旧培养基，预温 PBS 轻柔润洗 1–2 次
- [ ] 加入适量胰酶 37 °C 消化至细胞变圆脱离，完全培养基终止
- [ ] 1000 rpm 离心 3–5 min，重悬并按目标比例分瓶标记代次
</step>
`,
	}
}

type vaultPrefs struct {
	LastVaultRoot string   `json:"lastVaultRoot,omitempty"`
	RecentVaults  []string `json:"recentVaults,omitempty"`
	UsingSandbox  bool     `json:"usingSandbox,omitempty"`
}

func vaultPrefsPath() string {
	dir := workspaceDataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "vault-prefs.json")
}

func loadVaultPrefs() vaultPrefs {
	p := vaultPrefsPath()
	if p == "" {
		return vaultPrefs{}
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return vaultPrefs{}
	}
	var prefs vaultPrefs
	if json.Unmarshal(raw, &prefs) != nil {
		return vaultPrefs{}
	}
	return prefs
}

func saveVaultPrefs(prefs vaultPrefs) {
	p := vaultPrefsPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if raw, err := json.MarshalIndent(prefs, "", "  "); err == nil {
		_ = asterdoc.WriteFileAtomic(p, raw)
	}
}

func isSandboxVaultPath(root string) bool {
	if strings.TrimSpace(root) == "" {
		return false
	}
	clean := filepath.Clean(root)
	// Explicit ASTERLAB_VAULT_DIR is a user/automation-configured custom vault,
	// never the built-in temporary sandbox vault.
	if envDir := strings.TrimSpace(os.Getenv("ASTERLAB_VAULT_DIR")); envDir != "" {
		if strings.EqualFold(clean, filepath.Clean(envDir)) {
			return false
		}
		home, _ := os.UserHomeDir()
		cfgDir, _ := os.UserConfigDir()
		var builtin string
		switch {
		case runtime.GOOS == "ios" && strings.TrimSpace(home) != "":
			builtin = filepath.Join(home, "Documents", "AsterLab")
		case runtime.GOOS == "ios" && strings.TrimSpace(cfgDir) != "":
			builtin = filepath.Join(cfgDir, "AsterLab")
		case runtime.GOOS == "android" && strings.TrimSpace(home) != "":
			builtin = filepath.Join(home, "AsterLab")
		case runtime.GOOS == "android" && strings.TrimSpace(cfgDir) != "":
			builtin = filepath.Join(cfgDir, "AsterLab")
		case strings.TrimSpace(os.Getenv("LOCALAPPDATA")) != "":
			builtin = filepath.Join(os.Getenv("LOCALAPPDATA"), "AsterLab", "vault")
		case strings.TrimSpace(home) != "":
			builtin = filepath.Join(home, "AsterLab")
		default:
			builtin = filepath.Join(".", "AsterLabVault")
		}
		return strings.EqualFold(clean, filepath.Clean(builtin))
	}
	return strings.EqualFold(clean, filepath.Clean(vault.DefaultVaultDir()))
}

func loadLastVaultRoot() string {
	if strings.TrimSpace(os.Getenv("ASTERLAB_VAULT_DIR")) != "" {
		return ""
	}
	prefs := loadVaultPrefs()
	root := strings.TrimSpace(prefs.LastVaultRoot)
	if root == "" {
		return ""
	}
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		return root
	}
	return ""
}

func saveLastVaultRoot(root string) {
	root = strings.TrimSpace(root)
	if root == "" {
		return
	}
	clean := filepath.Clean(root)
	prefs := loadVaultPrefs()
	prefs.LastVaultRoot = clean
	prefs.UsingSandbox = isSandboxVaultPath(clean)
	next := []string{clean}
	for _, old := range prefs.RecentVaults {
		oc := filepath.Clean(strings.TrimSpace(old))
		if oc == "" || strings.EqualFold(oc, clean) {
			continue
		}
		next = append(next, oc)
		if len(next) >= 8 {
			break
		}
	}
	prefs.RecentVaults = next
	saveVaultPrefs(prefs)
}

func buildRecentVaultEntries(cur string) (bool, []shell.RecentVaultEntry) {
	cur = filepath.Clean(cur)
	sandboxCur := isSandboxVaultPath(cur)
	prefs := loadVaultPrefs()
	seen := map[string]bool{}
	var out []shell.RecentVaultEntry
	addPath := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		if info, err := os.Stat(clean); err != nil || !info.IsDir() {
			return
		}
		seen[key] = true
		name := filepath.Base(clean)
		sandbox := isSandboxVaultPath(clean)
		if sandbox {
			name = "临时体验库"
		}
		out = append(out, shell.RecentVaultEntry{
			Name:    name,
			Path:    clean,
			Active:  cur != "" && strings.EqualFold(cur, clean),
			Sandbox: sandbox,
		})
	}
	if cur != "" && cur != "." {
		addPath(cur)
	}
	for _, p := range prefs.RecentVaults {
		addPath(p)
	}
	// Discover sibling Vault folders under the default documents directory (e.g. iOS Files imports).
	if defDir := strings.TrimSpace(vault.DefaultVaultDir()); defDir != "" {
		parentDir := filepath.Dir(defDir)
		if entries, err := os.ReadDir(parentDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
					continue
				}
				cand := filepath.Join(parentDir, ent.Name())
				if _, stErr := os.Stat(filepath.Join(cand, vault.SystemDirName)); stErr == nil {
					addPath(cand)
					continue
				}
				if subEntries, sErr := os.ReadDir(cand); sErr == nil {
					for _, se := range subEntries {
						if !se.IsDir() && vault.IsNoteFileName(se.Name()) {
							addPath(cand)
							break
						}
					}
				}
			}
		}
	}
	return sandboxCur, out
}

func (a *app) syncRecentVaultsToShell() {
	if a.shell == nil {
		return
	}
	cur := ""
	if a.vault != nil {
		cur = filepath.Clean(a.vault.Root)
	}
	sandbox, out := buildRecentVaultEntries(cur)
	a.shell.IsTempSandboxVault = sandbox
	a.shell.RecentVaults = out
}

func formatVaultInitError(err error) string {
	if err == nil {
		return ""
	}
	lower := strings.ToLower(err.Error())
	if errors.Is(err, os.ErrPermission) ||
		strings.Contains(lower, "access is denied") ||
		strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "read-only file system") ||
		strings.Contains(lower, "拒绝访问") ||
		strings.Contains(lower, "cannot write") {
		return fmt.Sprintf("目录无写入权限，请选择其他可写目录或检查系统权限（%v）", err)
	}
	return fmt.Sprintf("初始化本地实验库失败：%v", err)
}

func (a *app) initVaultWorkspace(vaultRoot string) error {
	firstRunNoVault := false
	if strings.TrimSpace(vaultRoot) == "" {
		if saved := loadLastVaultRoot(); saved != "" {
			vaultRoot = saved
		} else if strings.TrimSpace(os.Getenv("ASTERLAB_VAULT_DIR")) == "" && !testing.Testing() {
			firstRunNoVault = true
		}
	}
	v, err := vault.Open(vaultRoot)
	if err != nil {
		return err
	}
	_ = v.SeedAgentGuide()
	// Only migrate legacy `%LOCALAPPDATA%/AsterLab/data/experiments` into the default
	// built-in Vault; never pollute user-chosen / freshly created Vault directories.
	if dataDir := workspaceDataDir(); dataDir != "" &&
		strings.EqualFold(filepath.Clean(v.Root), filepath.Clean(vault.DefaultVaultDir())) {
		_, _ = v.MigrateLegacyExperiments(dataDir)
	}
	a.stopInstrumentWatcher()
	a.stopVaultWatcher()
	a.stopActiveLANHost()
	if a.docStore != nil {
		for _, ld := range a.docStore.Docs {
			if ld != nil && ld.Dirty {
				_ = ld.Flush()
			}
		}
	}
	if a.vaultIndex != nil {
		_ = a.vaultIndex.FlushCache()
	}
	a.newExpFolder = ""
	a.vault = v
	a.filePreviewCache = nil
	a.syncVaultCustomComponents()
	a.resetDevFeedbackDirCache()
	a.vaultIndex = vault.NewVaultIndex(v)
	a.docStore = vault.NewDocStore(v)
	a.ensureLiveViewsMap()
	a.writebackBoundFromTab = false
	a.prevActiveTabKind = 0
	a.prevActiveFilePath = ""
	a.lastWorkbenchSourceKind = 0
	a.lastWorkbenchSourceFile = ""
	a.designSelected = ""
	a.scrollToStepID = ""
	a.docActiveSelection = nil
	a.sealedDocCache = nil
	a.pendingNousInsert = nil
	a.watchIngestPending = nil
	a.watchIngestPendingDismissed = ""
	a.clearDocSelectedSteps()
	if a.tools != nil {
		a.tools.ClearWritebackTarget()
		a.tools.ResetPantryState()
		a.tools.PantryExportDir = filepath.Join(v.Root, "exports")
		a.tools.Callbacks.SavePantryFile = a.savePantryExport
	}

	if a.shell != nil {
		a.shell.Error = ""
		a.shell.VaultPathInput = v.Root
		a.shell.IsDocumentSealed = a.isDocumentSealed
		a.shell.TemplateFolder = v.TemplateFolder()
		a.shell.FolderTemplates = v.Config.FolderTemplates
		a.shell.PinnedNotes = append([]string(nil), v.Config.PinnedNotes...)
		a.shell.VaultLauncherSeedDemo = true
		mobileNative := runtime.GOOS == "ios" || runtime.GOOS == "android"
		if firstRunNoVault {
			if mobileNative {
				saveLastVaultRoot(v.Root)
			} else {
				a.shell.VaultLauncherOpen = true
			}
		}
		a.shell.HideAssetsInTree = v.Config.HideAssetsInTree
		a.shell.DefaultProjectDir = v.Config.DefaultProjectDir
		a.shell.ThemeSource = v.Config.ThemeSource
		lgVal := true
		if v.Config.LiquidGlass != nil {
			lgVal = *v.Config.LiquidGlass
		}
		a.shell.SetInitialThemeLook(v.Config.ThemePreset, lgVal)
		a.shell.TextScale = v.Config.TextScale
		a.shell.Density = v.Config.Density
		a.shell.ReduceMotion = v.Config.ReduceMotion
		a.shell.FeedbackMode = v.Config.FeedbackMode
		a.shell.DefaultOpenMode = v.Config.DefaultOpenMode
		a.shell.DefaultPlateFormat = v.Config.DefaultPlateFormat
		a.shell.DefaultExcessPct = v.Config.DefaultExcessPct
		if v.Config.AutoArchiveAssets != nil {
			a.shell.AutoArchiveAssets = *v.Config.AutoArchiveAssets
		} else {
			a.shell.AutoArchiveAssets = true
		}
		if len(v.Config.Hotkeys) > 0 {
			a.shell.Hotkeys = v.Config.Hotkeys
		}
		autoHide := true
		if v.Config.MobileAutoHideDock != nil {
			autoHide = *v.Config.MobileAutoHideDock
		}
		editTb := true
		if v.Config.MobileEditToolbar != nil {
			editTb = *v.Config.MobileEditToolbar
		}
		a.shell.SetInitialMobilePrefs(v.Config.MobilePullAction, autoHide, editTb)
		a.shell.SyncThemeLook()
		a.shell.ResetWorkspaceForVault()
		a.wireShellAuthoring()
		a.wireObsidianTemplateAndCreationCallbacks()
		a.wireScientificNotebookV2Callbacks()
		var persist shell.WorkspacePersistState
		if err := v.LoadWorkspaceJSON(&persist); err == nil {
			rewroteLegacy := rewriteLegacyAsterMLTabsInPane(persist.RootPane)
			repaired := a.shell.RestorePersistState(persist)
			pruned := a.shell.PruneMissingFileTabs(func(rel string) bool {
				_, statErr := os.Stat(v.AbsPath(rel))
				return statErr == nil
			})
			if rewroteLegacy || repaired || pruned {
				a.saveVaultWorkspace()
			}
		}
		a.syncPrevActiveTabFromShell()
	}
	if !testing.Testing() && a.vault != nil {
		if existingTpls, tErr := a.vault.ListTemplates(); tErr == nil && len(existingTpls) == 0 {
			_, _ = a.seedDefaultTemplatesIntoFolder()
		}
	}
	a.refreshVaultTreeAndCalendar()
	if firstRunNoVault && (runtime.GOOS == "ios" || runtime.GOOS == "android") && a.vault != nil {
		hasExp := false
		if a.shell != nil {
			for _, f := range a.shell.VaultFiles {
				if !f.IsTemplate && !f.IsAsset && vault.IsNoteFileName(f.RelPath) {
					hasExp = true
					break
				}
			}
		}
		if !hasExp {
			a.openOrSeedUserGuideDoc()
		}
	}
	a.loadAndWireWatchIngest()
	if !testing.Testing() {
		a.startVaultWatcher()
	}
	if testing.Testing() {
		a.syncRecentVaultsToShell()
		a.lastVaultSig, a.lastPantrySig = computeVaultDiskSignatures(v.Root)
	} else {
		root := v.Root
		sh := a.shell
		go func() {
			sandbox, recent := buildRecentVaultEntries(root)
			vaultSig, pantrySig := computeVaultDiskSignatures(root)
			a.postUI(func() {
				if a.vault != v {
					return
				}
				if a.shell == sh && sh != nil {
					sh.IsTempSandboxVault = sandbox
					sh.RecentVaults = recent
					sh.Invalidate()
				}
				if a.lastVaultSig == "" {
					a.lastVaultSig = vaultSig
				}
				if a.lastPantrySig == "" {
					a.lastPantrySig = pantrySig
				}
			})
		}()
	}
	return nil
}

func (a *app) saveVaultSettingsFromShell() {
	if a.vault == nil || a.shell == nil {
		return
	}
	a.vault.Config.HideAssetsInTree = a.shell.HideAssetsInTree
	a.vault.Config.DefaultProjectDir = a.shell.DefaultProjectDir
	a.vault.Config.ThemeSource = a.shell.ThemeSource
	a.vault.Config.ThemePreset = a.shell.ThemePreset
	lg := a.shell.LiquidGlass
	a.vault.Config.LiquidGlass = &lg
	a.vault.Config.TextScale = a.shell.TextScale
	a.vault.Config.Density = a.shell.Density
	a.vault.Config.ReduceMotion = a.shell.ReduceMotion
	a.vault.Config.FeedbackMode = a.shell.FeedbackMode
	a.vault.Config.DefaultOpenMode = a.shell.DefaultOpenMode
	a.vault.Config.DefaultPlateFormat = a.shell.DefaultPlateFormat
	a.vault.Config.DefaultExcessPct = a.shell.DefaultExcessPct
	autoArch := a.shell.AutoArchiveAssets
	a.vault.Config.AutoArchiveAssets = &autoArch
	if len(a.shell.Hotkeys) > 0 {
		a.vault.Config.Hotkeys = a.shell.Hotkeys
	}
	a.vault.Config.MobilePullAction = a.shell.MobilePullAction
	autoHide := a.shell.MobileAutoHideDock
	a.vault.Config.MobileAutoHideDock = &autoHide
	editTb := a.shell.MobileEditToolbar
	a.vault.Config.MobileEditToolbar = &editTb
	_ = a.vault.SaveConfig()
}

func (a *app) refreshVaultTreeAndCalendar() {
	if a.vault == nil || a.shell == nil {
		return
	}
	tree, files, err := a.vault.ScanTree()
	if err != nil {
		return
	}
	a.shell.VaultTree = tree
	a.shell.VaultFiles = files
	a.shell.VaultFolders = a.vault.ProjectFolders()
	a.shell.TemplateFolder = a.vault.TemplateFolder()
	a.shell.PinnedNotes = append([]string(nil), a.vault.Config.PinnedNotes...)
	a.shell.TrashItems = a.vault.ListTrash()
	if a.shell.PruneMissingFileTabs(func(rel string) bool {
		_, statErr := os.Stat(a.vault.AbsPath(rel))
		return statErr == nil
	}) {
		a.saveVaultWorkspace()
	}
	if a.vaultIndex != nil {
		_ = a.vaultIndex.RefreshWithEntries(files)
		a.vaultIndex.WarmSearchIndexAsync()
		a.shell.VaultTimers = a.vaultIndex.ActiveTimers()
		a.shell.TodayAgenda = a.vaultIndex.TodayAgenda(time.Now())
		a.shell.VaultTagsByPath = a.vaultIndex.TagsByPath()
	}

	var exps []shell.ExperimentItem
	var designs []shell.DesignItem
	for _, f := range files {
		if f.IsTemplate || f.IsAsset || !vault.IsNoteFileName(f.RelPath) {
			continue
		}
		stage := shell.StageReady
		switch f.Status {
		case "in_progress":
			stage = shell.StageInProgress
		case "completed":
			stage = shell.StageCompleted
		}
		folder := f.Folder
		if folder == "" {
			folder = "根目录"
		}
		durMin := 0
		dayBadge := ""
		spanDays := 0
		resumeStepID := ""
		docDuration := f.Duration
		endDateYMD := f.Date
		startTimeSet := strings.TrimSpace(f.StartTime) != ""
		var daySteps []shell.CalendarDayStep

		var idxDoc vault.IndexedDoc
		hasIdxDoc := false
		if a.vaultIndex != nil {
			idxDoc, hasIdxDoc = a.vaultIndex.DocByRelPath(f.RelPath)
		}
		minDate := f.Date
		maxDate := f.Date
		primaryHandsOnMin := 0
		hasPrimaryStepOnDate := false
		if hasIdxDoc {
			if strings.TrimSpace(idxDoc.Duration) != "" {
				docDuration = strings.TrimSpace(idxDoc.Duration)
			}
			if strings.TrimSpace(idxDoc.EndDate) != "" && idxDoc.EndDate > maxDate {
				maxDate = idxDoc.EndDate
			}
			if idxDoc.SpanDays > spanDays {
				spanDays = idxDoc.SpanDays
			}
			startTimeSet = idxDoc.StartTimeSet

			for _, ss := range idxDoc.StepSummaries {
				if ss.Status == string(asterdoc.StepSkipped) {
					continue
				}
				effRFC := ss.PlannedAtRFC
				if ss.ForecastAtRFC != "" {
					effRFC = ss.ForecastAtRFC
				}
				effDate := strings.TrimSpace(ss.DateYMD)
				atHHMM := strings.TrimSpace(ss.AtHHMM)
				startMin := -1
				if atHHMM != "" {
					if hh, mm, ok := parseClockHM(atHHMM); ok {
						startMin = hh*60 + mm
					}
				}
				if effRFC != "" {
					if ts, err := time.Parse(time.RFC3339, effRFC); err == nil {
						locTS := ts.In(time.Local)
						if effDate == "" {
							effDate = locTS.Format("2006-01-02")
						}
						if startMin < 0 && idxDoc.StartTimeSet {
							atHHMM = locTS.Format("15:04")
							startMin = locTS.Hour()*60 + locTS.Minute()
						}
					}
				}
				if effDate != "" {
					if minDate == "" || effDate < minDate {
						minDate = effDate
					}
					if maxDate == "" || effDate > maxDate {
						maxDate = effDate
					}
					if effDate == f.Date {
						hasPrimaryStepOnDate = true
						primaryHandsOnMin += ss.HandsOnMin
					}
				}
				dayOff := 0
				if ss.DayOffset != nil {
					dayOff = *ss.DayOffset
				}
				stepStatus := "todo"
				switch asterdoc.StepStatus(ss.Status) {
				case asterdoc.StepCompleted:
					stepStatus = "done"
				case asterdoc.StepInProgress:
					stepStatus = "in_progress"
				}
				actKind := "hands_on"
				if strings.EqualFold(strings.TrimSpace(ss.ActionKind), string(asterdoc.ActionWait)) {
					actKind = "wait"
				}
				stepDurMin := 0
				if ss.HasDuration {
					stepDurMin = ss.DurationMin
					if stepDurMin == 0 && ss.DurationSec > 0 {
						stepDurMin = (ss.DurationSec + 59) / 60
					}
				}
				daySteps = append(daySteps, shell.CalendarDayStep{
					StepID:      ss.StepID,
					Title:       ss.Title,
					DateYMD:     effDate,
					DayOffset:   dayOff,
					AtHHMM:      atHHMM,
					StartMin:    startMin,
					HasDuration: ss.HasDuration,
					DurationMin: stepDurMin,
					ActionKind:  actKind,
					Status:      stepStatus,
				})
			}
			if hasPrimaryStepOnDate {
				durMin = primaryHandsOnMin
			} else if idxDoc.HandsOnMin <= 480 {
				durMin = idxDoc.HandsOnMin
			}
			if minDate != "" && maxDate != "" && maxDate > minDate {
				if minT, err1 := time.ParseInLocation("2006-01-02", minDate, time.Local); err1 == nil {
					if maxT, err2 := time.ParseInLocation("2006-01-02", maxDate, time.Local); err2 == nil {
						if span := int(math.Round(maxT.Sub(minT).Hours()/24)) + 1; span > spanDays {
							spanDays = span
						}
					}
				}
			}
			if spanDays > 1 {
				dayBadge = "D0"
			}
			endDateYMD = maxDate
			resumeStepID = vault.SelectResumeStepFromSummaries(idxDoc.StepSummaries, time.Now())
		}

		exps = append(exps, shell.ExperimentItem{
			ID:           f.RelPath,
			DesignID:     f.RelPath,
			FilePath:     f.RelPath,
			Folder:       folder,
			Title:        f.Title,
			Date:         f.Date,
			StartHour:    f.StartHour,
			DurationMin:  durMin,
			Stage:        stage,
			Summary:      folder,
			FileName:     filepath.Base(f.RelPath),
			ResumeStepID: resumeStepID,
			DayBadge:     dayBadge,
			SpanDays:     spanDays,
			Duration:     docDuration,
			EndDateYMD:   endDateYMD,
			StartTimeSet: startTimeSet,
			DaySteps:     daySteps,
		})

		// Project cross-day derived step items onto Calendar without duplicating the primary day.
		if hasIdxDoc && stage != shell.StageCompleted {
			primaryDateT, hasPrimaryDateT := time.ParseInLocation("2006-01-02", f.Date, time.Local)
			for _, ss := range idxDoc.StepSummaries {
				if ss.Status == string(asterdoc.StepCompleted) || ss.Status == string(asterdoc.StepSkipped) {
					continue
				}
				effRFC := ss.PlannedAtRFC
				isForecast := false
				if ss.ForecastAtRFC != "" {
					effRFC = ss.ForecastAtRFC
					isForecast = ss.ForecastAtRFC != ss.PlannedAtRFC
				}
				if effRFC == "" {
					continue
				}
				ts, err := time.Parse(time.RFC3339, effRFC)
				if err != nil {
					continue
				}
				localTS := ts.In(time.Local)
				effDate := localTS.Format("2006-01-02")
				if effDate == "" || effDate == f.Date {
					continue
				}
				stepBadge := ""
				if hasPrimaryDateT == nil {
					if effDateT, dErr := time.ParseInLocation("2006-01-02", effDate, time.Local); dErr == nil {
						if dayDelta := int(math.Round(effDateT.Sub(primaryDateT).Hours() / 24)); dayDelta > 0 {
							stepBadge = fmt.Sprintf("D%d", dayDelta)
						}
					}
				}
				stepDurMin := ss.HandsOnMin
				if stepDurMin == 0 && ss.DurationMin <= 480 {
					stepDurMin = ss.DurationMin
				}
				cleanStepTitle := stripLeadingDayBadge(ss.Title, stepBadge)
				stepFullTitle := f.Title
				if cleanStepTitle != "" {
					stepFullTitle = f.Title + " · " + cleanStepTitle
				}
				effHour := float32(localTS.Hour()) + float32(localTS.Minute())/60.0
				fcLbl := ""
				if isForecast {
					fcLbl = "预计 " + localTS.Format("15:04")
				}
				exps = append(exps, shell.ExperimentItem{
					ID:            f.RelPath + "#" + ss.StepID,
					DesignID:      f.RelPath,
					FilePath:      f.RelPath,
					Folder:        folder,
					Title:         stepFullTitle,
					Date:          effDate,
					StartHour:     effHour,
					DurationMin:   stepDurMin,
					Stage:         stage,
					Summary:       folder + " · 派生步骤",
					FileName:      filepath.Base(f.RelPath),
					ResumeStepID:  ss.StepID,
					StepID:        ss.StepID,
					StepTitle:     ss.Title,
					IsDerivedStep: true,
					ForecastLabel: fcLbl,
					ActionKind:    ss.ActionKind,
					DayBadge:      stepBadge,
					StartTimeSet:  ss.AtHHMM != "" || idxDoc.StartTimeSet,
				})
			}
		}

		designs = append(designs, shell.DesignItem{
			ID:    f.RelPath,
			Title: f.Title,
			Meta:  f.Date,
		})
	}
	a.shell.Experiments = shell.DedupeCalendarExperiments(exps)
	a.shell.Designs = designs
	a.syncPantrySnapshotToShell()
	a.syncPaletteCagesToShell()
	a.syncHomePinsToShell()
	a.shell.BumpDataRevision()
}

func (a *app) syncPantryAndVivariumToShell() {
	if a == nil {
		return
	}
	a.lastCompanionKey = ""
	a.syncPantrySnapshotToShell()
	a.syncPaletteCagesToShell()
	a.syncCalendarEventsToShell()
	a.syncHomePinsToShell()
}

func parseClockHM(raw string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	var hh, mm int
	if _, err := fmt.Sscanf(parts[0], "%d", &hh); err != nil || hh < 0 || hh > 23 {
		return 0, 0, false
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &mm); err != nil || mm < 0 || mm > 59 {
		return 0, 0, false
	}
	return hh, mm, true
}

func stripLeadingDayBadge(title, badge string) string {
	t := strings.TrimSpace(title)
	if t == "" || badge == "" {
		return t
	}
	if len(t) < len(badge) || !strings.EqualFold(t[:len(badge)], badge) {
		return t
	}
	rest := t[len(badge):]
	if rest == "" {
		return ""
	}
	switch rest[0] {
	case ' ', '\t', ':', '-', '_', '.', '/':
		return strings.TrimLeft(rest, " \t:-_./·")
	}
	if strings.HasPrefix(rest, "·") || strings.HasPrefix(rest, "：") || strings.HasPrefix(rest, "—") {
		return strings.TrimSpace(strings.TrimLeft(rest, "·：— \t"))
	}
	return t
}

func (a *app) syncPantrySnapshotToShell() {
	if a.shell == nil {
		return
	}
	defer func() {
		a.syncCalendarEventsToShell()
		a.shell.BumpDataRevision()
		a.shell.Invalidate()
	}()
	if a.tools == nil {
		a.shell.PantryItems = nil
		return
	}
	if !a.tools.PantryLoaded {
		a.tools.ReloadPantry()
	}
	a.tools.EnsurePantryMetaLoaded()
	if len(a.tools.Pantry.Items) == 0 {
		a.shell.PantryItems = nil
		return
	}
	qItems := make([]shell.QuickPantryItem, 0, len(a.tools.Pantry.Items))
	for _, p := range a.tools.Pantry.Items {
		loc := a.tools.FormatPantryDisplayLocation(p)
		if loc == "" {
			loc = p.Location
		}
		meta := a.tools.MetaForPantryItem(p)
		expiresOn := strings.TrimSpace(meta.ExpiresOn)
		if expiresOn == "" {
			expiresOn = p.ExpiresOn
		}
		qItems = append(qItems, shell.QuickPantryItem{
			ID:            p.ID,
			Name:          p.Name,
			Location:      loc,
			Status:        a.tools.EffectivePantryItemStatus(p, meta),
			ExpiresOn:     expiresOn,
			LotNumber:     strings.TrimSpace(meta.LotNo),
			CatalogNumber: strings.TrimSpace(meta.CatalogNo),
		})
	}
	a.shell.PantryItems = qItems
}

func (a *app) syncCalendarEventsToShell() {
	if a.shell == nil || a.tools == nil {
		return
	}
	now := time.Now()
	evs := make([]schedule.Event, 0, len(a.tools.Pantry.Items)*2+len(a.tools.VivariumCages)*3)
	evs = append(evs, a.tools.ProjectReagentCalendarEvents(now)...)
	evs = append(evs, a.tools.ProjectVivariumCalendarEvents(now)...)
	a.shell.CalendarEvents = evs
	a.syncPaletteCagesToShell()
	a.shell.BumpDataRevision()
}

func (a *app) syncPaletteCagesToShell() {
	if a.shell == nil {
		return
	}
	defer a.shell.BumpDataRevision()
	if a.tools == nil {
		a.shell.PaletteCages = nil
		return
	}
	a.tools.EnsureVivariumLoaded()
	if len(a.tools.VivariumCages) == 0 {
		a.shell.PaletteCages = nil
		return
	}
	out := make([]shell.PaletteCageItem, 0, len(a.tools.VivariumCages))
	for _, cg := range a.tools.VivariumCages {
		locParts := make([]string, 0, 2)
		if r := strings.TrimSpace(cg.Room); r != "" {
			locParts = append(locParts, r)
		}
		if rk := strings.TrimSpace(cg.RackPos); rk != "" {
			locParts = append(locParts, rk)
		}
		projParts := make([]string, 0, 2)
		if iacuc := strings.TrimSpace(cg.IACUCNo); iacuc != "" {
			projParts = append(projParts, iacuc)
		}
		if er := strings.TrimSpace(cg.ExperimentRef); er != "" {
			projParts = append(projParts, er)
		}
		out = append(out, shell.PaletteCageItem{
			ID:       cg.ID,
			Code:     cg.CageCode,
			Species:  string(cg.Species),
			Strain:   cg.Strain,
			Count:    cg.TotalAnimals(),
			Location: strings.Join(locParts, " "),
			Project:  strings.Join(projParts, " · "),
		})
	}
	a.shell.PaletteCages = out
}

func (a *app) saveVaultWorkspace() {
	if a.vault == nil || a.shell == nil {
		return
	}
	st := a.shell.ExportPersistState()
	_ = a.vault.SaveWorkspaceJSON(st)
}

func (a *app) openVaultFileInActivePane(relPath, title string) {
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
		FilePath: relPath,
		Title:    title,
		Mode:     shell.OpenModeDefault,
	})
}

func rewriteLegacyAsterMLTabsInPane(node *shell.PaneNode) bool {
	if node == nil {
		return false
	}
	changed := false
	for i := range node.Tabs {
		if node.Tabs[i].Kind == shell.TabFile && node.Tabs[i].FilePath != "" {
			if nextRel, ok := vault.RewriteLegacyAsterMLRel(node.Tabs[i].FilePath); ok {
				node.Tabs[i].FilePath = nextRel
				if strings.HasSuffix(strings.ToLower(node.Tabs[i].ID), ".asterml") {
					node.Tabs[i].ID = node.Tabs[i].ID[:len(node.Tabs[i].ID)-8] + ".md"
				}
				changed = true
			}
		}
	}
	if node.First != nil && rewriteLegacyAsterMLTabsInPane(node.First) {
		changed = true
	}
	if node.Second != nil && rewriteLegacyAsterMLTabsInPane(node.Second) {
		changed = true
	}
	return changed
}

func (a *app) openVaultIntentInActivePane(intent shell.OpenExperimentIntent) {
	relPath := strings.TrimSpace(intent.FilePath)
	if a.shell == nil || relPath == "" {
		return
	}
	if nextRel, isLegacy := vault.RewriteLegacyAsterMLRel(relPath); isLegacy {
		if a.vault != nil {
			_, _ = a.vault.MigrateLegacyAsterML()
		}
		relPath = nextRel
	}
	if _, _, isMedia := shell.IsMediaArtifactPath(relPath); isMedia {
		if err := a.handleOpenMediaArtifact(relPath); err != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
			a.invalidateUI()
		}
		return
	}
	a.shell.EnsureTabs()
	paneID := a.shell.ActivePaneID
	title := intent.Title
	if title == "" && a.vault != nil {
		for _, f := range a.shell.VaultFiles {
			if f.RelPath == relPath {
				title = f.Title
				break
			}
		}
	}
	mode := a.shell.DefaultFileOpenMode()
	switch intent.Mode {
	case shell.OpenModeEdit:
		mode = shell.ModeEdit
	case shell.OpenModeLab:
		mode = shell.ModeLab
	case shell.OpenModeReview:
		mode = shell.ModeReview
	case shell.OpenModeSource:
		mode = shell.ModeSource
	}
	a.shell.OpenFileInPane(paneID, relPath, title, mode, false)
	a.shell.CurrentDocRelPath = relPath

	// Ensure an already-open tab in another mode transitions to the explicitly requested mode.
	if intent.Mode != shell.OpenModeDefault {
		if pane := a.shell.ActivePane(); pane != nil {
			for i := range pane.Tabs {
				if pane.Tabs[i].FilePath == relPath && pane.Tabs[i].Kind == shell.TabFile {
					pane.Tabs[i].Mode = mode
					break
				}
			}
		}
	}

	targetStepID := strings.TrimSpace(intent.StepID)
	if targetStepID == "" && (intent.Mode == shell.OpenModeLab || intent.Mode == shell.OpenModeReview) && a.docStore != nil {
		if ld, err := a.docStore.Open(relPath); err == nil && ld != nil && ld.Parsed != nil {
			proj := asterdoc.ProjectSchedule(ld.Parsed, nil, time.Now())
			if resume := asterdoc.SelectResumeStep(proj, time.Now()); resume != nil {
				targetStepID = resume.StepID
			}
		}
	}
	if targetStepID != "" {
		a.designSelected = targetStepID
		a.scrollToStepID = targetStepID
		a.setDocSelectedStep(relPath, targetStepID)
	}
	if strings.TrimSpace(intent.Query) != "" {
		if a.pendingFindQuery == nil {
			a.pendingFindQuery = map[string]string{}
		}
		a.pendingFindQuery[relPath] = strings.TrimSpace(intent.Query)
	}
	a.saveVaultWorkspace()
}

func (a *app) previewExperimentReschedule(relPath, newDateYMD, newStartHHMM string) string {
	if a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return ""
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil || ld == nil || ld.Parsed == nil {
		return ""
	}
	prev := asterdoc.PreviewReschedule(ld.Parsed, nil, newDateYMD, newStartHHMM, time.Now())
	var lines []string
	for _, st := range prev.Steps {
		if !st.ActualAt.IsZero() {
			lines = append(lines, fmt.Sprintf("• %s：已实际发生 (%s)，保持不变", st.Title, st.ActualAt.Format("01-02 15:04")))
		} else if !st.PlannedAt.IsZero() {
			lines = append(lines, fmt.Sprintf("• %s → %s", st.Title, st.PlannedAt.Format("01-02 15:04")))
		}
	}
	return strings.Join(lines, "\n")
}

const errReadOnlyPreviewInsertMsg = "当前为只读数据预览，无法插入 Markdown 内容"

func (a *app) guardEditableMarkdownNote(relPath string, notifyToast bool) error {
	if !vault.IsNoteFileName(relPath) {
		if notifyToast && a != nil && a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: errReadOnlyPreviewInsertMsg})
			a.shell.Invalidate()
		}
		return errors.New(errReadOnlyPreviewInsertMsg)
	}
	return nil
}

type f1AppState struct {
	mu                       sync.Mutex
	pendingFocusTitleRelPath string
	pendingProsePaths        map[string]struct{}
	pendingProseCancel       func()
	pendingProseTimer        *time.Timer
	diskDirtyPaths           map[string]struct{}
	diskFlushSignal          chan struct{}
	diskWorkerStarted        bool
}

var (
	f1AppStatesMu sync.Mutex
	f1AppStates   = map[*app]*f1AppState{}
)

func (a *app) f1State() *f1AppState {
	f1AppStatesMu.Lock()
	defer f1AppStatesMu.Unlock()
	st := f1AppStates[a]
	if st == nil {
		st = &f1AppState{pendingProsePaths: map[string]struct{}{}}
		f1AppStates[a] = st
	}
	return st
}

func (a *app) setPendingFocusTitle(relPath string) {
	if a == nil {
		return
	}
	st := a.f1State()
	st.mu.Lock()
	st.pendingFocusTitleRelPath = normalizeVaultRelPath(relPath)
	st.mu.Unlock()
}

func (a *app) consumePendingFocusTitle(relPath string) bool {
	if a == nil || strings.TrimSpace(relPath) == "" {
		return false
	}
	norm := normalizeVaultRelPath(relPath)
	st := a.f1State()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.pendingFocusTitleRelPath != "" && st.pendingFocusTitleRelPath == norm {
		st.pendingFocusTitleRelPath = ""
		return true
	}
	return false
}

func (a *app) countOpenTabsForFile(relPath string) int {
	if a == nil || a.shell == nil || a.shell.RootPane == nil || strings.TrimSpace(relPath) == "" {
		return 0
	}
	norm := normalizeVaultRelPath(relPath)
	count := 0
	var walk func(n *shell.PaneNode)
	walk = func(n *shell.PaneNode) {
		if n == nil {
			return
		}
		for _, t := range n.Tabs {
			if t.Kind == shell.TabFile && normalizeVaultRelPath(t.FilePath) == norm {
				count++
			}
		}
		walk(n.First)
		walk(n.Second)
	}
	walk(a.shell.RootPane)
	return count
}

// pruneClosedTabViews disposes cached asterdoc.View and editor.State instances whose
// tabs are no longer open in any split pane so closing large notes frees memory & timers (MEM-01).
func (a *app) pruneClosedTabViews() {
	if a == nil || a.shell == nil || a.shell.RootPane == nil {
		return
	}
	openViewKeys := map[string]bool{}
	openPaneTabs := map[string]bool{}
	var walk func(n *shell.PaneNode)
	walk = func(n *shell.PaneNode) {
		if n == nil {
			return
		}
		for _, t := range n.Tabs {
			openPaneTabs[n.ID+"|"+t.ID] = true
			if t.Kind == shell.TabFile && strings.TrimSpace(t.FilePath) != "" {
				openViewKeys[n.ID+"|"+t.ID+"|"+t.FilePath] = true
			}
		}
		walk(n.First)
		walk(n.Second)
	}
	walk(a.shell.RootPane)
	isTabScopedKey := func(k string) (tabScoped bool, keep bool) {
		if strings.HasPrefix(k, "run-frozen|") {
			parts := strings.Split(k, "|")
			if len(parts) >= 3 {
				return true, openPaneTabs[parts[1]+"|"+parts[2]]
			}
			return true, false
		}
		if strings.Count(k, "|") >= 2 {
			return true, openViewKeys[k]
		}
		return false, true
	}
	for k, v := range a.liveViews {
		if scoped, keep := isTabScopedKey(k); scoped && !keep {
			if v != nil {
				v.Dispose()
			}
			delete(a.liveViews, k)
		}
	}
	for k, ed := range a.liveEditors {
		if scoped, keep := isTabScopedKey(k); scoped && !keep {
			if ed != nil {
				ed.ClosePopup()
				ed.ShowCompletions(-1, nil)
			}
			delete(a.liveEditors, k)
			delete(a.liveEditorSynced, k)
		}
	}
}

func extractFrontmatterSlice(src string) string {
	norm := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return ""
	}
	rest := norm[4:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return ""
	}
	return norm[:4+idx+4]
}

func countStepTagMarkersCI(src string) (opens, closes int) {
	if !strings.ContainsAny(src, "<>") {
		return 0, 0
	}
	lower := strings.ToLower(src)
	opens = strings.Count(lower, "<step>") + strings.Count(lower, "<step ")
	closes = strings.Count(lower, "</step>")
	return opens, closes
}

func (a *app) liveProseEditNeedsFullSync(relPath, prevSrc, nextSrc string) bool {
	if a.countOpenTabsForFile(relPath) > 1 {
		return true
	}
	// Fast O(changed-bytes) diff window: skip scanning the entire file when a plain prose
	// edit neither touches frontmatter nor adds/removes any structural delimiter character.
	pn, nn := len(prevSrc), len(nextSrc)
	minN := pn
	if nn < minN {
		minN = nn
	}
	prefix := 0
	for prefix < minN && prevSrc[prefix] == nextSrc[prefix] {
		prefix++
	}
	pEnd, nEnd := pn, nn
	for pEnd > prefix && nEnd > prefix && prevSrc[pEnd-1] == nextSrc[nEnd-1] {
		pEnd--
		nEnd--
	}
	if prefix == pn && prefix == nn {
		return false
	}
	// Check if edit could touch YAML frontmatter (only starts at byte 0 with `---`).
	if strings.HasPrefix(prevSrc, "---") || strings.HasPrefix(nextSrc, "---") {
		fmEnd := len(extractFrontmatterSlice(prevSrc))
		if prefix <= fmEnd+4 {
			if extractFrontmatterSlice(prevSrc) != extractFrontmatterSlice(nextSrc) {
				return true
			}
		}
	}
	ctxStart := prefix - 12
	if ctxStart < 0 {
		ctxStart = 0
	}
	pCtxEnd := pEnd + 12
	if pCtxEnd > pn {
		pCtxEnd = pn
	}
	nCtxEnd := nEnd + 12
	if nCtxEnd > nn {
		nCtxEnd = nn
	}
	pWin := prevSrc[ctxStart:pCtxEnd]
	nWin := nextSrc[ctxStart:nCtxEnd]
	hasMarker := func(s string) bool {
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '`', '[', '<', '#':
				return true
			}
		}
		return false
	}
	if !hasMarker(pWin) && !hasMarker(nWin) {
		return false
	}
	if strings.Count(pWin, "```") != strings.Count(nWin, "```") {
		return true
	}
	if strings.Count(pWin, "![[") != strings.Count(nWin, "![[") ||
		strings.Count(pWin, "[^") != strings.Count(nWin, "[^") ||
		strings.Count(pWin, "<!-- aster:") != strings.Count(nWin, "<!-- aster:") ||
		strings.Count(pWin, "#@") != strings.Count(nWin, "#@") {
		return true
	}
	return false
}

const liveProseSyncDebounce = 400 * time.Millisecond

// scheduleAsyncDiskWrite coalesces high-frequency live typing writes onto a single
// background goroutine so the UI keystroke thread executes zero os.Stat/Write/fsync
// syscalls while preserving ~2-5ms crash-safe atomic disk durability.
func (a *app) scheduleAsyncDiskWrite(relPath string) {
	if a == nil || a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	norm := normalizeVaultRelPath(relPath)
	st := a.f1State()
	st.mu.Lock()
	if st.diskDirtyPaths == nil {
		st.diskDirtyPaths = map[string]struct{}{}
	}
	st.diskDirtyPaths[norm] = struct{}{}
	if st.diskFlushSignal == nil {
		st.diskFlushSignal = make(chan struct{}, 1)
	}
	if !st.diskWorkerStarted {
		st.diskWorkerStarted = true
		sigCh := st.diskFlushSignal
		go func() {
			for range sigCh {
				for {
					st.mu.Lock()
					if len(st.diskDirtyPaths) == 0 {
						st.mu.Unlock()
						break
					}
					batch := make([]string, 0, len(st.diskDirtyPaths))
					for p := range st.diskDirtyPaths {
						batch = append(batch, p)
					}
					st.diskDirtyPaths = map[string]struct{}{}
					st.mu.Unlock()

					wroteAny := false
					for _, rp := range batch {
						if a.vault == nil || a.docStore == nil {
							continue
						}
						if _, statErr := os.Stat(a.vault.AbsPath(rp)); os.IsNotExist(statErr) {
							continue
						}
						if ld, err := a.docStore.Open(rp); err == nil && ld != nil {
							if err := ld.FlushDisk(); err == nil {
								wroteAny = true
							}
						}
					}
					if wroteAny {
						a.syncVaultWatcherAfterSelfWrite()
					}
				}
			}
		}()
	}
	sigCh := st.diskFlushSignal
	st.mu.Unlock()
	select {
	case sigCh <- struct{}{}:
	default:
	}
}

func (a *app) scheduleDebouncedProseSync(relPath string) {
	if a == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	norm := normalizeVaultRelPath(relPath)
	st := a.f1State()
	st.mu.Lock()
	if st.pendingProsePaths == nil {
		st.pendingProsePaths = map[string]struct{}{}
	}
	st.pendingProsePaths[norm] = struct{}{}
	if st.pendingProseCancel != nil {
		st.pendingProseCancel()
		st.pendingProseCancel = nil
	}
	if st.pendingProseTimer != nil {
		st.pendingProseTimer.Stop()
		st.pendingProseTimer = nil
	}
	c := tryCurrentUI()
	if c != nil {
		st.pendingProseCancel = c.After(liveProseSyncDebounce, func() {
			a.flushPendingProseSync(false)
		})
		st.mu.Unlock()
		return
	}
	st.mu.Unlock()
	// Headless non-UI callers flush synchronously so tests observe index/tree consistency immediately.
	a.flushPendingProseSync(false)
}

func (a *app) flushPendingProseSync(invalidate bool) {
	if a == nil {
		return
	}
	if !invalidate && a.hasActiveComposingEditor() {
		// Never run heavy reparse/index/companion sync while IME composition is active;
		// reschedule cleanly until composition commits or cancels.
		st := a.f1State()
		st.mu.Lock()
		hasPending := len(st.pendingProsePaths) > 0
		if hasPending && st.pendingProseCancel == nil {
			if c := tryCurrentUI(); c != nil {
				st.pendingProseCancel = c.After(liveProseSyncDebounce, func() {
					a.flushPendingProseSync(false)
				})
			}
		}
		st.mu.Unlock()
		return
	}
	st := a.f1State()
	st.mu.Lock()
	if st.pendingProseCancel != nil {
		st.pendingProseCancel()
		st.pendingProseCancel = nil
	}
	if st.pendingProseTimer != nil {
		st.pendingProseTimer.Stop()
		st.pendingProseTimer = nil
	}
	if len(st.pendingProsePaths) == 0 {
		st.mu.Unlock()
		return
	}
	paths := make([]string, 0, len(st.pendingProsePaths))
	for p := range st.pendingProsePaths {
		paths = append(paths, p)
	}
	st.pendingProsePaths = map[string]struct{}{}
	st.mu.Unlock()

	if a.vault == nil || a.docStore == nil {
		return
	}
	anySynced := false
	for _, relPath := range paths {
		if _, statErr := os.Stat(a.vault.AbsPath(relPath)); os.IsNotExist(statErr) {
			continue
		}
		ld, err := a.docStore.Open(relPath)
		if err != nil || ld == nil {
			continue
		}
		ld.ReparseFromSource()
		_ = ld.FlushDisk()
		ld.NotifySaved(a.vault, false)
		_, _, _ = a.snapshotDocFile(relPath, "edit", false)
		if a.vaultIndex != nil {
			a.vaultIndex.UpsertSource(relPath, ld.Source)
		}
		a.syncLiveEditorsForFile(relPath, ld.Source)
		for key, v := range a.liveViews {
			if v != nil && pipeKeyMatchesRelPath(key, relPath) {
				v.Doc = ld.Parsed
				v.SyncDocEngineSource(ld.Source)
			}
		}
		a.lastCompanionKey = ""
		a.syncActiveDocCompanionState(relPath, ld.Source, ld.Parsed)
		anySynced = true
	}
	if anySynced {
		a.syncVaultWatcherAfterSelfWrite()
		a.refreshVaultTreeAndCalendar()
		if a.shell != nil {
			a.shell.BumpDataRevision()
		}
		if invalidate {
			a.invalidateUI()
		}
	}
}

func (a *app) hasPendingProseSync() bool {
	if a == nil {
		return false
	}
	st := a.f1State()
	st.mu.Lock()
	pending := len(st.pendingProsePaths) > 0 || len(st.diskDirtyPaths) > 0
	st.mu.Unlock()
	return pending
}

func (a *app) hasActiveComposingEditor() bool {
	if a == nil {
		return false
	}
	for _, v := range a.liveViews {
		if v != nil && v.HasComposingEditor() {
			return true
		}
	}
	for _, ed := range a.liveEditors {
		if ed != nil && ui.Untrack(ed.Composing) {
			return true
		}
	}
	if a.asterSrcEditor != nil && ui.Untrack(a.asterSrcEditor.Composing) {
		return true
	}
	return false
}

func (a *app) syncVaultWatcherAfterSelfWrite() {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return
	}
	if a.vaultWatcher != nil {
		a.vaultWatcher.SyncSnapshot()
	}
	vaultSig, pantrySig := computeVaultDiskSignatures(a.vault.Root)
	st := a.f1State()
	st.mu.Lock()
	a.lastVaultSig, a.lastPantrySig = vaultSig, pantrySig
	st.mu.Unlock()
}

func relatedDocsEqual(a, b []shell.RelatedDocItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// commitLiveProseEdit handles high-frequency plain-prose edits inside an already-mounted
// live Markdown editor with zero UI-thread syscalls and zero UI-thread full-document parses,
// pairing instant in-memory updates with coalesced async atomic disk writes (~2-5ms crash
// durability) and a 400ms debounced full index/AST/calendar sync.
func (a *app) commitLiveProseEdit(relPath, nextSource string, activeView *asterdoc.View) error {
	if a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	if err := a.guardEditableMarkdownNote(relPath, true); err != nil {
		return err
	}
	if a.isDocumentSealed(relPath) {
		err := errors.New("当前实验记录已电子签章锁定（记录已锁定），只读状态下不可修改")
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
		}
		return err
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存失败：" + err.Error()})
		}
		return err
	}
	if nextSource == ld.Source {
		return nil
	}
	if a.liveProseEditNeedsFullSync(relPath, ld.Source, nextSource) {
		if _, statErr := os.Stat(a.vault.AbsPath(relPath)); os.IsNotExist(statErr) {
			a.clearEmergencyDraft(relPath)
			return statErr
		}
		prevWide := docHasWideModule(ld.Parsed)
		if err := a.commitDocumentEdit(relPath, nextSource, true); err != nil {
			return err
		}
		a.syncActiveDocCompanionState(relPath, ld.Source, ld.Parsed)
		if activeView != nil {
			activeView.Doc = ld.Parsed
		}
		if docHasWideModule(ld.Parsed) != prevWide {
			a.invalidateUI()
		}
		return nil
	}
	if err := ld.ApplyLiveProseFast(nextSource); err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存失败：" + err.Error()})
		}
		return err
	}
	if activeView != nil && ld.Parsed != nil {
		activeView.Doc = ld.Parsed
	}
	if tryCurrentUI() != nil {
		a.scheduleAsyncDiskWrite(relPath)
	}
	a.scheduleDebouncedProseSync(relPath)
	return nil
}

func (a *app) commitDocumentEdit(relPath, nextSource string, takeEditSnapshot bool) error {
	return a.commitDocumentEditWithUndo(relPath, nextSource, takeEditSnapshot, "", false)
}

func (a *app) commitDocumentEditWithUndo(relPath, nextSource string, takeEditSnapshot bool, undoLabel string, localUndo bool) error {
	if a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	// Remove relPath from pending debounced prose sync since we are executing a full sync now.
	st := a.f1State()
	st.mu.Lock()
	delete(st.pendingProsePaths, normalizeVaultRelPath(relPath))
	st.mu.Unlock()
	if err := a.guardEditableMarkdownNote(relPath, true); err != nil {
		return err
	}
	if a.isDocumentSealed(relPath) {
		err := errors.New("当前实验记录已电子签章锁定（记录已锁定），只读状态下不可修改")
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
		}
		return err
	}
	if _, statErr := os.Stat(a.vault.AbsPath(relPath)); os.IsNotExist(statErr) {
		// Refuse to stage an emergency draft or resurrect a file that has been moved or deleted.
		a.clearEmergencyDraft(relPath)
		return statErr
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存失败：" + err.Error()})
		}
		return err
	}
	if nextSource == ld.Source {
		return nil
	}
	a.stageEmergencyDraft(relPath, nextSource, 0)
	if err := ld.ApplyEdit(nextSource); err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存失败：" + err.Error()})
		}
		return err
	}
	// Clear the crash-recovery draft once disk write succeeded so a subsequent move + restart
	// can never resurrect the old path as a zombie duplicate.
	a.clearEmergencyDraft(relPath)
	a.syncVaultWatcherAfterSelfWrite()
	ld.NotifySaved(a.vault, false)
	if takeEditSnapshot {
		_, _, _ = a.snapshotDocFile(relPath, "edit", false)
	}
	if a.vaultIndex != nil {
		a.vaultIndex.UpsertSource(relPath, ld.Source)
	}
	a.syncLiveEditorsForFileWithUndo(relPath, ld.Source, undoLabel, localUndo)
	a.syncOpenLiveViewsForFile(relPath, ld)
	a.lastCompanionKey = ""
	a.refreshVaultTreeAndCalendar()
	if a.shell != nil {
		a.shell.BumpDataRevision()
	}
	a.invalidateUI()
	return nil
}

var (
	cascadeScheduleAnchorRe = regexp.MustCompile(`(?m)^(\s*(?:planned_date|planned_at|forecast_at|due_date|target_date|date_ymd)\s*:\s*["']?)(\d{4}-\d{2}-\d{2})(T[^\s"']*)?(["']?)`)
	cascadeStepOpenTagRe    = regexp.MustCompile(`<step\b[^>]*>`)
	cascadeStepDateAttrRe   = regexp.MustCompile(`(\sdate\s*=\s*["'])(\d{4}-\d{2}-\d{2})((?:T[^\s"'>]*)?["'])`)
)

// shiftDocScheduleDateAnchors shifts explicit schedule-anchor dates (excluding
// scheduled_date which SetFrontmatterMetadata already updates and excluding
// historical actual_at/started_at/completed_at timestamps) inside asterlab blocks
// and on <step ... date="YYYY-MM-DD" ...> opening tags outside code fences.
func shiftDocScheduleDateAnchors(src string, deltaDays int) string {
	if deltaDays == 0 || src == "" {
		return src
	}
	var out strings.Builder
	lines := strings.Split(src, "\n")
	inFence := false
	isAsterFence := false
	shiftYMD := func(ymd string) (string, bool) {
		d, err := time.ParseInLocation("2006-01-02", ymd, time.Local)
		if err != nil {
			return ymd, false
		}
		return d.AddDate(0, 0, deltaDays).Format("2006-01-02"), true
	}
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			if !inFence {
				inFence = true
				lang := strings.TrimSpace(strings.TrimPrefix(trim, "```"))
				isAsterFence = strings.EqualFold(lang, "asterlab")
			} else {
				inFence = false
				isAsterFence = false
			}
			out.WriteString(line)
		} else if inFence && isAsterFence {
			replaced := cascadeScheduleAnchorRe.ReplaceAllStringFunc(line, func(match string) string {
				sub := cascadeScheduleAnchorRe.FindStringSubmatch(match)
				if len(sub) != 5 {
					return match
				}
				shifted, ok := shiftYMD(sub[2])
				if !ok {
					return match
				}
				return sub[1] + shifted + sub[3] + sub[4]
			})
			out.WriteString(replaced)
		} else if !inFence {
			replaced := cascadeStepOpenTagRe.ReplaceAllStringFunc(line, func(tag string) string {
				return cascadeStepDateAttrRe.ReplaceAllStringFunc(tag, func(attr string) string {
					sub := cascadeStepDateAttrRe.FindStringSubmatch(attr)
					if len(sub) != 4 {
						return attr
					}
					shifted, ok := shiftYMD(sub[2])
					if !ok {
						return attr
					}
					return sub[1] + shifted + sub[3]
				})
			})
			out.WriteString(replaced)
		} else {
			out.WriteString(line)
		}
		if i < len(lines)-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func experimentMatchesCageRef(cageRef, relPath, expTitle string) bool {
	ref := strings.ToLower(strings.TrimSpace(filepath.ToSlash(cageRef)))
	if ref == "" {
		return false
	}
	rel := strings.ToLower(strings.TrimSpace(filepath.ToSlash(relPath)))
	base := strings.ToLower(strings.TrimSpace(filepath.Base(relPath)))
	stem := strings.TrimSuffix(base, strings.ToLower(filepath.Ext(base)))
	title := strings.ToLower(strings.TrimSpace(expTitle))

	candidates := []string{rel, base, stem, title}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if ref == c {
			return true
		}
	}
	// Also match when cageRef stores a path ending with the experiment filename or vice versa.
	if base != "" && strings.HasSuffix(ref, "/"+base) {
		return true
	}
	return false
}

func (a *app) cascadeLinkedVivariumMilestones(relPath, expTitle string, deltaDays int) int {
	if a.tools == nil || deltaDays == 0 {
		return 0
	}
	a.tools.EnsureVivariumLoaded()
	if len(a.tools.VivariumCages) == 0 {
		return 0
	}
	shiftedMilestones := 0
	anyChanged := false
	for i := range a.tools.VivariumCages {
		cg := &a.tools.VivariumCages[i]
		if !experimentMatchesCageRef(cg.ExperimentRef, relPath, expTitle) || len(cg.Milestones) == 0 {
			continue
		}
		in := []vivarium.CageInput{{
			ID:         cg.ID,
			CageCode:   cg.CageCode,
			Milestones: cg.Milestones,
		}}
		updated, err := vivarium.ShiftCageMilestones(in, deltaDays)
		if err != nil {
			// Skip cages with an unparseable milestone date so other valid cages still shift.
			continue
		}
		for j := range updated[0].Milestones {
			if j < len(cg.Milestones) && updated[0].Milestones[j].DateYMD != cg.Milestones[j].DateYMD {
				shiftedMilestones++
				anyChanged = true
			}
		}
		cg.Milestones = updated[0].Milestones
	}
	if anyChanged {
		if a.tools.Callbacks.SaveVivarium != nil {
			_ = a.tools.Callbacks.SaveVivarium(a.tools.VivariumCages)
		} else {
			_ = a.saveVivarium(a.tools.VivariumCages)
		}
		a.syncCalendarEventsToShell()
	}
	return shiftedMilestones
}

func (a *app) rescheduleExperiment(relPath, newDateYMD, newStartHHMM string) error {
	if a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	cascade := false
	rawDate := strings.TrimSpace(newDateYMD)
	if strings.HasPrefix(rawDate, "cascade:") {
		cascade = true
		rawDate = strings.TrimSpace(strings.TrimPrefix(rawDate, "cascade:"))
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil || ld == nil {
		return err
	}
	fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	oldDateStr := asterdoc.NormalizeDateYMD(fm.ScheduledDate)
	targetDateStr := asterdoc.NormalizeDateYMD(rawDate)

	deltaDays := 0
	if cascade && oldDateStr != "" && targetDateStr != "" {
		if oldT, err1 := time.ParseInLocation("2006-01-02", oldDateStr, time.Local); err1 == nil {
			if newT, err2 := time.ParseInLocation("2006-01-02", targetDateStr, time.Local); err2 == nil {
				deltaDays = int(math.Round(newT.Sub(oldT).Hours() / 24.0))
			}
		}
	}

	next := ld.Source
	if targetDateStr != "" {
		next = asterdoc.SetFrontmatterMetadata(next, "", targetDateStr, "")
	} else if rawDate != "" {
		next = asterdoc.SetFrontmatterMetadata(next, "", rawDate, "")
	}
	if normT := asterdoc.NormalizeStartTimeHHMM(newStartHHMM); normT != "" {
		next = asterdoc.SetFrontmatterStartTime(next, normT)
	}
	if cascade && deltaDays != 0 {
		next = shiftDocScheduleDateAnchors(next, deltaDays)
	}
	if next != ld.Source {
		if err := a.commitDocumentEdit(relPath, next, false); err != nil {
			return err
		}
	}
	if cascade && deltaDays != 0 {
		shiftedMilestones := a.cascadeLinkedVivariumMilestones(relPath, fm.Title, deltaDays)
		if a.shell != nil {
			sign := "+"
			verb := "顺延"
			if deltaDays < 0 {
				sign = ""
				verb = "提前"
			}
			msg := fmt.Sprintf("已级联%s %s%d 天", verb, sign, deltaDays)
			if shiftedMilestones > 0 {
				msg = fmt.Sprintf("已级联%s %s%d 天（同步更新 %d 个关联笼卡节点）", verb, sign, deltaDays, shiftedMilestones)
			}
			a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: msg})
		}
	}
	return nil
}

// ensureExecutionStartedAndPinned freezes the pre-execution plan_snapshot (via internal/recovery)
// and promotes stage from "planned"/"" to "in_progress" on the first real execution action
// (never on bare ModeLab browsing). Fails hard if snapshot freezing fails so an experiment
// never enters execution without a locked baseline plan.
func (a *app) ensureExecutionStartedAndPinned(relPath string, curSource string) (string, error) {
	fm, _, _ := asterdoc.ScanFrontmatter(curSource)
	next := curSource
	if strings.TrimSpace(fm.PlanSnapshot) == "" {
		hm := a.historyManager()
		if hm == nil {
			return "", fmt.Errorf("无法冻结初始计划快照，已中止进入执行态：recovery unavailable")
		}
		rec, err := hm.SavePinnedPlanSnapshot([]byte(curSource))
		if err != nil || strings.TrimSpace(rec.SHA256) == "" {
			if err == nil {
				err = fmt.Errorf("empty snapshot hash")
			}
			return "", fmt.Errorf("无法冻结初始计划快照，已中止进入执行态：%w", err)
		}
		// Also mirror to local file recovery history for quick timeline visibility.
		_, _, _ = a.snapshotDocFile(relPath, "plan_freeze", true)
		next = asterdoc.SetFrontmatterPlanSnapshot(next, rec.SHA256)
	}
	if fm.Stage == "" || fm.Stage == "planned" {
		next = asterdoc.SetFrontmatterMetadata(next, "", fm.ScheduledDate, "in_progress")
	}
	return next, nil
}

func (a *app) appendStepObservation(relPath, stepID, kind, content string) error {
	if a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		return err
	}
	base, err := a.ensureExecutionStartedAndPinned(relPath, ld.Source)
	if err != nil {
		return err
	}
	next, err := asterdoc.AppendStepObservationInSource(base, stepID, kind, content, time.Now())
	if err != nil {
		return err
	}
	return a.commitDocumentEdit(relPath, next, false)
}

func (a *app) setStepStatus(relPath, stepID string, status asterdoc.StepStatus) error {
	if a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		return err
	}
	base, err := a.ensureExecutionStartedAndPinned(relPath, ld.Source)
	if err != nil {
		return err
	}
	next, err := asterdoc.SetStepStatusInSource(base, stepID, status)
	if err != nil {
		return err
	}
	return a.commitDocumentEdit(relPath, next, false)
}

func (a *app) loadPinnedPlanSnapshot(relPath, sha256Hex string) (string, bool) {
	hm := a.historyManager()
	if hm == nil || strings.TrimSpace(sha256Hex) == "" {
		return "", false
	}
	data, err := hm.ReadSnapshotBySHA256(relPath, sha256Hex)
	if err != nil {
		return "", false
	}
	return string(data), true
}

func (a *app) openNewExperimentDialog(folderRel, dateYMD string) {
	a.openNewExperimentDialogAt(folderRel, dateYMD, "")
}

func (a *app) openNewExperimentDialogAt(folderRel, dateYMD, startTimeHHMM string) {
	if a.vault != nil && strings.TrimSpace(folderRel) == "" {
		switch a.vault.Config.DefaultProjectDir {
		case "/":
			folderRel = ""
		case "":
			folderRel = a.vault.Config.LastProjectDir
		default:
			folderRel = a.vault.Config.DefaultProjectDir
		}
	}
	a.newExpFolder = folderRel
	a.newExpTitle = ""
	a.newExpDate = strings.TrimSpace(dateYMD)
	a.newExpStartTime = asterdoc.NormalizeStartTimeHHMM(startTimeHHMM)
	a.newExpTemplate = ""
	// UI-10: Auto-apply folder's bound default template from `.asterlab/config.json` when configured,
	// never auto-selecting a stale legacy bloated `templates/空白实验.md` from disk.
	if a.vault != nil && a.vault.Config.FolderTemplates != nil {
		if boundTpl := strings.TrimSpace(a.vault.Config.FolderTemplates[folderRel]); boundTpl != "" {
			useBound := true
			if isBlankTemplateRelPath(boundTpl) {
				if raw, rErr := os.ReadFile(a.vault.AbsPath(boundTpl)); rErr != nil || isLegacyBloatedBlankTemplate(string(raw)) {
					useBound = false
				}
			}
			if useBound {
				a.newExpTemplate = boundTpl
			}
		}
	}
	a.newExpTplQuery = ""
	a.newExpErr = ""
	a.newExpOpen = true
	a.invalidateUI()
}

func (a *app) renderVaultNewExperimentDialog() {
	a.renderSealConfirmDialog()
	c := ui.Current()
	if !a.newExpOpen {
		return
	}
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	if a.shell != nil && a.shell.PeekMobileLayout() {
		ui.Overlay(func() {
			a.renderMobileNewExperimentPage(tok)
		})
		return
	}
	if a.vault == nil {
		openSig := a.pool().Bool("vault-new-exp-dlg-open", &a.newExpOpen)
		ui.Box().Key("vault-new-exp-dlg").Children(func() {
			components.Dialog(openSig, func(panel ui.Element) {
				panel.Label("新建实验").Style(style.Width(float32(tok.Spacing48)*9), style.Gap(float32(tok.Spacing12)))
				panel.Children(func() {
					msg := a.syncErr
					if msg == "" {
						msg = "本地实验库尚未初始化，请先创建或初始化默认实验库。"
					}
					kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, msg, "", nil)
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.Button("取消", components.ButtonGhost).OnClick(func() {
							a.newExpOpen = false
							openSig.Set(false)
							a.invalidateUI()
						})
						components.Button("初始化默认实验库", components.ButtonPrimary).OnClick(func() {
							if err := a.initVaultWorkspace(""); err != nil {
								msg := formatVaultInitError(err)
								a.syncErr = msg
								if a.shell != nil {
									a.shell.VaultLauncherErr = msg
								}
							} else {
								a.syncErr = ""
								if a.shell != nil {
									a.shell.VaultLauncherErr = ""
								}
							}
							a.invalidateUI()
						})
					})
				})
			})
		})
		return
	}
	openSig := a.pool().Bool("vault-new-exp-dlg-open", &a.newExpOpen)
	titleSig := a.pool().String("vault-new-exp-title", &a.newExpTitle)
	folderSig := a.pool().String("vault-new-exp-folder", &a.newExpFolder)
	dateSig := a.pool().String("vault-new-exp-date", &a.newExpDate)
	timeSig := a.pool().String("vault-new-exp-time", &a.newExpStartTime)
	if a.newExpNudge == nil {
		a.newExpNudge = theme.NewNudge()
	}
	if a.newExpNudgeSeq != a.newExpNudgeLast {
		a.newExpNudgeLast = a.newExpNudgeSeq
		theme.TriggerNudge(a.newExpNudge)
	}
	folders := append([]string{""}, a.vault.ProjectFolders()...)
	folderOpts := make([]components.SelectOption[string], 0, len(folders))
	for _, f := range folders {
		lbl := f
		if lbl == "" {
			lbl = "根目录 (/)"
		}
		folderOpts = append(folderOpts, components.SelectOption[string]{Value: f, Label: lbl})
	}
	var templates []vault.FileEntry
	if a.shell != nil {
		for _, f := range a.shell.VaultFiles {
			if f.IsTemplate {
				templates = append(templates, f)
			}
		}
	}
	tplOpts := buildNewExpTemplateOptions(templates)
	if a.newExpTemplate == "" && len(tplOpts) > 0 && tplOpts[0].Value != "" {
		a.newExpTemplate = tplOpts[0].Value
	}
	tplSig := a.pool().String("vault-new-exp-tpl", &a.newExpTemplate)

	ui.Box().Key("vault-new-exp-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("新建实验").Style(style.Width(float32(tok.Spacing48)*11), style.Gap(float32(tok.Spacing12)), theme.LiquidDialogTransition())
			panel.OnShortcut(0, ui.KeyEscape, func() {
				a.newExpOpen = false
				openSig.Set(false)
				a.invalidateUI()
			})
			panel.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.FlaskConical()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
					ui.Text("新建实验").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				})

				// Title
				ui.Column().Key("new-exp-title-col").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)), theme.NudgePose(a.newExpNudge)).Children(func() {
					ui.Text("实验名称").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					components.TextBox(titleSig, components.TextBoxOptions{Placeholder: "例如：CCK-8 药物敏感性测定"}).
						OnSubmit(func() {
							if strings.TrimSpace(a.newExpTitle) == "" {
								a.newExpErr = "请输入实验名称"
								a.newExpNudgeSeq++
								theme.TriggerNudge(a.newExpNudge)
								a.invalidateUI()
							} else {
								a.confirmCreateVaultExperiment()
								a.invalidateUI()
							}
						})
				})

				// Location gets its own full-width row so path input stays spacious.
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("保存位置（路径）").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							components.TextBox(folderSig, components.TextBoxOptions{Placeholder: "留空存入根目录；支持 Fig4 或 Fig4/子目录"}).Style(style.Width(style.Fill))
						})
						ui.Box().Style(style.Width(float32(tok.Spacing48)*3), style.MaxWidth(float32(tok.Spacing48)*3), style.NoShrink(true)).Children(func() {
							components.Select(folderSig, folderOpts, "已有目录").Style(style.Width(style.Fill))
						})
					})
				})

				// Date + Optional Start Time cleanly on the next row.
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("日期").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
						components.TextBox(dateSig, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"}).Style(style.Width(style.Fill))
					})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("时段").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
						components.TextBox(timeSig, components.TextBoxOptions{Placeholder: "如 14:00"}).Style(style.Width(style.Fill))
					})
				})

				if strings.TrimSpace(a.newExpFolder) != "" {
					if norm, normErr := vault.NormalizeFolderPath(a.newExpFolder); normErr != nil {
						ui.Text(normErr.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
					} else if norm != "" {
						exists := false
						for _, f := range folders {
							if f == norm {
								exists = true
								break
							}
						}
						if !exists {
							ui.Text("将自动新建目录："+norm).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
						}
					}
				}

				// Template picker
				if len(templates) > 0 {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("选用模板").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						components.Select(tplSig, tplOpts, "选用模板").Style(style.Width(style.Fill))
					})
				}
				if a.newExpErr != "" {
					ui.Text(a.newExpErr).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Danger))
				}

				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("取消", components.ButtonGhost).OnClick(func() {
						a.newExpOpen = false
						openSig.Set(false)
						a.invalidateUI()
					})
					components.Button("创建并打开", components.ButtonPrimary).OnClick(func() {
						a.confirmCreateVaultExperiment()
						a.invalidateUI()
					})
				})
			})
		})
	})
}

func (a *app) renderMobileNewExperimentPage(tok theme.Tokens) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ins := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := ins.Top, ins.Right, ins.Bottom, ins.Left
	if a.newExpNudge == nil {
		a.newExpNudge = theme.NewNudge()
	}
	if a.newExpNudgeSeq != a.newExpNudgeLast {
		a.newExpNudgeLast = a.newExpNudgeSeq
		theme.TriggerNudge(a.newExpNudge)
	}
	titleSig := a.pool().String("mb-new-exp-title", &a.newExpTitle)
	folderSig := a.pool().String("mb-new-exp-folder", &a.newExpFolder)
	dateSig := a.pool().String("mb-new-exp-date", &a.newExpDate)
	timeSig := a.pool().String("mb-new-exp-time", &a.newExpStartTime)

	ui.Column().Key("mb-new-exp-root").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal().Children(func() {
		minTap := float32(tok.Spacing48 - tok.Spacing4)
		// Full-Screen Navigation Bar: Cancel | Title | Primary CTA
		ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			components.Button("取消", components.ButtonGhost).Key("mb-new-exp-cancel").Style(style.NoShrink(true), style.MinHeight(minTap), style.MinWidth(minTap)).OnClick(func() {
				a.newExpOpen = false
				a.invalidateUI()
			})
			ui.Text("新建实验").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text),
				style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if a.vault != nil {
				components.Button("创建实验", components.ButtonPrimary).Key("mb-new-exp-submit").Style(style.NoShrink(true), style.MinHeight(minTap)).OnClick(func() {
					a.confirmCreateVaultExperiment()
					a.invalidateUI()
				})
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		if a.vault == nil {
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
				kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, "本地实验库尚未初始化，请先初始化默认实验库后新建实验。", "", nil)
				components.Button("初始化默认实验库", components.ButtonPrimary).Style(style.Width(style.Fill)).OnClick(func() {
					if err := a.initVaultWorkspace(""); err != nil {
						a.newExpErr = err.Error()
					}
					a.invalidateUI()
				})
				if a.newExpErr != "" {
					ui.Text(a.newExpErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
				}
			})
			return
		}

		folders := append([]string{""}, a.vault.ProjectFolders()...)
		folderOpts := make([]components.SelectOption[string], 0, len(folders))
		for _, f := range folders {
			lbl := f
			if lbl == "" {
				lbl = "根目录 (/)"
			}
			folderOpts = append(folderOpts, components.SelectOption[string]{Value: f, Label: lbl})
		}
		var templates []vault.FileEntry
		if a.shell != nil {
			for _, f := range a.shell.VaultFiles {
				if f.IsTemplate {
					templates = append(templates, f)
				}
			}
		}
		tplOpts := buildNewExpTemplateOptions(templates)
		if a.newExpTemplate == "" && len(tplOpts) > 0 && tplOpts[0].Value != "" {
			a.newExpTemplate = tplOpts[0].Value
		}
		tplSig := a.pool().String("mb-new-exp-tpl", &a.newExpTemplate)

		ui.ScrollView().Key("mb-new-exp-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
				ui.Column().Key("mb-new-exp-title-col").Style(style.Width(style.Fill), style.Gap(t.Space(1)), theme.NudgePose(a.newExpNudge)).Children(func() {
					ui.Text("实验名称").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					components.TextBox(titleSig, components.TextBoxOptions{Placeholder: "例如：CCK-8 药物敏感性测定"}).Style(style.Width(style.Fill), style.MinHeight(minTap))
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("日期").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
						components.TextBox(dateSig, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"}).Style(style.Width(style.Fill), style.MinHeight(minTap))
					})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("时段").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
						components.TextBox(timeSig, components.TextBoxOptions{Placeholder: "如 14:00"}).Style(style.Width(style.Fill), style.MinHeight(minTap))
					})
				})

				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					ui.Text("保存位置（路径）").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							components.TextBox(folderSig, components.TextBoxOptions{Placeholder: "留空存入根目录"}).Style(style.Width(style.Fill), style.MinHeight(minTap))
						})
						ui.Box().Style(style.Width(t.Space(28)), style.NoShrink(true)).Children(func() {
							components.Select(folderSig, folderOpts, "已有目录").Style(style.Width(style.Fill), style.MinHeight(minTap))
						})
					})
				})

				if len(templates) > 0 {
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
						ui.Text("选用模板").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						components.Select(tplSig, tplOpts, "选用模板").Style(style.Width(style.Fill), style.MinHeight(minTap))
					})
				}

				if a.newExpErr != "" {
					kit.InlineBanner(tok, lucide.CircleAlert(), kit.BannerDanger, a.newExpErr, "", nil)
				}
			})
		})
	})
}

func buildNewExpTemplateOptions(templates []vault.FileEntry) []components.SelectOption[string] {
	isBlankTpl := func(tpl vault.FileEntry) bool {
		return strings.TrimSpace(tpl.Name) == "空白实验" || isBlankTemplateRelPath(tpl.RelPath)
	}
	tplOpts := []components.SelectOption[string]{{Value: "", Label: "空白实验"}}
	for _, tpl := range templates {
		if isBlankTpl(tpl) {
			continue
		}
		tplOpts = append(tplOpts, components.SelectOption[string]{Value: tpl.RelPath, Label: tpl.Name})
	}
	return tplOpts
}

func (a *app) confirmCreateVaultExperiment() {
	if a.vault == nil {
		return
	}
	title := strings.TrimSpace(a.newExpTitle)
	if title == "" {
		a.newExpErr = "请输入实验名称"
		a.newExpNudgeSeq++
		if a.newExpNudge != nil {
			theme.TriggerNudge(a.newExpNudge)
		}
		return
	}
	folder, folderErr := vault.NormalizeFolderPath(a.newExpFolder)
	if folderErr != nil {
		a.newExpErr = folderErr.Error()
		a.newExpNudgeSeq++
		return
	}
	if strings.TrimSpace(a.newExpDate) != "" && asterdoc.NormalizeDateYMD(a.newExpDate) == "" {
		a.newExpErr = "日期格式请填写 YYYY-MM-DD（或留空）"
		a.newExpNudgeSeq++
		return
	}
	if strings.TrimSpace(a.newExpStartTime) != "" && asterdoc.NormalizeStartTimeHHMM(a.newExpStartTime) == "" {
		a.newExpErr = "开始时间格式请填写 HH:MM（如 09:30，或留空）"
		a.newExpNudgeSeq++
		return
	}
	a.newExpErr = ""
	tplSrc := releaseBlankTemplateDoc
	if a.newExpTemplate != "" {
		if ld, err := a.docStore.Open(a.newExpTemplate); err == nil && strings.TrimSpace(ld.Source) != "" {
			if !(isBlankTemplateRelPath(a.newExpTemplate) && isLegacyBloatedBlankTemplate(ld.Source)) {
				tplSrc = ld.Source
			}
		}
	}
	entry, err := a.vault.CreateExperiment(folder, title, strings.TrimSpace(a.newExpDate), tplSrc)
	a.newExpOpen = false
	if err != nil {
		a.syncErr = fmt.Sprintf("创建实验失败：%v", err)
		return
	}
	if stNorm := asterdoc.NormalizeStartTimeHHMM(a.newExpStartTime); stNorm != "" {
		_ = a.vault.SetExperimentStartTime(entry.RelPath, stNorm)
	}
	a.vault.Config.LastProjectDir = folder
	_ = a.vault.SaveConfig()
	a.refreshVaultTreeAndCalendar()
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)
}

func normalizeVaultRelPath(p string) string {
	return strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p)), "./")
}

func extractRelPathFromPipeKey(key string) (string, bool) {
	if idx := strings.LastIndexByte(key, '|'); idx >= 0 && idx+1 < len(key) {
		return key[idx+1:], true
	}
	return "", false
}

func pipeKeyMatchesRelPath(key, relPath string) bool {
	normRel := normalizeVaultRelPath(relPath)
	if key == "" || normRel == "" {
		return false
	}
	if normalizeVaultRelPath(key) == normRel {
		return true
	}
	if extracted, ok := extractRelPathFromPipeKey(key); ok {
		return normalizeVaultRelPath(extracted) == normRel
	}
	return false
}

func remapRelPathOrPrefix(path, oldRel, newRel string) (string, bool) {
	normPath := normalizeVaultRelPath(path)
	normOld := normalizeVaultRelPath(oldRel)
	normNew := normalizeVaultRelPath(newRel)
	if normPath == "" || normOld == "" {
		return path, false
	}
	if normPath == normOld {
		return normNew, true
	}
	prefix := normOld + "/"
	if strings.HasPrefix(normPath, prefix) {
		if normNew == "" {
			return strings.TrimPrefix(normPath, prefix), true
		}
		return normNew + "/" + strings.TrimPrefix(normPath, prefix), true
	}
	return path, false
}

func remapPipePathKey(key, oldRel, newRel string) (string, bool) {
	if nk, ok := remapRelPathOrPrefix(key, oldRel, newRel); ok {
		return nk, true
	}
	if idx := strings.LastIndexByte(key, '|'); idx >= 0 && idx+1 < len(key) {
		if nk, ok := remapRelPathOrPrefix(key[idx+1:], oldRel, newRel); ok {
			return key[:idx+1] + nk, true
		}
	}
	return key, false
}

func migrateStringKeyedMap[V any](m map[string]V, oldRel, newRel string) {
	if m == nil {
		return
	}
	type moveItem struct {
		oldKey string
		newKey string
		val    V
	}
	var moves []moveItem
	for k, v := range m {
		if nk, ok := remapRelPathOrPrefix(k, oldRel, newRel); ok {
			moves = append(moves, moveItem{oldKey: k, newKey: nk, val: v})
		}
	}
	for _, mv := range moves {
		delete(m, mv.oldKey)
		m[mv.newKey] = mv.val
	}
}

func migratePipePathKeys[V any](m map[string]V, oldRel, newRel string) {
	if m == nil || oldRel == "" || newRel == "" || oldRel == newRel {
		return
	}
	type moveItem struct {
		oldKey string
		newKey string
		val    V
	}
	var moves []moveItem
	for k, v := range m {
		if nk, ok := remapPipePathKey(k, oldRel, newRel); ok {
			moves = append(moves, moveItem{oldKey: k, newKey: nk, val: v})
		}
	}
	for _, mv := range moves {
		delete(m, mv.oldKey)
		m[mv.newKey] = mv.val
	}
}

func deleteMatchingPathKeys[V any](m map[string]V, relPath string) {
	if m == nil {
		return
	}
	for k := range m {
		if _, ok := remapRelPathOrPrefix(k, relPath, relPath); ok {
			delete(m, k)
		}
	}
}

func deletePipePathKeys[V any](m map[string]V, relPath string) {
	if m == nil || relPath == "" {
		return
	}
	for k := range m {
		if _, ok := remapPipePathKey(k, relPath, relPath); ok {
			delete(m, k)
		}
	}
}

func (a *app) syncLiveEditorsForFile(relPath, source string) {
	a.syncLiveEditorsForFileWithUndo(relPath, source, "", false)
}

// syncLiveEditorsForFileWithUndo updates mounted source editors in-place using
// UTF-8 rune-safe surgical patches (XC-2026-001), preserving *editor.Buffer
// identity, watcher subscriptions, carets, and non-overlapping Undo/Redo history.
func (a *app) syncLiveEditorsForFileWithUndo(relPath, source, undoLabel string, localUndo bool) {
	if a == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	normSrc := strings.ReplaceAll(source, "\r\n", "\n")
	deletePipePathKeys(a.liveEditorSynced, relPath)
	for ek, ed := range a.liveEditors {
		if ed == nil || !pipeKeyMatchesRelPath(ek, relPath) {
			continue
		}
		composing := false
		if ed.Buffer == nil {
			ed.Buffer = editor.NewBuffer(normSrc)
			if lang := editor.LanguageFor("design.md"); lang != nil {
				ed.Buffer.SetLanguage(lang)
			}
		} else if ui.Untrack(ed.Composing) {
			// Defer buffer mutation while IME composition is active; do not mark synced.
			composing = true
		} else {
			curBuf := strings.ReplaceAll(ed.Buffer.String(), "\r\n", "\n")
			if patch, changed := coreasterdoc.ComputeMinimalDiffPatch(curBuf, normSrc, "sync", undoLabel); changed {
				edit := editor.Edit{Start: patch.ByteStart, End: patch.ByteEnd, Text: patch.Replacement}
				if localUndo {
					ed.Buffer.EndGroup()
					ed.Buffer.Transact(func() {
						if undoLabel != "" {
							ed.Buffer.NameStep(undoLabel)
						}
						ed.Buffer.Edit(edit)
					})
				} else {
					ed.Buffer.EditRemote(edit)
				}
			}
			if strings.ReplaceAll(ed.Buffer.String(), "\r\n", "\n") == normSrc {
				ed.Buffer.MarkSavedAt(ed.Buffer.Snapshot())
			}
		}
		if ed.DiffBase == nil {
			ed.DiffBase = editor.NewBuffer(normSrc)
		} else {
			curBase := strings.ReplaceAll(ed.DiffBase.String(), "\r\n", "\n")
			if patch, changed := coreasterdoc.ComputeMinimalDiffPatch(curBase, normSrc, "diff_base", ""); changed {
				ed.DiffBase.EditRemote(editor.Edit{Start: patch.ByteStart, End: patch.ByteEnd, Text: patch.Replacement})
			}
		}
		if !composing {
			if a.liveEditorSynced == nil {
				a.liveEditorSynced = map[string]string{}
			}
			a.liveEditorSynced[ek] = normSrc
		}
	}
}

func (a *app) syncOpenLiveViewsForFile(relPath string, ld *vault.LiveDocument) {
	if a == nil || ld == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	for key, v := range a.liveViews {
		if v != nil && pipeKeyMatchesRelPath(key, relPath) {
			v.Doc = ld.Parsed
			v.SyncDocEngineSource(ld.Source)
			v.Invalidate()
		}
	}
}

func (a *app) flushLiveEditorsUnder(relPath string) {
	if a == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	a.flushPendingProseSync(false)
	if len(a.liveEditors) == 0 {
		return
	}
	norm := normalizeVaultRelPath(relPath)
	type pendingBuf struct {
		key  string
		rel  string
		text string
	}
	var dirty []pendingBuf
	for k, ed := range a.liveEditors {
		if ed == nil || ed.Buffer == nil || ed.ReadOnly {
			continue
		}
		extracted, ok := extractRelPathFromPipeKey(k)
		if !ok {
			extracted = k
		}
		extracted = normalizeVaultRelPath(extracted)
		if _, match := remapRelPathOrPrefix(extracted, norm, norm); !match {
			continue
		}
		if !vault.IsNoteFileName(extracted) {
			continue
		}
		bufText := strings.ReplaceAll(ed.Buffer.String(), "\r\n", "\n")
		if synced, ok := a.liveEditorSynced[k]; ok && synced == bufText {
			continue
		}
		dirty = append(dirty, pendingBuf{key: k, rel: extracted, text: bufText})
	}
	for _, item := range dirty {
		ld, err := a.docStore.Open(item.rel)
		if err != nil || ld == nil {
			continue
		}
		if strings.ReplaceAll(ld.Source, "\r\n", "\n") != item.text {
			ld.ApplySourceDraft(item.text)
		}
		if err := ld.Flush(); err == nil {
			a.clearEmergencyDraft(item.rel)
			if a.liveEditorSynced == nil {
				a.liveEditorSynced = map[string]string{}
			}
			a.liveEditorSynced[item.key] = item.text
			if a.vaultIndex != nil {
				a.vaultIndex.UpsertSource(item.rel, ld.Source)
			}
			a.syncOpenLiveViewsForFile(item.rel, ld)
		}
	}
}

func (a *app) flushDirtyDocsUnder(relPath string) {
	if a == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	a.flushLiveEditorsUnder(relPath)
	a.docStore.FlushUnder(relPath)
}

func (a *app) reloadOpenDocsChangedOnDiskAfterVaultRewrite() {
	if a == nil || a.vault == nil || a.docStore == nil {
		return
	}
	rels := make([]string, 0, len(a.docStore.Docs))
	for rel := range a.docStore.Docs {
		rels = append(rels, rel)
	}
	for _, rel := range rels {
		ld := a.docStore.Docs[rel]
		if ld == nil || ld.IsDirty() {
			continue
		}
		changed, _ := ld.ReloadIfExternalChangedSafe()
		if !changed {
			if rawBytes, err := os.ReadFile(ld.AbsPath); err == nil {
				if strings.ReplaceAll(string(rawBytes), "\r\n", "\n") != strings.ReplaceAll(ld.Source, "\r\n", "\n") {
					ld.DiskMtime = time.Time{}
					changed, _ = ld.ReloadIfExternalChangedSafe()
				}
			}
		}
		if changed {
			if a.vaultIndex != nil {
				a.vaultIndex.UpsertSource(rel, ld.Source)
			}
			a.resetLiveDraftCachesForFile(rel)
			a.syncOpenLiveViewsForFile(rel, ld)
		}
	}
}

func (a *app) migrateDocPathState(oldRel, newRel string) {
	a.migrateDocPathStateWithTitle(oldRel, newRel, "")
}

func (a *app) migrateDocPathStateWithTitle(oldRel, newRel, newTitle string) {
	if a == nil {
		return
	}
	oldRel = normalizeVaultRelPath(oldRel)
	newRel = normalizeVaultRelPath(newRel)
	if oldRel == "" || newRel == "" || oldRel == newRel {
		return
	}
	a.clearEmergencyDraft(oldRel)
	if a.docStore != nil {
		migrated := a.docStore.RenamePrefix(oldRel, newRel)
		for _, k := range migrated {
			a.clearEmergencyDraft(k)
		}
	}
	migratePipePathKeys(a.liveTitleDrafts, oldRel, newRel)
	migratePipePathKeys(a.liveDateDrafts, oldRel, newRel)
	migratePipePathKeys(a.liveEditorSynced, oldRel, newRel)
	migrateStringKeyedMap(a.pendingFindQuery, oldRel, newRel)
	migrateStringKeyedMap(a.docSelectedStep, oldRel, newRel)
	migrateStringKeyedMap(a.docActiveSelection, oldRel, newRel)
	migrateStringKeyedMap(a.sealedDocCache, oldRel, newRel)
	migrateStringKeyedMap(a.activeRunByDoc, oldRel, newRel)
	migrateStringKeyedMap(a.reviewRunByDoc, oldRel, newRel)
	migrateStringKeyedMap(a.runErrByDoc, oldRel, newRel)
	migrateStringKeyedMap(a.cachedAssays, oldRel, newRel)
	migratePipePathKeys(a.liveEditors, oldRel, newRel)

	// Migrate header sync draft keys stored inside docFindQueries.
	if a.docFindQueries != nil {
		for _, pfx := range []string{"hdr-sync-title:", "hdr-sync-date:"} {
			type moveItem struct {
				oldKey string
				newKey string
				val    *string
			}
			var moves []moveItem
			for k, v := range a.docFindQueries {
				if strings.HasPrefix(k, pfx) {
					rel := strings.TrimPrefix(k, pfx)
					if nk, ok := remapRelPathOrPrefix(rel, oldRel, newRel); ok {
						moves = append(moves, moveItem{oldKey: k, newKey: pfx + nk, val: v})
					}
				}
			}
			for _, mv := range moves {
				delete(a.docFindQueries, mv.oldKey)
				a.docFindQueries[mv.newKey] = mv.val
			}
		}
	}

	// Evict liveViews and view-keyed UI state bound to the old path so closures cannot capture oldRel.
	for k := range a.liveViews {
		if _, ok := remapPipePathKey(k, oldRel, newRel); ok {
			delete(a.liveViews, k)
			delete(a.prevViewFocusedCell, k)
			delete(a.prevViewSelectedGroup, k)
			delete(a.prevViewSelectedGroupSet, k)
		}
	}
	// Clear cached select expectations referencing the renamed folder/path so pooled selects re-sync cleanly.
	for k, v := range a.selectExpected {
		if _, ok := remapRelPathOrPrefix(v, oldRel, newRel); ok {
			delete(a.selectExpected, k)
			delete(a.selectSyncing, k)
		}
	}
	if nk, ok := remapRelPathOrPrefix(a.prevActiveFilePath, oldRel, newRel); ok {
		a.prevActiveFilePath = nk
	}
	if nk, ok := remapRelPathOrPrefix(a.lastWorkbenchSourceFile, oldRel, newRel); ok {
		a.lastWorkbenchSourceFile = nk
	}
	if a.tools != nil {
		if nk, ok := remapRelPathOrPrefix(a.tools.WritebackTarget.DocumentPath, oldRel, newRel); ok {
			a.tools.WritebackTarget.DocumentPath = nk
		}
		if a.tools.PendingWriteback != nil {
			if nk, ok := remapRelPathOrPrefix(a.tools.PendingWriteback.Target.DocumentPath, oldRel, newRel); ok {
				a.tools.PendingWriteback.Target.DocumentPath = nk
			}
		}
	}
	if a.vault != nil {
		_ = scicamera.MoveGalleryMeta(a.vault.Root, oldRel, newRel)
	}
	a.filePreviewCache = nil
	if a.labGallery != nil {
		a.labGallery.dirty = true
	}
	if a.shell != nil {
		if nk, ok := remapRelPathOrPrefix(a.shell.CurrentDocRelPath, oldRel, newRel); ok {
			a.shell.CurrentDocRelPath = nk
		}
		if a.vault != nil {
			a.shell.PinnedNotes = append([]string(nil), a.vault.Config.PinnedNotes...)
		}
		a.shell.SyncFileRename(oldRel, newRel, newTitle)
	}
	a.lastCompanionKey = ""
}

func (a *app) syncVaultDiskSignatureAfterLocalOp() {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return
	}
	if a.vaultWatcher != nil {
		a.vaultWatcher.SyncSnapshot()
	}
	vaultSig, pantrySig := computeVaultDiskSignatures(a.vault.Root)
	st := a.f1State()
	st.mu.Lock()
	a.lastVaultSig, a.lastPantrySig = vaultSig, pantrySig
	st.mu.Unlock()
}

func (a *app) renameVaultPath(relPath, newName string) {
	if a.vault == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	a.flushDirtyDocsUnder(relPath)
	newRel, err := a.vault.Rename(relPath, newName)
	if err != nil {
		msg := fmt.Sprintf("重命名失败：%v", err)
		a.syncErr = msg
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
		}
		return
	}
	if newRel == relPath {
		return
	}
	displayTitle := strings.TrimSpace(newName)
	lowTitle := strings.ToLower(displayTitle)
	if strings.HasSuffix(lowTitle, ".md") {
		displayTitle = displayTitle[:len(displayTitle)-len(".md")]
	}
	a.migrateDocPathStateWithTitle(relPath, newRel, displayTitle)
	a.reloadOpenDocsChangedOnDiskAfterVaultRewrite()
	a.filePreviewCache = nil
	if a.labGallery != nil {
		a.labGallery.dirty = true
	}
	a.refreshVaultTreeAndCalendar()
	a.saveVaultWorkspace()
	a.syncVaultDiskSignatureAfterLocalOp()
	a.invalidateUI()
}

func (a *app) moveVaultFile(srcRel, destFolderRel string) {
	if a.vault == nil || srcRel == "" {
		return
	}
	// Flush any dirty in-memory LiveDocuments & Source Mode buffers (file or folder children) before moving.
	a.flushDirtyDocsUnder(srcRel)
	newRel, err := a.vault.Move(srcRel, destFolderRel)
	if err != nil {
		msg := fmt.Sprintf("移动失败：%v", err)
		a.syncErr = msg
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
		}
		return
	}
	if newRel == srcRel {
		return
	}
	a.migrateDocPathState(srcRel, newRel)
	a.reloadOpenDocsChangedOnDiskAfterVaultRewrite()
	a.filePreviewCache = nil
	if a.labGallery != nil {
		a.labGallery.dirty = true
	}
	a.refreshVaultTreeAndCalendar()
	a.saveVaultWorkspace()
	a.syncVaultDiskSignatureAfterLocalOp()
	a.invalidateUI()
}

func (a *app) deleteVaultFile(relPath string) {
	if a.vault == nil || relPath == "" {
		return
	}
	normRel := normalizeVaultRelPath(relPath)
	// Stop all pending debounce timers BEFORE touching disk so no background write can race or resurrect.
	if a.docStore != nil {
		a.docStore.CancelDraftTimersUnder(normRel)
	}
	if _, err := a.vault.Trash(normRel); err != nil {
		msg := fmt.Sprintf("移入回收站失败：%v", err)
		a.syncErr = msg
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
		}
		return
	}
	a.clearEmergencyDraft(normRel)
	if a.docStore != nil {
		for _, k := range a.docStore.CancelAndEvictUnder(normRel) {
			a.clearEmergencyDraft(k)
		}
	}
	if len(a.vault.Config.PinnedNotes) > 0 {
		keptPins := make([]string, 0, len(a.vault.Config.PinnedNotes))
		removedPin := false
		for _, p := range a.vault.Config.PinnedNotes {
			if _, ok := remapRelPathOrPrefix(p, normRel, normRel); ok {
				removedPin = true
				continue
			}
			keptPins = append(keptPins, p)
		}
		if removedPin {
			a.vault.Config.PinnedNotes = keptPins
			_ = a.vault.SaveConfig()
		}
	}
	deletePipePathKeys(a.liveTitleDrafts, normRel)
	deletePipePathKeys(a.liveDateDrafts, normRel)
	deletePipePathKeys(a.liveEditorSynced, normRel)
	deleteMatchingPathKeys(a.pendingFindQuery, normRel)
	deleteMatchingPathKeys(a.docSelectedStep, normRel)
	deleteMatchingPathKeys(a.docActiveSelection, normRel)
	deleteMatchingPathKeys(a.sealedDocCache, normRel)
	deleteMatchingPathKeys(a.activeRunByDoc, normRel)
	deleteMatchingPathKeys(a.reviewRunByDoc, normRel)
	deleteMatchingPathKeys(a.runErrByDoc, normRel)
	deleteMatchingPathKeys(a.cachedAssays, normRel)
	deletePipePathKeys(a.liveEditors, normRel)
	for k := range a.liveViews {
		if _, ok := remapPipePathKey(k, normRel, normRel); ok {
			delete(a.liveViews, k)
			delete(a.prevViewFocusedCell, k)
			delete(a.prevViewSelectedGroup, k)
			delete(a.prevViewSelectedGroupSet, k)
		}
	}
	if a.tools != nil && a.tools.HasExplicitWritebackTarget() {
		if _, ok := remapRelPathOrPrefix(a.tools.WritebackTarget.DocumentPath, normRel, normRel); ok {
			a.tools.ClearWritebackTarget()
			a.writebackBoundFromTab = false
		}
	}
	a.filePreviewCache = nil
	if a.labGallery != nil {
		a.labGallery.dirty = true
	}
	if a.shell != nil {
		a.shell.CloseTabsForFile(normRel)
	}
	a.lastCompanionKey = ""
	a.refreshVaultTreeAndCalendar()
	a.saveVaultWorkspace()
	a.syncVaultDiskSignatureAfterLocalOp()
	a.invalidateUI()
}

func (a *app) restoreVaultTrash(trashName string) {
	if a.vault == nil || trashName == "" {
		return
	}
	restoredRel, err := a.vault.RestoreFromTrash(trashName)
	if err != nil {
		a.syncErr = fmt.Sprintf("恢复文件失败：%v", err)
		return
	}
	a.refreshVaultTreeAndCalendar()
	if vault.IsNoteFileName(restoredRel) {
		a.openVaultFileInActivePane(restoredRel, "")
	}
}

func (a *app) syncActiveDocCompanionState(relPath, source string, doc *asterdoc.Document) {
	if a.shell == nil || a.vault == nil || relPath == "" {
		return
	}
	cacheKey := fmt.Sprintf("%s|%d|%x", relPath, len(source), asterdoc.FastSourceHash(relPath, source))
	if a.lastCompanionKey == cacheKey && a.shell.CurrentDocRelPath == relPath {
		return
	}
	a.lastCompanionKey = cacheKey
	if a.shell.CurrentDocRelPath != relPath {
		a.shell.CurrentRelatedDocs = nil
	}
	a.shell.CurrentDocRelPath = relPath
	if doc != nil {
		stepTree := asterdoc.CachedParseStepTree(source, doc, -1)
		a.shell.SetStatusMeta(fmt.Sprintf("%d 步骤 · %d 模块", len(stepTree.Flat), len(doc.Modules)))

		// Live keystroke-fresh projection for Right-Sidebar Calendar (default Day View)
		proj := asterdoc.ProjectSchedule(doc, nil, time.Now())
		liveTitle := strings.TrimSpace(doc.Frontmatter.Title)
		if liveTitle == "" {
			liveTitle = strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath))
		}
		liveDate := asterdoc.NormalizeDateYMD(proj.ScheduledDate)
		var startHr float32
		if proj.StartTimeSet && proj.StartTime != "" {
			var hh, mm int
			if _, err := fmt.Sscanf(proj.StartTime, "%d:%d", &hh, &mm); err == nil && hh >= 0 && hh < 24 && mm >= 0 && mm < 60 {
				startHr = float32(hh) + float32(mm)/60.0
			}
		}
		liveSteps := make([]shell.CalendarDayStep, 0, len(proj.Steps))
		hasOvernight := false
		for _, ss := range proj.Steps {
			if ss.Overnight {
				hasOvernight = true
			}
			dayOff := 0
			if ss.DayOffset != nil {
				dayOff = *ss.DayOffset
			}
			startMin := -1
			if ss.AtHHMM != "" {
				var hh, mm int
				if _, err := fmt.Sscanf(ss.AtHHMM, "%d:%d", &hh, &mm); err == nil && hh >= 0 && hh < 24 && mm >= 0 && mm < 60 {
					startMin = hh*60 + mm
				}
			} else if !ss.PlannedAt.IsZero() && (proj.StartTimeSet || ss.TimeConstraint != asterdoc.TimeUnscheduled) {
				locT := ss.PlannedAt.In(time.Local)
				startMin = locT.Hour()*60 + locT.Minute()
			}
			ak := "hands_on"
			if ss.ActionKind == asterdoc.ActionWait {
				ak = "wait"
			}
			stStatus := "todo"
			switch ss.Status {
			case asterdoc.StepCompleted:
				stStatus = "done"
			case asterdoc.StepInProgress:
				stStatus = "in_progress"
			}
			durMin := ss.DurationMin
			if ss.HasDuration && durMin <= 0 && ss.DurationSec > 0 {
				durMin = (ss.DurationSec + 59) / 60
			}
			liveSteps = append(liveSteps, shell.CalendarDayStep{
				StepID:           ss.StepID,
				Title:            ss.Title,
				DateYMD:          ss.DateYMD,
				DayOffset:        dayOff,
				AtHHMM:           ss.AtHHMM,
				StartMin:         startMin,
				HasDuration:      ss.HasDuration,
				DurationMin:      durMin,
				DurationInferred: ss.DurationInferred,
				HandsOnSec:       ss.HandsOnSec,
				WaitSec:          ss.WaitSec,
				Overnight:        ss.Overnight,
				FollowupHint:     ss.FollowupHint,
				ActionKind:       ak,
				Status:           stStatus,
			})
		}
		a.shell.SyncLiveDocCalendar(&shell.LiveDocCalendarSnapshot{
			RelPath:      relPath,
			Title:        liveTitle,
			DateYMD:      liveDate,
			StartTime:    proj.StartTime,
			StartHour:    startHr,
			StartTimeSet: proj.StartTimeSet,
			HandsOnSec:   proj.HandsOnSec,
			WaitSec:      proj.WaitSec,
			Overnight:    hasOvernight,
			DaySteps:     liveSteps,
		})
	}
	a.shell.CurrentSnapshots = a.vault.ListSnapshots(relPath)
	if a.vaultIndex != nil {
		a.shell.CurrentBacklinks = a.vaultIndex.BacklinksFor(relPath)
		a.shell.VaultTimers = a.vaultIndex.ActiveTimers()
	}
	var matchedReagents []shell.MatchedReagentItem
	var pantryDiags []shell.DiagnosticItem
	if a.tools != nil {
		srcLower := strings.ToLower(source)
		seenReag := map[string]bool{}
		for _, p := range a.tools.Pantry.Items {
			pName := strings.TrimSpace(p.Name)
			if len([]rune(pName)) < 2 || seenReag[pName] {
				continue
			}
			if !strings.Contains(srcLower, strings.ToLower(pName)) {
				continue
			}
			seenReag[pName] = true
			matchedReagents = append(matchedReagents, shell.MatchedReagentItem{
				ID:        p.ID,
				Name:      pName,
				Location:  p.Location,
				Status:    p.Status,
				ExpiresOn: p.ExpiresOn,
			})
			switch p.Status {
			case "expired":
				pantryDiags = append(pantryDiags, shell.DiagnosticItem{
					Code:         "PANTRY_EXPIRED",
					Severity:     string(astercore.SeverityBlocking),
					Path:         "pantry." + p.ID,
					Message:      fmt.Sprintf("文中提及试剂「%s」在储藏室中已过期（%s）", pName, p.ExpiresOn),
					PantryItemID: p.ID,
				})
			case "exhausted":
				pantryDiags = append(pantryDiags, shell.DiagnosticItem{
					Code:         "PANTRY_EXHAUSTED",
					Severity:     string(astercore.SeverityNeedsConfirmation),
					Path:         "pantry." + p.ID,
					Message:      fmt.Sprintf("文中提及试剂「%s」在储藏室中已用尽", pName),
					PantryItemID: p.ID,
				})
			case "near_expiry":
				pantryDiags = append(pantryDiags, shell.DiagnosticItem{
					Code:         "PANTRY_NEAR_EXPIRY",
					Severity:     string(astercore.SeverityNeedsConfirmation),
					Path:         "pantry." + p.ID,
					Message:      fmt.Sprintf("文中提及试剂「%s」即将过期（%s）", pName, p.ExpiresOn),
					PantryItemID: p.ID,
				})
			}
		}
		sort.SliceStable(matchedReagents, func(i, j int) bool {
			rank := func(st string) int {
				switch st {
				case "expired":
					return 0
				case "exhausted":
					return 1
				case "near_expiry":
					return 2
				default:
					return 3
				}
			}
			ri, rj := rank(matchedReagents[i].Status), rank(matchedReagents[j].Status)
			if ri != rj {
				return ri < rj
			}
			return matchedReagents[i].Name < matchedReagents[j].Name
		})
		if len(matchedReagents) > 8 {
			matchedReagents = matchedReagents[:8]
		}
	}
	a.shell.CurrentMatchedReagents = matchedReagents

	a.shell.CurrentDiagnostics = pantryDiags
	a.shell.CurrentDocSuggestions = nil

	if a.vaultIndex != nil {
		idx := a.vaultIndex
		targetRel := relPath
		toShellRelated := func(hits []vault.RelatedDocHit) []shell.RelatedDocItem {
			out := make([]shell.RelatedDocItem, 0, len(hits))
			for _, h := range hits {
				out = append(out, shell.RelatedDocItem{
					RelPath: h.RelPath,
					Title:   h.Title,
					Date:    h.Date,
					Folder:  h.Folder,
					Score:   h.Score,
					Reason:  h.Reason,
				})
			}
			return out
		}
		if a.windowReady {
			go func() {
				defer diag.RecoverAndLog("related-docs")
				relHits := toShellRelated(idx.RelatedDocs(targetRel, 3))
				mygo.RunOnMain(func() {
					if a.shell != nil && a.shell.CurrentDocRelPath == targetRel {
						changed := !relatedDocsEqual(a.shell.CurrentRelatedDocs, relHits)
						a.shell.CurrentRelatedDocs = relHits
						if changed && a.shell.RightOpen && (a.shell.RightTab == 0 || a.shell.RightTab == 1) && !a.hasActiveComposingEditor() {
							a.shell.Invalidate()
						}
					}
				})
			}()
		} else {
			a.shell.CurrentRelatedDocs = toShellRelated(idx.RelatedDocs(targetRel, 3))
		}
	}
}

func applyDocSuggestionYAML(src string, byteOffset int, origLine string, fencedYAML string) (string, bool) {
	if strings.TrimSpace(fencedYAML) == "" {
		return src, false
	}
	insertPos := -1
	if byteOffset >= 0 && byteOffset < len(src) {
		lineEnd := len(src)
		if nl := strings.IndexByte(src[byteOffset:], '\n'); nl >= 0 {
			lineEnd = byteOffset + nl
		}
		seg := strings.TrimSpace(src[byteOffset:lineEnd])
		if origLine == "" || strings.Contains(seg, strings.TrimSpace(origLine)) || seg == strings.TrimSpace(origLine) {
			insertPos = lineEnd
		}
	}
	if insertPos < 0 && strings.TrimSpace(origLine) != "" {
		if idx := strings.Index(src, strings.TrimSpace(origLine)); idx >= 0 {
			lineEnd := len(src)
			if nl := strings.IndexByte(src[idx:], '\n'); nl >= 0 {
				lineEnd = idx + nl
			}
			insertPos = lineEnd
		}
	}
	if insertPos < 0 {
		return src, false
	}
	prefix := "\n\n"
	if insertPos < len(src) && src[insertPos] == '\n' {
		insertPos++
		prefix = "\n"
	}
	suffix := "\n\n"
	if insertPos < len(src) && strings.HasPrefix(src[insertPos:], "\n") {
		suffix = "\n"
	}
	return src[:insertPos] + prefix + strings.TrimSpace(fencedYAML) + suffix + src[insertPos:], true
}

func (a *app) restoreSnapshotFromHistory(relPath, snapshotID string) {
	if a.vault == nil || a.docStore == nil || relPath == "" || snapshotID == "" {
		return
	}
	snapSrc, err := a.vault.ReadSnapshot(relPath, snapshotID)
	if err != nil {
		a.syncErr = fmt.Sprintf("读取历史快照失败：%v", err)
		return
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		a.syncErr = fmt.Sprintf("打开文档失败：%v", err)
		return
	}
	_ = a.vault.RecordSnapshot(relPath, ld.Source, true)
	if err := ld.ApplyEdit(snapSrc); err != nil {
		a.syncErr = fmt.Sprintf("恢复快照失败：%v", err)
		return
	}
	ld.NotifySaved(a.vault, true)
	if a.vaultIndex != nil {
		a.vaultIndex.UpsertSource(relPath, ld.Source)
	}
	a.resetLiveDraftCachesForFile(relPath)
	a.lastCompanionKey = ""
	a.refreshVaultTreeAndCalendar()
	a.syncActiveDocCompanionState(relPath, ld.Source, ld.Parsed)
}

func (a *app) resetLiveDraftCachesForFile(relPath string) {
	normRel := normalizeVaultRelPath(relPath)
	if normRel == "" {
		return
	}
	deletePipePathKeys(a.liveEditorSynced, normRel)
	deletePipePathKeys(a.liveEditors, normRel)
	deletePipePathKeys(a.liveTitleDrafts, normRel)
	deletePipePathKeys(a.liveDateDrafts, normRel)
	var latestSrc string
	var latestDoc *asterdoc.Document
	if a.docStore != nil {
		if ld, ok := a.docStore.Docs[normRel]; ok && ld != nil {
			latestSrc = ld.Source
			latestDoc = ld.Parsed
		} else if ld, ok := a.docStore.Docs[relPath]; ok && ld != nil {
			latestSrc = ld.Source
			latestDoc = ld.Parsed
		}
	}
	for key, v := range a.liveViews {
		if v != nil && pipeKeyMatchesRelPath(key, normRel) {
			v.ClearTextDrafts()
			if latestDoc != nil {
				v.Doc = latestDoc
			}
			if latestSrc != "" {
				v.SyncDocEngineSource(latestSrc)
			}
			v.Invalidate()
		}
	}
}

func (a *app) undoActiveLiveDoc() {
	if a.shell == nil || a.docStore == nil {
		return
	}
	a.flushPendingProseSync(false)
	tab := a.shell.ActiveTab()
	if tab == nil || tab.Kind != shell.TabFile || tab.FilePath == "" {
		a.designUndo()
		return
	}
	if ld, err := a.docStore.Open(tab.FilePath); err == nil {
		if ld.Undo() {
			a.resetLiveDraftCachesForFile(tab.FilePath)
			a.syncOpenLiveViewsForFile(tab.FilePath, ld)
			a.refreshVaultTreeAndCalendar()
			a.invalidateUI()
		}
	}
}

func (a *app) redoActiveLiveDoc() {
	if a.shell == nil || a.docStore == nil {
		return
	}
	a.flushPendingProseSync(false)
	tab := a.shell.ActiveTab()
	if tab == nil || tab.Kind != shell.TabFile || tab.FilePath == "" {
		a.designRedo()
		return
	}
	if ld, err := a.docStore.Open(tab.FilePath); err == nil {
		if ld.Redo() {
			a.resetLiveDraftCachesForFile(tab.FilePath)
			a.syncOpenLiveViewsForFile(tab.FilePath, ld)
			a.refreshVaultTreeAndCalendar()
			a.invalidateUI()
		}
	}
}

func (a *app) revealPathInOS(relPath string) {
	if a.vault == nil {
		return
	}
	abs := a.vault.AbsPath(relPath)
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		_ = mygo.Shell.OpenPath(abs)
		return
	}
	mygo.Shell.ShowItemInFolder(abs)
}

func probeDirWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("无法创建或访问实验库目录：%w", err)
	}
	f, err := os.CreateTemp(dir, ".asterlab-write-probe-*")
	if err != nil {
		return fmt.Errorf("实验库目录不可写：%w", err)
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

func (a *app) switchVaultRoot(newPath string) {
	_ = a.switchVaultRootErr(newPath)
}

func (a *app) switchVaultRootErr(newPath string) error {
	newPath = strings.TrimSpace(newPath)
	if newPath == "" {
		return fmt.Errorf("实验库路径不能为空")
	}
	clean := filepath.Clean(newPath)
	if err := probeDirWritable(clean); err != nil {
		a.syncErr = err.Error()
		return err
	}
	a.liveViews = nil
	a.liveEditors = nil
	a.liveEditorSynced = nil
	a.liveTitleDrafts = nil
	a.liveDateDrafts = nil
	a.lastCompanionKey = ""
	a.writebackBoundFromTab = false
	a.prevActiveTabKind = 0
	a.prevActiveFilePath = ""
	a.lastWorkbenchSourceKind = 0
	a.lastWorkbenchSourceFile = ""
	a.designSelected = ""
	a.scrollToStepID = ""
	a.newExpFolder = ""
	a.clearDocSelectedSteps()
	if a.tools != nil {
		a.tools.ClearWritebackTarget()
	}
	if err := a.initVaultWorkspace(clean); err != nil {
		a.syncErr = fmt.Sprintf("切换实验库失败：%v", err)
		return fmt.Errorf("切换实验库失败：%w", err)
	}
	if a.vault != nil {
		saveLastVaultRoot(a.vault.Root)
		a.syncRecentVaultsToShell()
		if a.plugins != nil {
			a.plugins.NotifyWorkspaceChanged(a.vault.Root)
		}
	}
	a.wireSyncAndBackupShellCallbacks()
	if a.shell != nil {
		a.shell.EnsureTabs()
		if a.vault != nil {
			a.shell.PushToast(kit.Toast{
				Tone:    kit.ToastSuccess,
				Message: "已进入实验库：" + filepath.Base(a.vault.Root),
			})
		}
	}
	a.syncErr = ""
	return nil
}

func (a *app) createVaultAt(targetPath string, seedDemo bool) error {
	targetPath = strings.TrimSpace(targetPath)
	if targetPath == "" {
		return fmt.Errorf("实验库路径不能为空")
	}
	clean := filepath.Clean(targetPath)
	if err := a.switchVaultRootErr(clean); err != nil {
		return err
	}
	if seedDemo && a.vault != nil {
		a.openOrSeedUserGuideDoc()
	}
	return nil
}

func (a *app) openSandboxVault() {
	defDir := vault.DefaultVaultDir()
	if defDir == "" {
		return
	}
	a.switchVaultRoot(defDir)
}

func (a *app) removeRecentVault(vaultPath string) {
	clean := filepath.Clean(strings.TrimSpace(vaultPath))
	if clean == "" {
		return
	}
	prefs := loadVaultPrefs()
	var kept []string
	for _, p := range prefs.RecentVaults {
		if !strings.EqualFold(filepath.Clean(strings.TrimSpace(p)), clean) {
			kept = append(kept, p)
		}
	}
	prefs.RecentVaults = kept
	saveVaultPrefs(prefs)
	a.syncRecentVaultsToShell()
}

func (a *app) setFolderDefaultTemplate(folderRel, templateRel string) {
	if a.vault == nil {
		return
	}
	folderRel = strings.TrimSpace(folderRel)
	if folderRel == "" {
		return
	}
	if a.vault.Config.FolderTemplates == nil {
		a.vault.Config.FolderTemplates = map[string]string{}
	}
	templateRel = strings.TrimSpace(templateRel)
	if templateRel == "" {
		delete(a.vault.Config.FolderTemplates, folderRel)
	} else {
		a.vault.Config.FolderTemplates[folderRel] = templateRel
	}
	_ = a.vault.SaveConfig()
	if a.shell != nil {
		a.shell.FolderTemplates = a.vault.Config.FolderTemplates
	}
}

// computeVaultDiskSignatures hashes the directory structure + file mtimes/sizes of
// all polyglot Vault files (`.md`, `.csv`, `.tsv`, `.xlsx`, images, `.pdf`, `.txt`,
// and `assets/**`) plus Vault-local `.asterlab/pantry-*.json` files.
// Runs safely off the main UI goroutine so external Agent/editor/Python writes appear automatically.
func computeVaultDiskSignatures(vaultRoot string) (vaultSig, pantrySig string) {
	if strings.TrimSpace(vaultRoot) == "" {
		return "", ""
	}
	var entries []string
	_ = filepath.WalkDir(vaultRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == vaultRoot {
			return nil
		}
		name := d.Name()
		if vault.IsHiddenVaultFileName(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rErr := filepath.Rel(vaultRoot, path)
		if rErr != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() {
			entries = append(entries, "D:"+slash)
			return nil
		}
		inAssets := strings.HasPrefix(slash, vault.AssetsDirName+"/")
		if !inAssets && vault.ClassifyFileKind(name) == "" {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return nil
		}
		entries = append(entries, fmt.Sprintf("F:%s:%d:%d", slash, info.Size(), info.ModTime().UnixNano()))
		return nil
	})
	sort.Strings(entries)
	vh := sha256.New()
	for _, e := range entries {
		vh.Write([]byte(e))
		vh.Write([]byte{'\n'})
	}
	vaultSig = hex.EncodeToString(vh.Sum(nil))
	pantrySig = computePantryDiskSignature(vaultRoot)
	return vaultSig, pantrySig
}

// computePantryDiskSignature computes a fast stat-only signature over
// `<vaultRoot>/.asterlab/pantry.jsonl` (and legacy JSON files) without walking
// the vault directory tree.
func computePantryDiskSignature(vaultRoot string) string {
	if strings.TrimSpace(vaultRoot) == "" {
		return ""
	}
	ph := sha256.New()
	for _, fname := range []string{pantryJSONLFileName, "pantry-ledger.json", "pantry-meta.json", "pantry-boxes.json"} {
		p := filepath.Join(vaultRoot, vault.SystemDirName, fname)
		if info, err := os.Stat(p); err == nil {
			fmt.Fprintf(ph, "%s:%d:%d\n", fname, info.Size(), info.ModTime().UnixNano())
		} else {
			fmt.Fprintf(ph, "%s:missing\n", fname)
		}
	}
	return hex.EncodeToString(ph.Sum(nil))
}

// syncVaultDiskChangesNow compares current disk signatures against cached signatures
// and refreshes the left file tree, calendar, open clean LiveDocuments, gallery, and Pantry on change.
// Respects dirty open buffers so unsaved edits are NEVER overwritten.
func (a *app) syncVaultDiskChangesNow() bool {
	if a.vault == nil || a.vault.Root == "" {
		return false
	}
	nextVaultSig, nextPantrySig := computeVaultDiskSignatures(a.vault.Root)
	return a.applyVaultDiskSignatures(nextVaultSig, nextPantrySig)
}

func (a *app) applyVaultDiskSignatures(nextVaultSig, nextPantrySig string) bool {
	if a.vault == nil || a.vault.Root == "" {
		return false
	}
	st := a.f1State()
	st.mu.Lock()
	vaultChanged := nextVaultSig != "" && nextVaultSig != a.lastVaultSig
	pantryChanged := nextPantrySig != "" && nextPantrySig != a.lastPantrySig
	if !vaultChanged && !pantryChanged {
		st.mu.Unlock()
		return false
	}
	a.lastVaultSig = nextVaultSig
	a.lastPantrySig = nextPantrySig
	st.mu.Unlock()

	if vaultChanged {
		if a.docStore != nil {
			for _, rel := range a.docStore.ReloadAllExternalChangedRespectingDirty() {
				a.resetLiveDraftCachesForFile(rel)
			}
			var gone []string
			for rel, ld := range a.docStore.Docs {
				if ld != nil && ld.Dirty {
					continue
				}
				if _, statErr := os.Stat(a.vault.AbsPath(rel)); os.IsNotExist(statErr) {
					gone = append(gone, rel)
				}
			}
			for _, rel := range gone {
				a.docStore.Evict(rel)
				a.resetLiveDraftCachesForFile(rel)
			}
		}
		a.filePreviewCache = nil
		if a.labGallery != nil {
			a.labGallery.dirty = true
		}
		a.lastCompanionKey = ""
		a.refreshVaultTreeAndCalendar()
	}
	if pantryChanged {
		if a.tools != nil && !a.tools.PantryDialogOpen && !a.tools.PantryBoxDialogOpen && !a.tools.VivariumDialogOpen {
			a.tools.ResetPantryState()
		}
		a.lastCompanionKey = ""
		a.syncPantrySnapshotToShell()
	}
	return true
}

// startVaultWatcher starts the lightweight debounced background VaultWatcher for the active Vault.
// External file creates/modifies/deletes refresh the file tree, calendar, and gallery while
// strictly respecting unsaved dirty open LiveDocument buffers.
func (a *app) startVaultWatcher() {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return
	}
	a.stopVaultWatcher()
	curVault := a.vault
	w, err := vault.NewVaultWatcher(curVault, vault.VaultWatcherOptions{
		PollInterval: 350 * time.Millisecond,
		Debounce:     120 * time.Millisecond,
		OnChange: func(_ []vault.VaultEvent) {
			a.postUI(func() {
				if a.vault != curVault {
					return
				}
				if a.hasPendingProseSync() || a.hasActiveComposingEditor() {
					return
				}
				if a.syncVaultDiskChangesNow() {
					a.invalidateUI()
				}
			})
		},
	})
	if err != nil {
		return
	}
	if err := w.Start(context.Background()); err != nil {
		return
	}
	a.vaultWatcher = w
}

// stopVaultWatcher cleanly stops the background VaultWatcher and drains its goroutines.
func (a *app) stopVaultWatcher() {
	if a == nil || a.vaultWatcher == nil {
		return
	}
	a.vaultWatcher.Stop()
	a.vaultWatcher = nil
}

// wireScientificNotebookV2Callbacks connects all Wave-1 3-Zoom Calendar direct-manipulation
// callbacks and all Wave-2 polyglot file tree / preview / tab / AsterNous callbacks.
func (a *app) wireScientificNotebookV2Callbacks() {
	if a == nil || a.shell == nil {
		return
	}

	editDocAtomic := func(relPath, undoLabel string, transform func(src string) (string, error)) {
		if a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
			return
		}
		if a.isDocumentSealed(relPath) {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "当前实验记录已电子签章锁定，只读状态下不可修改"})
			}
			a.invalidateUI()
			return
		}
		ld, err := a.docStore.Open(relPath)
		if err != nil || ld == nil {
			return
		}
		next, tErr := transform(ld.Source)
		if tErr != nil {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "更新日程失败：" + tErr.Error()})
			}
			a.invalidateUI()
			return
		}
		if next == ld.Source {
			return
		}
		if err := a.commitDocumentEditWithUndo(relPath, next, true, undoLabel, true); err != nil {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存日程变更失败：" + err.Error()})
			}
		}
		if a.vaultWatcher != nil {
			a.vaultWatcher.SyncSnapshot()
		}
		a.invalidateUI()
	}

	// Wave-1 Calendar 3-Zoom direct manipulation hooks (atomic single-source writes):
	a.shell.OnCalendarSetStartTime = func(relPath, dateYMD, startHHMM string) {
		normDate := asterdoc.NormalizeDateYMD(dateYMD)
		normTime := asterdoc.NormalizeStartTimeHHMM(startHHMM)
		editDocAtomic(relPath, "调整日程时间", func(src string) (string, error) {
			return asterdoc.PatchFrontmatterSchedule(src, asterdoc.ScheduleFrontmatterPatch{
				SetDate:      normDate != "",
				Date:         normDate,
				SetStartTime: true,
				StartTime:    normTime,
			}), nil
		})
	}
	a.shell.OnCalendarStepUpdateDuration = func(relPath, stepID string, durationMin int) {
		if strings.TrimSpace(stepID) == "" || durationMin <= 0 {
			return
		}
		durStr := asterdoc.FormatDurationCompact(time.Duration(durationMin) * time.Minute)
		editDocAtomic(relPath, "调整步骤时长", func(src string) (string, error) {
			return asterdoc.UpdateStepTagAttrsInSource(src, stepID, asterdoc.StepTagAttrPatch{
				SetDuration: true,
				Duration:    durStr,
			})
		})
	}
	a.shell.OnCalendarStepUpdateAt = func(relPath, stepID, atHHMM string) {
		if strings.TrimSpace(stepID) == "" {
			return
		}
		normTime := asterdoc.NormalizeStartTimeHHMM(atHHMM)
		editDocAtomic(relPath, "调整步骤时间", func(src string) (string, error) {
			return asterdoc.UpdateStepTagAttrsInSource(src, stepID, asterdoc.StepTagAttrPatch{
				SetAt: true,
				At:    normTime,
			})
		})
	}
	a.shell.OnCalendarStepToggleMode = func(relPath, stepID, nextMode string) {
		if strings.TrimSpace(stepID) == "" {
			return
		}
		mode := asterdoc.ActionHandsOn
		if strings.EqualFold(strings.TrimSpace(nextMode), string(asterdoc.ActionWait)) {
			mode = asterdoc.ActionWait
		}
		editDocAtomic(relPath, "切换步骤模式", func(src string) (string, error) {
			return asterdoc.UpdateStepTagAttrsInSource(src, stepID, asterdoc.StepTagAttrPatch{
				SetMode: true,
				Mode:    mode,
			})
		})
	}
	a.shell.OnCalendarOpenStep = func(relPath, stepID string) {
		a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
			FilePath: relPath,
			StepID:   stepID,
			Mode:     shell.OpenModeDefault,
		})
	}
	a.shell.SetCalendarExtraCallbacks(shell.CalendarExtraCallbacks{
		OnAppendStep: func(relPath, title, dateYMD, atHHMM string, durationMin int, mode string) error {
			return a.appendScheduledStepToExperiment(relPath, title, dateYMD, atHHMM, durationMin, mode)
		},
		OnCreateNamedForSlot: func(folderRel, title, dateYMD, startHHMM string) string {
			return a.createNamedExperimentAt(folderRel, title, dateYMD, startHHMM)
		},
		ListFolders: func() []string {
			return a.listVaultFoldersForCalendar()
		},
	})

	// Wave-2 Scientific Notebook File Tree, Preview, Tab & AsterNous hooks:
	a.shell.OnTogglePinFile = func(relPath string) {
		if a.vault == nil {
			return
		}
		pinned, err := a.vault.TogglePinnedNote(relPath)
		if err != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "更新置顶失败：" + err.Error()})
			return
		}
		a.shell.PinnedNotes = append([]string(nil), a.vault.Config.PinnedNotes...)
		msg := "已取消置顶"
		if pinned {
			msg = "已置顶到实验库顶部"
		}
		a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: msg})
		a.invalidateUI()
	}
	a.shell.OnRefreshVault = func() {
		a.syncVaultDiskChangesNow()
		a.refreshVaultTreeAndCalendar()
		if a.labGallery != nil {
			a.labGallery.dirty = true
		}
		a.invalidateUI()
	}
	a.shell.OnCloseOtherTabs = func(_, _ string) {
		a.flushPendingProseSync(false)
		a.pruneClosedTabViews()
		a.saveVaultWorkspace()
	}
	a.shell.OnSendFileToNous = func(relPath string) {
		if a.shell != nil {
			a.shell.SendFileToNous(relPath)
		}
	}
	a.shell.OnOpenSystemFile = func(relPath string) {
		if a.vault == nil || strings.TrimSpace(relPath) == "" {
			return
		}
		abs := a.vault.AbsPath(relPath)
		go mygo.Shell.OpenPath(abs)
	}
	a.shell.OnOpenImageFile = func(relPath string) {
		if err := a.handleOpenMediaArtifact(relPath); err != nil && a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
			a.invalidateUI()
		}
	}
	a.shell.OnBacklinksForFile = func(relPath string) []vault.LinkRef {
		if a.vaultIndex == nil {
			return nil
		}
		return a.vaultIndex.BacklinksFor(relPath)
	}
}

func (a *app) wireObsidianTemplateAndCreationCallbacks() {
	if a == nil || a.shell == nil {
		return
	}
	defaultFolder := func() string {
		if a.vault == nil {
			return ""
		}
		switch a.vault.Config.DefaultProjectDir {
		case "/", "":
			return ""
		default:
			return a.vault.Config.DefaultProjectDir
		}
	}
	a.shell.OnCreate = func() {
		a.createBlankExperimentAt(defaultFolder(), "", "")
	}
	a.shell.OnCreateForDate = func(dateYMD string) {
		a.createBlankExperimentAt("", dateYMD, "")
	}
	a.shell.OnCreateForDateTime = func(dateYMD, startTimeHHMM string) {
		a.createBlankExperimentAt("", dateYMD, startTimeHHMM)
	}
	a.shell.OnVaultCreateFile = func(folderRel, dateYMD string) {
		a.createBlankExperimentAt(folderRel, dateYMD, "")
	}
	a.shell.OnOpenTemplatePicker = func(dateYMD string) {
		if a.shell == nil {
			return
		}
		a.shell.PaletteOpen = true
		a.shell.PaletteMode = "templates"
		a.shell.PaletteQuery = ""
		a.shell.PaletteCursor = 0
		a.shell.Invalidate()
	}
	a.shell.OnSetTemplateFolder = func(folderRel string) {
		if a.vault == nil {
			return
		}
		if err := a.vault.SetTemplateFolder(folderRel); err != nil {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "设置模板文件夹失败：" + err.Error()})
			}
			return
		}
		if a.shell != nil {
			a.shell.TemplateFolder = a.vault.TemplateFolder()
			a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "模板文件夹已更新：" + a.vault.TemplateFolder()})
		}
		a.refreshVaultTreeAndCalendar()
		a.invalidateUI()
	}
	a.shell.OnInsertTemplate = func(templateRelPath string) {
		_ = a.insertTemplateIntoActiveDoc(templateRelPath)
	}
	a.shell.OnSeedDefaultTemplates = func() {
		_, _ = a.seedDefaultTemplatesIntoFolder()
	}
	a.shell.OnOpenVivariumCage = func(cageID string) {
		if a.tools == nil {
			a.tools = a.newToolsWorkspace()
		}
		a.tools.Active = tools.ToolPantry
		a.tools.OpenVivariumCageByID(cageID)
		if a.shell != nil {
			a.shell.OpenPantryTab()
			a.shell.ActiveWorkbenchSubTarget = tools.SubTargetVivarium
			a.shell.SyncNousContext()
		}
		a.invalidateUI()
	}
}

func (a *app) wireHomeAndWorkbenchCallbacks() {
	if a.shell == nil {
		return
	}
	a.shell.IsDocumentSealed = a.isDocumentSealed
	a.wireObsidianTemplateAndCreationCallbacks()
	a.wireScientificNotebookV2Callbacks()
	a.shell.HomeAgendaForDate = func(targetDate, now time.Time) vault.DayAgendaProjection {
		if a.vaultIndex == nil {
			return vault.DayAgendaProjection{}
		}
		return a.vaultIndex.AgendaForDate(targetDate, now)
	}
	a.shell.OnOpenHomePin = func(pin shell.HomePinItem) {
		a.openHomePin(pin)
	}
	a.shell.OnRemoveHomePin = func(pinID string) {
		if a.vault == nil {
			return
		}
		if err := a.vault.RemoveHomePin(pinID); err != nil {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "移除固定入口失败：" + err.Error()})
			}
			return
		}
		a.syncHomePinsToShell()
	}
	a.shell.OnPinToHome = func(kind, target, subTarget, label string) {
		if a.vault == nil {
			return
		}
		if _, err := a.vault.AddHomePin(vault.HomePin{
			Kind:      kind,
			Target:    target,
			SubTarget: subTarget,
		}); err != nil {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "固定到主页失败：" + err.Error()})
			}
			return
		}
		a.syncHomePinsToShell()
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已固定到主页：" + firstNonEmpty(label, target)})
		}
	}
	a.shell.OnCreateBlank = func() {
		folder := ""
		if a.vault != nil {
			switch a.vault.Config.DefaultProjectDir {
			case "/", "":
				folder = ""
			default:
				folder = a.vault.Config.DefaultProjectDir
			}
		}
		a.createBlankExperimentAt(folder, "", "")
	}
	a.shell.OnOpenWorkbench = func(toolID, subTarget string) {
		a.openWorkbench(toolID, subTarget)
	}
	a.shell.SetNousWorkspaceURIHandler(a.handleWorkspaceURI)
	a.shell.SetNousOpenMediaArtifactHandler(a.handleOpenMediaArtifact)
	a.shell.SetNousWorkspaceMutatedHandler(func(scheme, _ string) {
		a.notifyDomainMutated(scheme)
	})
	a.shell.SetNousZoomSVGHandler(a.handleNousZoomSVG)
	a.shell.SetNousWorkspaceBridge(a.nousWorkspaceBridge())
	a.shell.OnActivateTab = func(tab shell.WorkspaceTab) {
		if a.prevActiveTabKind == shell.TabFile && a.prevActiveFilePath != "" &&
			(tab.Kind != shell.TabFile || normalizeVaultRelPath(tab.FilePath) != normalizeVaultRelPath(a.prevActiveFilePath)) {
			a.flushLiveEditorsUnder(a.prevActiveFilePath)
		}
		a.pruneClosedTabViews()
		if a.tools != nil && a.writebackBoundFromTab && a.tools.HasExplicitWritebackTarget() &&
			!a.isFileOpenInAnyPane(a.tools.WritebackTarget.DocumentPath) {
			a.tools.ClearWritebackTarget()
			a.writebackBoundFromTab = false
		}
		if tab.Kind == shell.TabWorkbench || tab.Kind == shell.TabPantry {
			if a.tools == nil {
				a.tools = a.newToolsWorkspace()
			}
			a.lastWorkbenchSourceKind = a.prevActiveTabKind
			a.lastWorkbenchSourceFile = a.prevActiveFilePath
			if a.prevActiveTabKind == shell.TabHome || a.prevActiveTabKind == shell.TabCalendar {
				if a.tools.PendingWriteback == nil {
					a.tools.ClearWritebackTarget()
					a.writebackBoundFromTab = false
				}
			} else if a.prevActiveTabKind == shell.TabFile && a.prevActiveFilePath != "" &&
				a.isFileOpenInAnyPane(a.prevActiveFilePath) &&
				!a.tools.HasExplicitWritebackTarget() {
				a.bindWritebackTargetFromDoc(a.prevActiveFilePath, "")
			}
		}
		if tab.Kind == shell.TabFile && tab.FilePath != "" {
			if step := a.selectedStepForDoc(tab.FilePath); step != "" {
				a.designSelected = step
			} else if a.designSelected != "" && a.docStore != nil {
				if ld, err := a.docStore.Open(tab.FilePath); err == nil && ld != nil {
					if d, pErr := asterdoc.Parse(ld.Source); pErr == nil && !docHasStep(d, a.designSelected) {
						a.designSelected = ""
					}
				}
			}
		}
		a.prevActiveTabKind = tab.Kind
		if tab.Kind == shell.TabFile {
			a.prevActiveFilePath = tab.FilePath
		} else if tab.Kind == shell.TabHome || tab.Kind == shell.TabCalendar {
			a.prevActiveFilePath = ""
		}
		a.saveVaultWorkspace()
	}
}

func (a *app) renderStandalonePantry() {
	if a.tools == nil {
		a.tools = a.newToolsWorkspace()
	}
	if a.shell != nil && a.shell.IsMobileLayout() && a.tools.Active == tools.ToolPantry {
		tools.ViewPantry(a.tools)
		return
	}
	tools.View(a.tools)
}

func (a *app) pinResolveOptions() *vault.PinResolveOptions {
	if a.tools == nil {
		return nil
	}
	return &vault.PinResolveOptions{
		BoxNameLookup: func(boxID string) (string, bool) {
			a.tools.EnsurePantryBoxesLoaded()
			if bx, ok := a.tools.FindPantryBox(boxID); ok {
				name := strings.TrimSpace(bx.Name)
				if name == "" {
					name = bx.ID
				}
				return name, true
			}
			return "", false
		},
	}
}

func mapResolvedPinToShell(rp vault.ResolvedHomePin) shell.HomePinItem {
	status := ""
	switch rp.Status {
	case vault.PinStatusTrashed:
		status = "trashed"
	case vault.PinStatusMissing, vault.PinStatusDegraded:
		status = "missing"
	}
	return shell.HomePinItem{
		ID:        rp.Pin.ID,
		Kind:      rp.Pin.Kind,
		Target:    rp.Pin.Target,
		SubTarget: rp.Pin.SubTarget,
		Label:     rp.DisplayLabel,
		Status:    status,
	}
}

func (a *app) syncHomePinsToShell() {
	if a.shell == nil || a.vault == nil {
		return
	}
	resolved, err := a.vault.ResolveHomePins(a.pinResolveOptions())
	if err != nil {
		return
	}
	items := make([]shell.HomePinItem, 0, len(resolved))
	for _, rp := range resolved {
		items = append(items, mapResolvedPinToShell(rp))
	}
	a.shell.HomePins = items
}

func (a *app) syncPrevActiveTabFromShell() {
	if a.shell == nil {
		return
	}
	if tab := a.shell.ActiveTab(); tab != nil {
		a.prevActiveTabKind = tab.Kind
		if tab.Kind == shell.TabFile {
			a.prevActiveFilePath = tab.FilePath
		} else {
			a.prevActiveFilePath = ""
		}
	}
}

func (a *app) isFileOpenInAnyPane(relPath string) bool {
	if a.shell == nil || strings.TrimSpace(relPath) == "" {
		return false
	}
	var walk func(n *shell.PaneNode) bool
	walk = func(n *shell.PaneNode) bool {
		if n == nil {
			return false
		}
		for _, t := range n.Tabs {
			if t.Kind == shell.TabFile && t.FilePath == relPath {
				return true
			}
		}
		return walk(n.First) || walk(n.Second)
	}
	return walk(a.shell.RootPane)
}

func (a *app) isFileOpenInLabMode(relPath string) bool {
	if a.shell == nil || strings.TrimSpace(relPath) == "" {
		return false
	}
	var walk func(n *shell.PaneNode) bool
	walk = func(n *shell.PaneNode) bool {
		if n == nil {
			return false
		}
		for _, t := range n.Tabs {
			if t.Kind == shell.TabFile && t.FilePath == relPath && t.Mode == shell.ModeLab {
				return true
			}
		}
		return walk(n.First) || walk(n.Second)
	}
	return walk(a.shell.RootPane)
}

func (a *app) createBlankExperiment(folderRel string) {
	a.createBlankExperimentAt(folderRel, "", "")
}

func (a *app) appendScheduledStepToExperiment(relPath, title, dateYMD, atHHMM string, durationMin int, mode string) error {
	if a.vault == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return errors.New("未选择目标实验")
	}
	if a.isDocumentSealed(relPath) {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "当前实验记录已电子签章锁定，只读状态下不可追加步骤"})
		}
		a.invalidateUI()
		return errors.New("已电子签章封存，只读不可追加步骤")
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil || ld == nil {
		return errors.New("打开目标实验失败")
	}
	fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	attrs := asterdoc.StepTagAttrs{}
	baseYMD := asterdoc.NormalizeDateYMD(fm.ScheduledDate)
	normTarget := asterdoc.NormalizeDateYMD(dateYMD)
	if baseYMD != "" && normTarget != "" {
		if tBase, e1 := time.ParseInLocation("2006-01-02", baseYMD, time.Local); e1 == nil {
			if tTarget, e2 := time.ParseInLocation("2006-01-02", normTarget, time.Local); e2 == nil {
				diff := int(math.Round(tTarget.Sub(tBase).Hours() / 24.0))
				if diff >= 0 {
					attrs.Day = &diff
				} else {
					attrs.Date = normTarget
				}
			}
		}
	} else if normTarget != "" {
		attrs.Date = normTarget
	}
	if normT := asterdoc.NormalizeStartTimeHHMM(atHHMM); normT != "" {
		attrs.At = normT
	}
	if durationMin > 0 {
		attrs.Duration = asterdoc.FormatDurationCompact(time.Duration(durationMin) * time.Minute)
	}
	if strings.EqualFold(strings.TrimSpace(mode), string(asterdoc.ActionWait)) {
		attrs.Mode = asterdoc.ActionWait
	} else {
		attrs.Mode = asterdoc.ActionHandsOn
	}
	stepTitle := strings.TrimSpace(title)
	if stepTitle == "" {
		stepTitle = "实验步骤"
	}
	next, aErr := asterdoc.AppendStepBlockInSource(ld.Source, stepTitle, "", attrs)
	if aErr != nil {
		return aErr
	}
	if err := a.commitDocumentEditWithUndo(relPath, next, true, "追加实验步骤", true); err != nil {
		return err
	}
	if a.vaultWatcher != nil {
		a.vaultWatcher.SyncSnapshot()
	}
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已追加步骤「%s」· %s", stepTitle, attrs.At)})
	}
	a.invalidateUI()
	return nil
}

func (a *app) createNamedExperimentAt(folderRel, title, dateYMD, startTimeHHMM string) string {
	if a.vault == nil {
		return ""
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "请填写实验标题后再创建"})
		}
		return ""
	}
	folder, err := vault.NormalizeFolderPath(folderRel)
	if err != nil {
		folder = ""
	}
	dirAbs := a.vault.AbsPath(folder)
	if err := os.MkdirAll(dirAbs, 0o755); err != nil {
		msg := fmt.Sprintf("新建实验失败：%v", err)
		a.syncErr = msg
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
		}
		a.invalidateUI()
		return ""
	}
	baseStem := vault.SanitizeFileName(cleanTitle)
	if baseStem == "" {
		baseStem = "实验记录"
	}
	cand := filepath.Join(dirAbs, baseStem+".md")
	if _, stErr := os.Stat(cand); stErr == nil {
		for n := 2; ; n++ {
			c := filepath.Join(dirAbs, fmt.Sprintf("%s %d.md", baseStem, n))
			if _, sErr := os.Stat(c); os.IsNotExist(sErr) {
				cand = c
				break
			}
		}
	}
	rel := a.vault.RelPath(cand)
	nowRFC := time.Now().Format(time.RFC3339)
	src := fmt.Sprintf("---\nid: %s\ntitle: %s\ncreated_at: %s\nstage: planned\n---\n\n",
		vault.NewExperimentDocID(), cleanTitle, nowRFC)
	if normDate := asterdoc.NormalizeDateYMD(dateYMD); normDate != "" {
		src = asterdoc.SetFrontmatterMetadata(src, cleanTitle, normDate, "planned")
	}
	if normTime := asterdoc.NormalizeStartTimeHHMM(startTimeHHMM); normTime != "" {
		src = asterdoc.SetFrontmatterStartTime(src, normTime)
	}
	if err := asterdoc.WriteFileAtomic(cand, []byte(src)); err != nil {
		msg := fmt.Sprintf("新建实验失败：%v", err)
		a.syncErr = msg
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
		}
		a.invalidateUI()
		return ""
	}
	a.newExpOpen = false
	if a.vault.Events != nil {
		a.vault.Events.Emit(vault.VaultEvent{Kind: vault.EventCreate, RelPath: rel})
	}
	if a.shell != nil && folder != "" {
		a.shell.SelectAndExpandFolder(folder)
	}
	a.refreshVaultTreeAndCalendar()
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
		FilePath: rel,
		Title:    cleanTitle,
		Mode:     shell.OpenModeEdit,
	})
	if a.shell != nil {
		a.shell.SelectedTreePath = rel
	}
	a.invalidateUI()
	return rel
}

func (a *app) listVaultFoldersForCalendar() []string {
	folders := []string{""}
	if a.shell == nil || a.shell.VaultTree == nil {
		return folders
	}
	var walk func(n *vault.TreeNode)
	walk = func(n *vault.TreeNode) {
		if n == nil {
			return
		}
		if n.IsDir && n.RelPath != "" && !strings.HasPrefix(n.Name, ".") {
			folders = append(folders, filepath.ToSlash(n.RelPath))
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(a.shell.VaultTree)
	return folders
}

func (a *app) createBlankExperimentAt(folderRel, dateYMD, startTimeHHMM string) string {
	if a.vault == nil {
		return ""
	}
	folder, err := vault.NormalizeFolderPath(folderRel)
	if err != nil {
		folder = ""
	}
	dirAbs := a.vault.AbsPath(folder)
	if err := os.MkdirAll(dirAbs, 0o755); err != nil {
		msg := fmt.Sprintf("新建空白实验失败：%v", err)
		a.syncErr = msg
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
		}
		a.invalidateUI()
		return ""
	}
	baseStem := "未命名实验"
	cand := filepath.Join(dirAbs, baseStem+".md")
	if _, stErr := os.Stat(cand); stErr == nil {
		for n := 2; ; n++ {
			c := filepath.Join(dirAbs, fmt.Sprintf("%s %d.md", baseStem, n))
			if _, sErr := os.Stat(c); os.IsNotExist(sErr) {
				cand = c
				break
			}
		}
	}
	rel := a.vault.RelPath(cand)
	title := strings.TrimSuffix(filepath.Base(cand), ".md")
	nowRFC := time.Now().Format(time.RFC3339)
	src := fmt.Sprintf("---\nid: %s\ntitle: %s\ncreated_at: %s\nstage: planned\n---\n\n",
		vault.NewExperimentDocID(), title, nowRFC)
	if normDate := asterdoc.NormalizeDateYMD(dateYMD); normDate != "" {
		src = asterdoc.SetFrontmatterMetadata(src, title, normDate, "planned")
	}
	if normTime := asterdoc.NormalizeStartTimeHHMM(startTimeHHMM); normTime != "" {
		src = asterdoc.SetFrontmatterStartTime(src, normTime)
	}
	if err := asterdoc.WriteFileAtomic(cand, []byte(src)); err != nil {
		msg := fmt.Sprintf("新建空白实验失败：%v", err)
		a.syncErr = msg
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
		}
		a.invalidateUI()
		return ""
	}
	a.newExpOpen = false
	if a.vault.Events != nil {
		a.vault.Events.Emit(vault.VaultEvent{Kind: vault.EventCreate, RelPath: rel})
	}
	if a.shell != nil && folder != "" {
		a.shell.SelectAndExpandFolder(folder)
	}
	a.refreshVaultTreeAndCalendar()
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
		FilePath: rel,
		Title:    title,
		Mode:     shell.OpenModeEdit,
	})
	a.setPendingFocusTitle(rel)
	if a.shell != nil {
		a.shell.SelectedTreePath = rel
	}
	a.invalidateUI()
	return rel
}

func (a *app) seedDefaultTemplatesIntoFolder() (int, error) {
	if a.vault == nil {
		return 0, errors.New("本地实验库尚未初始化")
	}
	dir := a.vault.TemplatesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "创建模板文件夹失败：" + err.Error()})
		}
		return 0, err
	}
	seeds := classicWetLabTemplateSeeds()
	keys := make([]string, 0, len(seeds))
	for k := range seeds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	added := 0
	for _, name := range keys {
		content := seeds[name]
		fname := vault.SanitizeFileName(name)
		if !vault.IsNoteFileName(fname) {
			fname += ".md"
		}
		target := filepath.Join(dir, fname)
		if _, err := os.Stat(target); err == nil {
			continue
		}
		stem := strings.TrimSuffix(fname, filepath.Ext(fname))
		clean, err := asterdoc.ClearExecutionDataForTemplate(content, stem)
		if err != nil {
			clean = content
		}
		clean = stripTemplateFrontmatterUnsafeKeys(clean)
		if err := asterdoc.WriteFileAtomic(target, []byte(clean)); err != nil {
			return added, err
		}
		added++
	}
	a.refreshVaultTreeAndCalendar()
	if a.shell != nil {
		msg := "常用实验模板已就绪"
		if added > 0 {
			msg = fmt.Sprintf("已导入 %d 个常用实验模板", added)
		}
		a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: msg})
	}
	a.invalidateUI()
	return added, nil
}

func stripTemplateFrontmatterUnsafeKeys(src string) string {
	norm := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return norm
	}
	endIdx := strings.Index(norm[4:], "\n---")
	if endIdx < 0 {
		return norm
	}
	fmBody := norm[4 : 4+endIdx]
	rest := norm[4+endIdx:]
	lines := strings.Split(fmBody, "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		trim := strings.TrimSpace(ln)
		isTopKey := !strings.HasPrefix(ln, " ") && !strings.HasPrefix(ln, "\t")
		if isTopKey && (strings.HasPrefix(trim, "id:") ||
			strings.HasPrefix(trim, "plan_snapshot:") ||
			strings.HasPrefix(trim, "run_id:") ||
			strings.HasPrefix(trim, "sealed:") ||
			strings.HasPrefix(trim, "date:") ||
			strings.HasPrefix(trim, "scheduled_date:") ||
			strings.HasPrefix(trim, "start_time:")) {
			continue
		}
		kept = append(kept, ln)
	}
	return "---\n" + strings.Join(kept, "\n") + rest
}

func setOrEnsureFrontmatterID(src, docID string) string {
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return src
	}
	norm := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "---\nid: " + docID + "\n---\n\n" + norm
	}
	endIdx := strings.Index(norm[4:], "\n---")
	if endIdx < 0 {
		return "---\nid: " + docID + "\n---\n\n" + norm
	}
	fmBody := norm[4 : 4+endIdx]
	rest := norm[4+endIdx:]
	lines := strings.Split(fmBody, "\n")
	for i, ln := range lines {
		trim := strings.TrimSpace(ln)
		if !strings.HasPrefix(ln, " ") && !strings.HasPrefix(ln, "\t") && strings.HasPrefix(trim, "id:") {
			lines[i] = "id: " + docID
			return "---\n" + strings.Join(lines, "\n") + rest
		}
	}
	lines = append([]string{"id: " + docID}, lines...)
	return "---\n" + strings.Join(lines, "\n") + rest
}

func isDefaultBlankTitle(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" || t == "未命名实验" || t == "空白实验" {
		return true
	}
	if strings.HasPrefix(t, "未命名实验 ") {
		rest := strings.TrimSpace(strings.TrimPrefix(t, "未命名实验 "))
		for _, r := range rest {
			if r < '0' || r > '9' {
				return false
			}
		}
		return rest != ""
	}
	return false
}

func isEffectivelyBlankDoc(src string) bool {
	_, bodyStart, hasFM := asterdoc.ScanFrontmatter(src)
	body := src
	if hasFM && bodyStart >= 0 && bodyStart <= len(src) {
		body = src[bodyStart:]
	}
	if strings.TrimSpace(body) != "" {
		return false
	}
	if parsed, err := asterdoc.Parse(src); err == nil && parsed != nil && len(parsed.Modules) > 0 {
		return false
	}
	return true
}

func substituteTemplatePlaceholders(src, dateYMD, timeHHMM, title string) string {
	r := strings.NewReplacer(
		"{{date}}", dateYMD,
		"{{time}}", timeHHMM,
		"{{title}}", title,
	)
	return r.Replace(src)
}

func (a *app) insertTemplateIntoActiveDoc(templateRelPath string) error {
	if a.vault == nil || a.docStore == nil {
		return errors.New("本地实验库尚未初始化")
	}
	tplRel := filepath.ToSlash(strings.TrimSpace(templateRelPath))
	if tplRel == "" {
		return errors.New("未选择模板文件")
	}
	tplBytes, err := os.ReadFile(a.vault.AbsPath(tplRel))
	if err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "读取模板失败：" + err.Error()})
		}
		return err
	}
	rawTpl := string(tplBytes)
	tplStem := strings.TrimSuffix(filepath.Base(tplRel), filepath.Ext(tplRel))
	tplName := tplStem
	if tfm, _, ok := asterdoc.ScanFrontmatter(rawTpl); ok && strings.TrimSpace(tfm.Title) != "" {
		tplName = strings.TrimSpace(tfm.Title)
	}

	// Clear execution data, strip source id / run state, and remap internal module IDs.
	cleanTpl, cErr := asterdoc.ClearExecutionDataForTemplate(rawTpl, tplName)
	if cErr != nil || strings.TrimSpace(cleanTpl) == "" {
		cleanTpl = rawTpl
	}
	cleanTpl = stripTemplateFrontmatterUnsafeKeys(cleanTpl)
	if inst, iErr := asterdoc.InstantiateTemplate(cleanTpl, nil); iErr == nil && strings.TrimSpace(inst) != "" {
		cleanTpl = stripTemplateFrontmatterUnsafeKeys(inst)
	}

	// Ensure there is an open note document tab (.md); auto-create a blank .md one if none is open.
	rel := a.activeDocRelPath()
	if rel == "" || !vault.IsNoteFileName(rel) {
		folder := ""
		if a.vault.Config.DefaultProjectDir != "" && a.vault.Config.DefaultProjectDir != "/" {
			folder = a.vault.Config.DefaultProjectDir
		}
		rel = a.createBlankExperimentAt(folder, "", "")
		if rel == "" {
			return errors.New("无法创建目标空白实验")
		}
	}

	ld, err := a.docStore.Open(rel)
	if err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "打开当前实验失败：" + err.Error()})
		}
		return err
	}

	now := time.Now()
	todayYMD := now.Format("2006-01-02")
	nowHHMM := now.Format("15:04")

	curFM, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	curTitle := strings.TrimSpace(curFM.Title)
	resolvedTitle := tplName
	if !isDefaultBlankTitle(curTitle) {
		resolvedTitle = curTitle
	}
	curDocID := strings.TrimSpace(curFM.ID)
	if curDocID == "" {
		curDocID = vault.NewExperimentDocID()
	}

	var next string
	if isEffectivelyBlankDoc(ld.Source) {
		rendered := substituteTemplatePlaceholders(cleanTpl, todayYMD, nowHHMM, resolvedTitle)
		targetDate := strings.TrimSpace(curFM.ScheduledDate)
		if targetDate == "" {
			targetDate = todayYMD
		}
		targetStage := strings.TrimSpace(curFM.Stage)
		if targetStage == "" {
			targetStage = "planned"
		}
		rendered = asterdoc.SetFrontmatterMetadata(rendered, resolvedTitle, targetDate, targetStage)
		if normTime := asterdoc.NormalizeStartTimeHHMM(curFM.StartTime); normTime != "" {
			rendered = asterdoc.SetFrontmatterStartTime(rendered, normTime)
		}
		rendered = setOrEnsureFrontmatterID(rendered, curDocID)
		next = rendered
	} else {
		_, bodyStart, hasFM := asterdoc.ScanFrontmatter(cleanTpl)
		body := cleanTpl
		if hasFM && bodyStart >= 0 && bodyStart <= len(cleanTpl) {
			body = cleanTpl[bodyStart:]
		}
		body = strings.TrimSpace(substituteTemplatePlaceholders(body, todayYMD, nowHHMM, resolvedTitle))
		if body == "" {
			return nil
		}
		base := strings.TrimRight(ld.Source, "\r\n")
		next = base + "\n\n" + body + "\n"
	}

	if err := a.commitDocumentEdit(rel, next, true); err != nil {
		return err
	}
	a.resetLiveDraftCachesForFile(rel)
	for key, v := range a.liveViews {
		if strings.HasSuffix(key, "|"+rel) && v != nil {
			if updated, oErr := a.docStore.Open(rel); oErr == nil && updated != nil {
				v.Doc = updated.Parsed
				v.SyncDocEngineSource(updated.Source)
				v.Invalidate()
			}
		}
	}
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已插入模板：" + tplName})
		a.shell.Invalidate()
	}
	return nil
}

func (a *app) openHomePin(pin shell.HomePinItem) {
	if a.shell == nil {
		return
	}
	switch pin.Kind {
	case vault.PinKindFile:
		if pin.Status == "trashed" || pin.Status == "missing" {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "该实验当前不可用（已移入回收站或不存在）"})
			return
		}
		if pin.Target != "" {
			a.openVaultFileInActivePane(pin.Target, pin.Label)
		}
	case vault.PinKindFolder:
		if pin.Status == "trashed" || pin.Status == "missing" {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "该文件夹当前不可用（已移入回收站或不存在）"})
			return
		}
		if pin.Target != "" {
			a.shell.SelectAndExpandFolder(pin.Target)
		}
	case vault.PinKindBox:
		boxID := strings.TrimSpace(pin.SubTarget)
		if boxID == "" {
			boxID = strings.TrimSpace(pin.Target)
		}
		boxID = strings.TrimPrefix(boxID, "box:")
		if boxID != "" {
			a.shell.OpenWorkbench(string(tools.ToolPantry), "box:"+boxID)
		} else {
			a.shell.OpenWorkbench(string(tools.ToolPantry), tools.SubTargetBoxes)
		}
	case vault.PinKindTool:
		a.shell.OpenWorkbench(pin.Target, pin.SubTarget)
	case vault.PinKindURI:
		if strings.TrimSpace(pin.Target) != "" {
			if err := a.handleWorkspaceURI(pin.Target); err != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
			}
		}
	}
}

func (a *app) setDocSelectedStep(relPath, stepID string) {
	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return
	}
	if a.docSelectedStep == nil {
		a.docSelectedStep = map[string]string{}
	}
	a.docSelectedStep[relPath] = strings.TrimSpace(stepID)
}

func (a *app) selectedStepForDoc(relPath string) string {
	if a.docSelectedStep == nil {
		return ""
	}
	return strings.TrimSpace(a.docSelectedStep[strings.TrimSpace(relPath)])
}

func (a *app) clearDocSelectedSteps() {
	a.docSelectedStep = nil
}

func (a *app) openLatestDoc(docPath string) (*vault.LiveDocument, error) {
	if a.vault == nil || a.docStore == nil {
		return nil, fmt.Errorf("实验库尚未就绪")
	}
	docPath = strings.TrimSpace(docPath)
	if docPath == "" {
		return nil, fmt.Errorf("请先选择目标实验文档")
	}
	absPath := a.vault.AbsPath(docPath)
	if _, err := os.Stat(absPath); err != nil {
		return nil, fmt.Errorf("目标实验不存在或不可读：%w", err)
	}
	ld, err := a.docStore.Open(docPath)
	if err != nil {
		return nil, fmt.Errorf("无法打开目标实验：%w", err)
	}
	_, _ = ld.ReloadIfExternalChanged()
	if !ld.Dirty {
		if diskBytes, rErr := os.ReadFile(absPath); rErr == nil {
			if astercmd.DocumentHash(string(diskBytes)) != astercmd.DocumentHash(ld.Source) {
				a.docStore.Evict(docPath)
				if reloaded, oErr := a.docStore.Open(docPath); oErr == nil && reloaded != nil {
					ld = reloaded
				}
			}
		}
	}
	return ld, nil
}

func (a *app) lookupWritebackDocHash(docPath string) string {
	ld, err := a.openLatestDoc(docPath)
	if err != nil || ld == nil {
		return ""
	}
	return astercmd.DocumentHash(ld.Source)
}

func (a *app) bindWritebackTargetFromDoc(relPath, explicitStepID string) {
	if a.tools == nil {
		return
	}
	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return
	}
	stepID := strings.TrimSpace(explicitStepID)
	if stepID == "" {
		stepID = a.selectedStepForDoc(relPath)
	}
	var expectedHash string
	var parsedDoc *asterdoc.Document
	if ld, err := a.openLatestDoc(relPath); err == nil && ld != nil {
		expectedHash = astercmd.DocumentHash(ld.Source)
		if d, pErr := asterdoc.Parse(ld.Source); pErr == nil {
			parsedDoc = d
		}
	}
	if parsedDoc != nil {
		if stepID == "" && a.designSelected != "" && docHasStep(parsedDoc, a.designSelected) && a.prevActiveFilePath == relPath {
			stepID = a.designSelected
		}
		if stepID != "" && !docHasStep(parsedDoc, stepID) {
			stepID = ""
		}
	}
	a.tools.SetWritebackTarget(tools.ToolWritebackTarget{
		DocumentPath:    relPath,
		StepID:          stepID,
		Mode:            tools.WritebackModeInsert,
		ExpectedDocHash: expectedHash,
	})
	a.writebackBoundFromTab = true
}

func (a *app) openWorkbench(toolID, subTarget string) {
	if a.tools == nil {
		a.tools = a.newToolsWorkspace()
	}
	switch a.lastWorkbenchSourceKind {
	case shell.TabHome, shell.TabCalendar:
		a.tools.ClearWritebackTarget()
		a.writebackBoundFromTab = false
	case shell.TabFile:
		if a.lastWorkbenchSourceFile != "" && a.isFileOpenInAnyPane(a.lastWorkbenchSourceFile) {
			if a.tools.PendingWriteback == nil {
				a.bindWritebackTargetFromDoc(a.lastWorkbenchSourceFile, "")
			}
		}
	}
	a.lastWorkbenchSourceKind = 0
	a.lastWorkbenchSourceFile = ""
	a.tools.OpenTarget(tools.Tool(toolID), subTarget)
	a.saveVaultWorkspace()
}

func (a *app) listWritebackTargets() []tools.WritebackDocOption {
	if a.vault == nil {
		return nil
	}
	var files []vault.FileEntry
	if a.shell != nil && len(a.shell.VaultFiles) > 0 {
		files = a.shell.VaultFiles
	} else {
		_, scanned, err := a.vault.ScanTree()
		if err != nil {
			return nil
		}
		files = scanned
	}
	out := make([]tools.WritebackDocOption, 0, len(files))
	for _, f := range files {
		if f.IsTemplate || f.IsAsset {
			continue
		}
		opt := tools.WritebackDocOption{
			RelPath: f.RelPath,
			Title:   firstNonEmpty(f.Title, f.Name, f.RelPath),
		}
		if a.docStore != nil {
			if ld, err := a.docStore.Open(f.RelPath); err == nil && ld != nil {
				opt.DocHash = astercmd.DocumentHash(ld.Source)
			}
		}
		if a.vaultIndex != nil {
			if idxDoc, ok := a.vaultIndex.DocByRelPath(f.RelPath); ok {
				if strings.TrimSpace(idxDoc.Title) != "" {
					opt.Title = idxDoc.Title
				}
				for _, ss := range idxDoc.StepSummaries {
					opt.Steps = append(opt.Steps, tools.WritebackStepOption{
						ID:    ss.StepID,
						Title: firstNonEmpty(ss.Title, ss.StepID),
					})
				}
			}
		} else if a.docStore != nil {
			if ld, err := a.docStore.Open(f.RelPath); err == nil && ld != nil && ld.Parsed != nil {
				for _, m := range ld.Parsed.Modules {
					if m.Kind == "step" {
						opt.Steps = append(opt.Steps, tools.WritebackStepOption{
							ID:    m.ID,
							Title: firstNonEmpty(moduleString(m.Data, "title"), m.ID),
						})
					}
				}
			}
		}
		out = append(out, opt)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RelPath < out[j].RelPath
	})
	return out
}

func extractSchemaInt(raw any) int {
	switch v := raw.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case uint64:
		return int(v)
	case float64:
		return int(v)
	case float32:
		return int(v)
	}
	return 0
}

func effectiveSchema(s int) int {
	if s <= 0 {
		return 1
	}
	return s
}

func normalizeDocHash(h string) string {
	s := strings.ToLower(strings.TrimSpace(h))
	return strings.TrimPrefix(s, "sha256:")
}

func findDocModuleAndIndex(doc *asterdoc.Document, modID string) (*asterdoc.Module, string, int) {
	if doc == nil || strings.TrimSpace(modID) == "" {
		return nil, "", -1
	}
	for i := range doc.Modules {
		m := &doc.Modules[i]
		if m.ID == modID {
			return m, "", -1
		}
		if m.Kind == "step" {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for bi, rb := range rawBlocks {
					if bm, ok := rb.(map[string]any); ok {
						if fmt.Sprint(bm["id"]) == modID {
							return &asterdoc.Module{
								ID:     modID,
								Kind:   fmt.Sprint(bm["kind"]),
								Schema: extractSchemaInt(bm["schema"]),
								Data:   bm,
							}, m.ID, bi
						}
					}
				}
			}
		}
	}
	return nil, "", -1
}

func findDocModuleWithStep(doc *asterdoc.Document, modID string) (*asterdoc.Module, string) {
	mod, owner, _ := findDocModuleAndIndex(doc, modID)
	return mod, owner
}

func docHasStep(doc *asterdoc.Document, stepID string) bool {
	if doc == nil || strings.TrimSpace(stepID) == "" {
		return false
	}
	for _, m := range doc.Modules {
		if m.Kind == "step" && m.ID == stepID {
			return true
		}
	}
	return false
}

func afterModuleFenceOffset(source string, mod *asterdoc.Module) int {
	if mod == nil {
		return -1
	}
	pos := mod.End
	if pos < 0 {
		pos = 0
	}
	if pos > len(source) {
		return len(source)
	}
	if nl := strings.IndexByte(source[pos:], '\n'); nl >= 0 {
		return pos + nl + 1
	}
	return len(source)
}

func resolveInsertPosition(doc *asterdoc.Document, stepID, anchorID string) (resolvedStepID string, insertIndex int, insertAtOffset int, err error) {
	resolvedStepID = stepID
	insertIndex = -1
	insertAtOffset = -1
	if stepID != "" && !docHasStep(doc, stepID) {
		return "", -1, -1, fmt.Errorf("目标文档中未找到步骤 %q", stepID)
	}
	if anchorID == "" {
		return resolvedStepID, -1, -1, nil
	}
	mod, ownerStep, blockIdx := findDocModuleAndIndex(doc, anchorID)
	if mod == nil {
		return "", -1, -1, fmt.Errorf("目标文档中未找到锚点模块 %q，已拒绝插入", anchorID)
	}
	if stepID != "" {
		if ownerStep == stepID && blockIdx >= 0 {
			return stepID, blockIdx + 1, -1, nil
		}
		if mod.ID == stepID && mod.Kind == "step" {
			return stepID, 0, -1, nil
		}
		return "", -1, -1, fmt.Errorf("锚点模块 %q 不属于目标步骤 %q（实际位于 %s）", anchorID, stepID, firstNonEmpty(ownerStep, "顶层文档"))
	}
	if ownerStep != "" && blockIdx >= 0 {
		return ownerStep, blockIdx + 1, -1, nil
	}
	return "", -1, afterModuleFenceOffset(doc.Source, mod), nil
}

func explicitGroupMap(doc *asterdoc.Document) map[string]asterdoc.GroupInfo {
	out := map[string]asterdoc.GroupInfo{}
	if doc == nil {
		return out
	}
	collect := func(kind, id string, data map[string]any) {
		switch kind {
		case "group":
			if id == "" {
				return
			}
			if _, exists := out[id]; !exists {
				out[id] = asterdoc.GroupInfo{
					ID:   id,
					Name: moduleString(data, "name"),
					Role: moduleString(data, "role"),
				}
			}
		case "group_table":
			rows, _ := data["rows"].([]any)
			for _, raw := range rows {
				rm, _ := raw.(map[string]any)
				gid := moduleString(rm, "id")
				if gid == "" {
					continue
				}
				if _, exists := out[gid]; !exists {
					out[gid] = asterdoc.GroupInfo{
						ID:   gid,
						Name: moduleString(rm, "name"),
						Role: moduleString(rm, "role"),
					}
				}
			}
		}
	}
	for _, m := range doc.Modules {
		collect(m.Kind, m.ID, m.Data)
		if m.Kind == "step" {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlocks {
					if bm, ok := rb.(map[string]any); ok {
						collect(moduleString(bm, "kind"), moduleString(bm, "id"), bm)
					}
				}
			}
		}
	}
	return out
}

func findSingleTargetPlateID(doc *asterdoc.Document, stepID string) (string, error) {
	if doc == nil {
		return "", fmt.Errorf("更新模式必须指定目标孔板模块 ID")
	}
	var plates []string
	for _, m := range doc.Modules {
		if stepID == "" && m.Plate != nil {
			plates = append(plates, m.ID)
		} else if m.Kind == "step" && (stepID == "" || m.ID == stepID) {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlocks {
					if bm, ok := rb.(map[string]any); ok && fmt.Sprint(bm["kind"]) == "plate" {
						plates = append(plates, fmt.Sprint(bm["id"]))
					}
				}
			}
		}
	}
	if len(plates) == 1 {
		return plates[0], nil
	}
	return "", fmt.Errorf("更新模式必须指定目标孔板模块 ID")
}

func (a *app) writebackToTarget(target tools.ToolWritebackTarget, preview tools.WritebackPreview) error {
	if a.vault == nil || a.docStore == nil {
		return fmt.Errorf("实验库尚未就绪")
	}
	docPath := strings.TrimSpace(target.DocumentPath)
	if docPath == "" {
		return fmt.Errorf("请先选择目标实验文档")
	}
	if err := a.guardEditableMarkdownNote(docPath, true); err != nil {
		return err
	}
	if a.writebackBoundFromTab && a.tools != nil && a.tools.WritebackTarget.DocumentPath == docPath && !a.isFileOpenInAnyPane(docPath) {
		return fmt.Errorf("目标实验文档标签页已关闭，请重新打开或在弹窗中重新选择目标文档")
	}
	ld, err := a.openLatestDoc(docPath)
	if err != nil {
		return err
	}
	dstDoc, err := asterdoc.Parse(ld.Source)
	if err != nil {
		return fmt.Errorf("目标实验语法解析失败：%w", err)
	}

	liveHash := astercmd.DocumentHash(ld.Source)
	if expHash := normalizeDocHash(target.ExpectedDocHash); expHash != "" && expHash != normalizeDocHash(liveHash) {
		return fmt.Errorf("目标实验文档已被并发修改（文档哈希已变化），请重新加载目标状态后重试")
	}

	stepID := strings.TrimSpace(target.StepID)
	anchorID := strings.TrimSpace(target.AnchorID)
	targetKind := strings.TrimSpace(target.TargetKind)
	mode := strings.ToLower(strings.TrimSpace(target.Mode))
	if mode == "" {
		mode = tools.WritebackModeInsert
	}

	cmdMode := astercmd.ModeEdit
	if a.isFileOpenInLabMode(docPath) {
		cmdMode = astercmd.ModeLab
	}
	platFmt, excPct := 96, 10
	if a.shell != nil {
		if a.shell.DefaultPlateFormat > 0 {
			platFmt = a.shell.DefaultPlateFormat
		}
		if a.shell.DefaultExcessPct > 0 {
			excPct = a.shell.DefaultExcessPct
		}
	}

	var groupOps []astercmd.Operation
	var payloadOps []astercmd.Operation

	switch preview.PayloadKind {
	case tools.WritebackPayloadBlock:
		if len(preview.Block) == 0 {
			return fmt.Errorf("回写模块内容为空")
		}
		kind, _ := preview.Block["kind"].(string)
		kind = strings.TrimSpace(kind)
		if kind == "" {
			return fmt.Errorf("回写模块缺少 kind 字段")
		}
		payloadSchema := extractSchemaInt(preview.Block["schema"])
		props := make(map[string]any, len(preview.Block))
		for k, v := range preview.Block {
			if k == "kind" || k == "schema" {
				continue
			}
			props[k] = v
		}
		if mode == tools.WritebackModeUpdate {
			if anchorID == "" {
				return fmt.Errorf("更新模式必须指定目标模块 ID")
			}
			mod, ownerStep, _ := findDocModuleAndIndex(dstDoc, anchorID)
			if mod == nil {
				return fmt.Errorf("目标文档中未找到模块 %q", anchorID)
			}
			if stepID != "" && ownerStep != stepID {
				return fmt.Errorf("目标模块 %q 属于步骤 %q（而非 %q），已拒绝更新", anchorID, firstNonEmpty(ownerStep, "顶层文档"), stepID)
			}
			if stepID == "" {
				stepID = ownerStep
			}
			if targetKind != "" && targetKind != mod.Kind {
				return fmt.Errorf("目标模块 %q 类型不匹配（预期 %s，实际 %s），已拒绝更新", anchorID, targetKind, mod.Kind)
			}
			if mod.Kind != kind {
				return fmt.Errorf("目标模块 %q 类型为 %s，与待写入模块 %s 不一致，已拒绝更新", anchorID, mod.Kind, kind)
			}
			modSchema := effectiveSchema(mod.Schema)
			if target.TargetSchema > 0 && modSchema != target.TargetSchema {
				return fmt.Errorf("目标模块 %q schema 版本不匹配（预期 v%d，实际 v%d），已拒绝更新", anchorID, target.TargetSchema, modSchema)
			}
			if payloadSchema > 0 && modSchema != payloadSchema {
				return fmt.Errorf("目标模块 %q schema 版本为 v%d，与待写入模块 v%d 不一致，已拒绝更新", anchorID, modSchema, payloadSchema)
			}
			delete(props, "id")
			payloadOps = append(payloadOps, astercmd.Operation{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": anchorID,
					"step_id":   stepID,
					"props":     props,
				},
			})
		} else {
			resolvedStep, insertIdx, insertOff, rErr := resolveInsertPosition(dstDoc, stepID, anchorID)
			if rErr != nil {
				return rErr
			}
			if rawID, ok := props["id"].(string); ok && strings.TrimSpace(rawID) != "" {
				if mod, _ := findDocModuleWithStep(dstDoc, rawID); mod != nil {
					delete(props, "id")
				}
			}
			args := map[string]any{
				"kind":  kind,
				"props": props,
			}
			if resolvedStep != "" {
				args["step_id"] = resolvedStep
				if insertIdx >= 0 {
					args["index"] = insertIdx
				}
			} else if insertOff >= 0 {
				args["at_offset"] = insertOff
			}
			if title, _ := preview.Block["title"].(string); strings.TrimSpace(title) != "" {
				args["title"] = strings.TrimSpace(title)
			}
			payloadOps = append(payloadOps, astercmd.Operation{
				CommandID: "block.insert",
				Args:      args,
			})
		}

	case tools.WritebackPayloadPlate:
		srcDoc, pErr := asterdoc.Parse(preview.PlateSource)
		if pErr != nil {
			return fmt.Errorf("孔板数据解析失败：%w", pErr)
		}
		var srcPlate *asterdoc.Plate
		for i := range srcDoc.Modules {
			if srcDoc.Modules[i].Plate != nil && (preview.PlateID == "" || srcDoc.Modules[i].ID == preview.PlateID) {
				srcPlate = srcDoc.Modules[i].Plate
				break
			}
		}
		if srcPlate == nil {
			return fmt.Errorf("未找到可回写的孔板内容")
		}

		// Conflict guard: refuse silent merge if an existing group ID in target doc
		// has a conflicting scientific name or role.
		dstExplicitGroups := explicitGroupMap(dstDoc)
		srcExplicitGroups := explicitGroupMap(srcDoc)
		for _, gid := range srcPlate.GroupNames() {
			dstG, inDst := dstExplicitGroups[gid]
			srcG, inSrc := srcExplicitGroups[gid]
			if !inDst || !inSrc {
				continue
			}
			dstName := strings.TrimSpace(dstG.Name)
			srcName := strings.TrimSpace(srcG.Name)
			dstRole := strings.TrimSpace(dstG.Role)
			srcRole := strings.TrimSpace(srcG.Role)
			if (srcName != "" && dstName != "" && !strings.EqualFold(srcName, dstName)) ||
				(srcRole != "" && dstRole != "" && !strings.EqualFold(srcRole, dstRole)) {
				return fmt.Errorf("孔板分组 %q 与目标文档已有分组定义冲突（源：%s/%s，目标：%s/%s），已拒绝静默合并",
					gid, firstNonEmpty(srcName, gid), firstNonEmpty(srcRole, "-"), firstNonEmpty(dstName, gid), firstNonEmpty(dstRole, "-"))
			}
		}

		plateProps := map[string]any{
			"format": srcPlate.Format,
			"groups": srcPlate.Groups,
		}
		if srcPlate.Topology != "" && srcPlate.Topology != "plate" {
			plateProps["topology"] = srcPlate.Topology
		}
		if srcPlate.Rows > 0 {
			plateProps["rows"] = srcPlate.Rows
		}
		if srcPlate.Columns > 0 {
			plateProps["columns"] = srcPlate.Columns
		}
		if len(srcPlate.Samples) > 0 {
			plateProps["samples"] = srcPlate.Samples
		}
		if len(srcPlate.Replicates) > 0 {
			plateProps["replicates"] = srcPlate.Replicates
		}
		if len(srcPlate.Roles) > 0 {
			plateProps["roles"] = srcPlate.Roles
		}
		if len(srcPlate.Factors) > 0 {
			plateProps["factors"] = srcPlate.Factors
		}

		if mode == tools.WritebackModeUpdate {
			if stepID != "" && !docHasStep(dstDoc, stepID) {
				return fmt.Errorf("目标文档中未找到步骤 %q", stepID)
			}
			if anchorID == "" {
				foundID, fErr := findSingleTargetPlateID(dstDoc, stepID)
				if fErr != nil {
					return fErr
				}
				anchorID = foundID
			}
			mod, ownerStep, _ := findDocModuleAndIndex(dstDoc, anchorID)
			if mod == nil {
				return fmt.Errorf("目标文档中未找到孔板模块 %q", anchorID)
			}
			if targetKind != "" && targetKind != mod.Kind {
				return fmt.Errorf("目标模块 %q 类型不匹配（预期 %s，实际 %s），已拒绝更新", anchorID, targetKind, mod.Kind)
			}
			if mod.Kind != "plate" {
				return fmt.Errorf("目标模块 %q 类型为 %s（非 plate），已拒绝更新", anchorID, mod.Kind)
			}
			if stepID != "" && ownerStep != stepID {
				return fmt.Errorf("目标孔板 %q 属于步骤 %q（而非 %q），已拒绝更新", anchorID, firstNonEmpty(ownerStep, "顶层文档"), stepID)
			}
			if stepID == "" {
				stepID = ownerStep
			}
			modSchema := effectiveSchema(mod.Schema)
			if target.TargetSchema > 0 && modSchema != target.TargetSchema {
				return fmt.Errorf("目标孔板 %q schema 版本不匹配（预期 v%d，实际 v%d），已拒绝更新", anchorID, target.TargetSchema, modSchema)
			}
			if srcPlate.Schema > 0 && modSchema != srcPlate.Schema {
				return fmt.Errorf("目标孔板 %q schema 版本为 v%d，与待写入孔板 v%d 不一致，已拒绝更新", anchorID, modSchema, srcPlate.Schema)
			}
			if strings.TrimSpace(srcPlate.Title) != "" {
				plateProps["title"] = strings.TrimSpace(srcPlate.Title)
			}
			payloadOps = append(payloadOps, astercmd.Operation{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": anchorID,
					"step_id":   stepID,
					"props":     plateProps,
				},
			})
		} else {
			if _, _, _, rErr := resolveInsertPosition(dstDoc, stepID, anchorID); rErr != nil {
				return rErr
			}
		}

		// Sync any new groups introduced in Plate Studio into target document.
		existingGroups := map[string]bool{}
		for _, g := range dstDoc.GroupList() {
			if g.ID != "" {
				existingGroups[g.ID] = true
			}
		}
		srcGroupMeta := map[string]asterdoc.GroupInfo{}
		for _, g := range srcDoc.GroupList() {
			srcGroupMeta[g.ID] = g
		}
		var missingGroupRows []any
		for _, gid := range srcPlate.GroupNames() {
			if existingGroups[gid] {
				continue
			}
			existingGroups[gid] = true
			meta := srcGroupMeta[gid]
			missingGroupRows = append(missingGroupRows, map[string]any{
				"id":   gid,
				"name": firstNonEmpty(meta.Name, gid),
				"role": firstNonEmpty(meta.Role, "treatment"),
			})
		}
		if len(missingGroupRows) > 0 {
			var gtID string
			var gtRows []any
			for _, m := range dstDoc.Modules {
				if m.Kind == "group_table" {
					gtID = m.ID
					if rawRows, ok := m.Data["rows"].([]any); ok {
						gtRows = append(gtRows, rawRows...)
					}
					break
				}
			}
			if gtID != "" {
				gtRows = append(gtRows, missingGroupRows...)
				groupOps = append(groupOps, astercmd.Operation{
					CommandID: "block.update",
					Args: map[string]any{
						"module_id": gtID,
						"props":     map[string]any{"rows": gtRows},
					},
				})
			} else {
				groupOps = append(groupOps, astercmd.Operation{
					CommandID: "block.insert",
					Args: map[string]any{
						"kind":  "group_table",
						"title": "实验分组",
						"props": map[string]any{"rows": missingGroupRows},
					},
				})
			}
		}

		if mode != tools.WritebackModeUpdate {
			// Insert op is built after groupOps run so top-level anchor offsets stay exact.
			args := map[string]any{
				"kind":  "plate",
				"title": firstNonEmpty(srcPlate.Title, "孔板排布"),
				"props": plateProps,
			}
			payloadOps = append(payloadOps, astercmd.Operation{
				CommandID: "block.insert",
				Args:      args,
			})
		}

	default:
		return fmt.Errorf("不支持的回写内容类型 %q", preview.PayloadKind)
	}

	workingSource := ld.Source
	if len(groupOps) > 0 {
		gRes := astercmd.ExecuteBatch(workingSource, astercmd.BatchRequest{
			ExpectedHash: astercmd.DocumentHash(workingSource),
			Mode:         cmdMode,
			PlateFormat:  platFmt,
			ExcessPct:    excPct,
			Operations:   groupOps,
		})
		if !gRes.OK {
			if gRes.Error != nil {
				return gRes.Error
			}
			return fmt.Errorf("回写实验分组失败")
		}
		workingSource = gRes.NextSource
	}

	if preview.PayloadKind == tools.WritebackPayloadPlate && mode != tools.WritebackModeUpdate && len(payloadOps) > 0 {
		curDoc, pErr := asterdoc.Parse(workingSource)
		if pErr != nil {
			return fmt.Errorf("目标实验语法解析失败：%w", pErr)
		}
		resolvedStep, insertIdx, insertOff, rErr := resolveInsertPosition(curDoc, stepID, anchorID)
		if rErr != nil {
			return rErr
		}
		args := payloadOps[0].Args
		if resolvedStep != "" {
			args["step_id"] = resolvedStep
			if insertIdx >= 0 {
				args["index"] = insertIdx
			}
		} else if insertOff >= 0 {
			args["at_offset"] = insertOff
		}
	}

	res := astercmd.ExecuteBatch(workingSource, astercmd.BatchRequest{
		ExpectedHash: astercmd.DocumentHash(workingSource),
		Mode:         cmdMode,
		PlateFormat:  platFmt,
		ExcessPct:    excPct,
		Operations:   payloadOps,
	})
	if !res.OK {
		if res.Error != nil {
			return res.Error
		}
		return fmt.Errorf("回写实验文档失败")
	}
	return a.commitDocumentEdit(docPath, res.NextSource, true)
}

func (a *app) activeDocRelPath() string {
	if a == nil || a.shell == nil {
		return ""
	}
	if tab := a.shell.ActiveTab(); tab != nil && tab.Kind == shell.TabFile && strings.TrimSpace(tab.FilePath) != "" {
		return filepath.ToSlash(strings.TrimSpace(tab.FilePath))
	}
	return filepath.ToSlash(strings.TrimSpace(a.shell.CurrentDocRelPath))
}

func (a *app) setDocActiveSelection(relPath, targetID string) {
	if a == nil {
		return
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	if norm == "" {
		return
	}
	if a.docActiveSelection == nil {
		a.docActiveSelection = map[string]string{}
	}
	tid := strings.TrimSpace(targetID)
	if tid == "" {
		delete(a.docActiveSelection, norm)
		return
	}
	a.docActiveSelection[norm] = tid
}

func (a *app) activeSelectionForDoc(relPath string) string {
	if a == nil {
		return ""
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	if norm == "" || a.docActiveSelection == nil {
		return ""
	}
	return strings.TrimSpace(a.docActiveSelection[norm])
}

func (a *app) activeSelectionForCurrentDoc() string {
	rel := a.activeDocRelPath()
	if rel == "" {
		return ""
	}
	return a.activeSelectionForDoc(rel)
}

func (a *app) isDocumentSealed(relPath string) bool {
	if a == nil || a.vault == nil || strings.TrimSpace(relPath) == "" {
		return false
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	if a.sealedDocCache != nil {
		if sealed, ok := a.sealedDocCache[norm]; ok {
			return sealed
		}
	}
	res, err := a.vault.VerifyExperimentSeal(norm)
	sealed := err == nil || (res != nil && !errors.Is(err, os.ErrNotExist))
	if a.sealedDocCache == nil {
		a.sealedDocCache = map[string]bool{}
	}
	a.sealedDocCache[norm] = sealed
	return sealed
}

func (a *app) invalidateDocumentSealCache(relPath string) {
	if a == nil || a.sealedDocCache == nil {
		return
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	delete(a.sealedDocCache, norm)
}

type sealConfirmDialogState struct {
	open    bool
	relPath string
	meaning string
	signer  string
	errMsg  string
}

var sealConfirmStates = map[*app]*sealConfirmDialogState{}

func (a *app) sealDialogState() *sealConfirmDialogState {
	st := sealConfirmStates[a]
	if st == nil {
		st = &sealConfirmDialogState{
			meaning: "final_lock",
			signer:  defaultSealActor(),
		}
		sealConfirmStates[a] = st
	}
	return st
}

func defaultSealActor() string {
	for _, k := range []string{"ASTERLAB_ACTOR", "USERNAME", "USER"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		return strings.TrimSpace(host)
	}
	return "local-user"
}

func formatSealLocalTime(iso string) string {
	s := strings.TrimSpace(iso)
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return s
}

func sealMeaningLabel(meaning string) string {
	switch strings.TrimSpace(meaning) {
	case "final_lock":
		return "终版封存"
	case "review":
		return "复核确认"
	case "approval":
		return "批准放行"
	default:
		return "终版封存"
	}
}

func (a *app) openSealConfirmDialog(relPath string) error {
	if a == nil || a.vault == nil {
		return errors.New("本地实验库尚未初始化")
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	if norm == "" {
		return errors.New("请先打开一份实验笔记")
	}
	if a.isDocumentSealed(norm) {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "该实验已封存锁定"})
		}
		return nil
	}
	st := a.sealDialogState()
	st.open = true
	st.relPath = norm
	if strings.TrimSpace(st.meaning) == "" {
		st.meaning = "final_lock"
	}
	if strings.TrimSpace(st.signer) == "" {
		st.signer = defaultSealActor()
	}
	st.errMsg = ""
	a.invalidateUI()
	return nil
}

func (a *app) renderSealConfirmDialog() {
	if a == nil {
		return
	}
	st := sealConfirmStates[a]
	if st == nil || !st.open {
		return
	}
	c := ui.Current()
	if c == nil {
		return
	}
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	openSig := a.pool().Bool("seal-confirm-dlg-open", &st.open)
	signerSig := a.pool().String("seal-confirm-signer", &st.signer)
	meaningSig := a.pool().String("seal-confirm-meaning", &st.meaning)

	ui.Box().Key("seal-confirm-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("封存并电子签章").Style(
				style.Width(float32(tok.Spacing48)*9.5),
				style.Padding(float32(tok.Spacing20)),
				style.Radius(float32(tok.DialogRadius)),
				style.Background(tok.Surface),
				style.Gap(float32(tok.Spacing12)),
			)
			panel.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.IconBox(tok, lucide.Lock(), tok.Text)
					ui.Text("封存并电子签章").Style(
						style.FontSize(float32(tok.TextSection)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.Text),
					)
				})
				ui.Text("封存后实验正文、孔板、读数与执行记录将转为只读锁定，不可再修改或追加执行。").Style(
					style.FontSize(float32(tok.TextBody)),
					style.TextColor(tok.TextMuted),
				)
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("签章含义").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
						meaningOpts := []struct {
							id    string
							label string
						}{
							{"final_lock", "终版封存"},
							{"review", "复核确认"},
							{"approval", "批准放行"},
						}
						cur := meaningSig.Peek()
						for _, opt := range meaningOpts {
							opt := opt
							variant := components.ButtonSecondary
							if cur == opt.id {
								variant = components.ButtonPrimary
							}
							btn := components.Button(opt.label, variant).Key("seal-meaning-" + opt.id)
							btn.OnClick(func() {
								st.meaning = opt.id
								meaningSig.Set(opt.id)
								a.invalidateUI()
							})
						}
					})
				})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("签署人").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
					components.TextBox(signerSig, components.TextBoxOptions{Placeholder: "请输入签署人姓名"}).Key("seal-signer-input")
				})
				if strings.TrimSpace(st.errMsg) != "" {
					ui.Text(st.errMsg).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.DangerText),
					)
				}
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("取消", components.ButtonSecondary).Key("seal-cancel-btn").OnClick(func() {
						st.open = false
						st.errMsg = ""
						openSig.Set(false)
						a.invalidateUI()
					})
					components.Button("确认封存", components.ButtonPrimary).Key("seal-confirm-btn").OnClick(func() {
						signer := strings.TrimSpace(signerSig.Peek())
						if signer == "" {
							st.errMsg = "请填写签署人姓名"
							a.invalidateUI()
							return
						}
						meaning := strings.TrimSpace(meaningSig.Peek())
						if meaning == "" {
							meaning = "final_lock"
						}
						if _, err := a.sealActiveDocumentWithOptions(st.relPath, signer, meaning); err != nil {
							st.errMsg = err.Error()
							a.invalidateUI()
							return
						}
						st.open = false
						st.errMsg = ""
						openSig.Set(false)
						a.invalidateUI()
					})
				})
			})
		})
	})
}

func (a *app) sealActiveDocument(relPath string) (*vault.ExperimentSealRecord, error) {
	return a.sealActiveDocumentWithOptions(relPath, defaultSealActor(), "approval")
}

func (a *app) sealActiveDocumentWithOptions(relPath, actor, meaning string) (*vault.ExperimentSealRecord, error) {
	if a == nil || a.vault == nil {
		return nil, errors.New("本地实验库尚未初始化")
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	if norm == "" {
		return nil, errors.New("请先打开一份实验笔记")
	}
	if a.docStore != nil {
		if ld, err := a.docStore.Open(norm); err == nil && ld != nil {
			_ = ld.Flush()
		}
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = defaultSealActor()
	}
	meaning = strings.TrimSpace(meaning)
	if meaning == "" {
		meaning = "final_lock"
	}
	rec, err := a.vault.SealExperiment(norm, vault.SealOptions{
		SealedBy: actor,
		Meaning:  meaning,
	})
	if err != nil {
		return nil, err
	}
	a.invalidateDocumentSealCache(norm)
	if a.shell != nil {
		var exitSourceFromPane func(n *shell.PaneNode)
		exitSourceFromPane = func(n *shell.PaneNode) {
			if n == nil {
				return
			}
			for ti := range n.Tabs {
				if filepath.ToSlash(n.Tabs[ti].FilePath) == norm && n.Tabs[ti].Mode == shell.ModeSource {
					n.Tabs[ti].Mode = shell.ModeEdit
				}
			}
			exitSourceFromPane(n.First)
			exitSourceFromPane(n.Second)
		}
		exitSourceFromPane(a.shell.RootPane)
		for ti := range a.shell.Tabs {
			if filepath.ToSlash(a.shell.Tabs[ti].FilePath) == norm && a.shell.Tabs[ti].Mode == shell.ModeSource {
				a.shell.Tabs[ti].Mode = shell.ModeEdit
			}
		}
		tsText := formatSealLocalTime(rec.Payload.SealedAt)
		msg := fmt.Sprintf("已封存（%s）· 签署人 %s", sealMeaningLabel(rec.Payload.Meaning), rec.Payload.SealedBy)
		if tsText != "" {
			msg += " · " + tsText
		}
		a.shell.PushToast(kit.Toast{
			Tone:    kit.ToastSuccess,
			Message: msg,
		})
	}
	a.invalidateUI()
	return rec, nil
}

func (a *app) verifyActiveDocumentSeal(relPath string) (*vault.SealVerificationResult, error) {
	if a == nil || a.vault == nil {
		return nil, errors.New("本地实验库尚未初始化")
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	if norm == "" {
		return nil, errors.New("请先打开一份实验笔记")
	}
	res, err := a.vault.VerifyExperimentSeal(norm)
	a.invalidateDocumentSealCache(norm)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return res, errors.New("该实验尚未签章锁定")
		}
		if a.shell != nil && res != nil && !res.Valid {
			a.shell.PushToast(kit.Toast{
				Tone:    kit.ToastDanger,
				Message: "签章校验异常：" + res.Reason,
			})
		}
		return res, err
	}
	if res != nil && res.Valid && res.Record != nil && a.shell != nil {
		tsText := formatSealLocalTime(res.Record.Payload.SealedAt)
		msg := fmt.Sprintf("签章完整有效 · 签署人 %s", res.Record.Payload.SealedBy)
		if tsText != "" {
			msg += " · " + tsText
		}
		a.shell.PushToast(kit.Toast{
			Tone:    kit.ToastSuccess,
			Message: msg,
		})
	}
	return res, nil
}

func (a *app) sealActiveDocumentAction() error {
	rel := a.activeDocRelPath()
	return a.openSealConfirmDialog(rel)
}

func (a *app) verifyActiveDocumentSealAction() error {
	rel := a.activeDocRelPath()
	_, err := a.verifyActiveDocumentSeal(rel)
	return err
}

func (a *app) runPaletteActionErrorToast(label string, err error) {
	if err == nil || a == nil || a.shell == nil {
		return
	}
	a.shell.PushToast(kit.Toast{
		Tone:    kit.ToastWarning,
		Message: label + "：" + err.Error(),
	})
}

type pendingNousInsertState struct {
	Open        bool
	RelPath     string
	Markdown    string
	NextSource  string
	DiffPreview string
}

func (a *app) isPathInModeLabOrLocked(relPath string) (modeLab bool, sealed bool) {
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	if norm == "" {
		return false, false
	}
	if a.shell != nil {
		if tab := a.shell.ActiveTab(); tab != nil && tab.Kind == shell.TabFile && filepath.ToSlash(tab.FilePath) == norm {
			if tab.Mode == shell.ModeLab {
				modeLab = true
			}
		}
		if a.isFileOpenInLabMode(norm) {
			modeLab = true
		}
	}
	sealed = a.isDocumentSealed(norm)
	return modeLab, sealed
}

func (a *app) nousAlwaysAskEdit() bool {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return nousui.DefaultSettings().AlwaysAskEdit
	}
	st, err := nousui.LoadSettingsFile(a.vault.Root)
	if err != nil {
		return nousui.DefaultSettings().AlwaysAskEdit
	}
	return st.AlwaysAskEdit
}

func appendAsterMLBlockToSource(existing, block string) string {
	trimmed := strings.TrimSpace(block)
	if trimmed == "" {
		return existing
	}
	base := strings.TrimRight(existing, "\r\n")
	if base == "" {
		return trimmed + "\n"
	}
	return base + "\n\n" + trimmed + "\n"
}

func (a *app) commitNousInsertSource(rel, next string) error {
	if a == nil || a.docStore == nil || strings.TrimSpace(rel) == "" {
		return fmt.Errorf("请先打开一个实验文档再插入内容")
	}
	if err := a.guardEditableMarkdownNote(rel, true); err != nil {
		return err
	}
	modeLab, sealed := a.isPathInModeLabOrLocked(rel)
	if sealed {
		return errors.New("当前实验记录已电子签章锁定（记录已锁定），只读状态下禁止 AI 插入")
	}
	if modeLab {
		return fmt.Errorf("%w: 实验模式下禁止直接插入结构化实验笔记", tx.ErrModeLabShield)
	}
	ld, err := a.docStore.Open(rel)
	if err != nil {
		return err
	}
	_, _ = ld.ReloadIfExternalChanged()
	if _, pErr := asterdoc.Parse(next); pErr != nil {
		return fmt.Errorf("笔记语法校验未通过：%w", pErr)
	}
	if a.vault != nil {
		_ = a.vault.RecordSnapshot(rel, ld.Source, false)
	}
	if err := ld.ApplyEdit(next); err != nil {
		a.syncErr = fmt.Sprintf("插入实验笔记失败：%v", err)
		return err
	}
	if err := ld.Flush(); err != nil {
		return err
	}
	if a.vault != nil {
		ld.NotifySaved(a.vault, false)
	}
	if a.vaultIndex != nil {
		a.vaultIndex.UpsertSource(rel, ld.Source)
	}
	a.resetLiveDraftCachesForFile(rel)
	a.syncOpenLiveViewsForFile(rel, ld)
	a.lastCompanionKey = ""
	a.refreshVaultTreeAndCalendar()
	a.syncActiveDocCompanionState(rel, ld.Source, ld.Parsed)
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已插入到文档（可 Ctrl+Z 撤销）"})
		a.shell.Invalidate()
	}
	return nil
}

func (a *app) insertNousAsterML(asterml string) error {
	if a == nil || a.shell == nil || a.docStore == nil {
		return fmt.Errorf("请先打开一个实验文档再插入内容")
	}
	rel := a.activeDocRelPath()
	if rel == "" {
		return fmt.Errorf("请先打开一个实验文档再插入内容")
	}
	if err := a.guardEditableMarkdownNote(rel, true); err != nil {
		return err
	}
	block := strings.TrimSpace(asterml)
	if block == "" {
		return nil
	}
	modeLab, sealed := a.isPathInModeLabOrLocked(rel)
	if sealed {
		return errors.New("当前实验记录已电子签章锁定（记录已锁定），只读状态下禁止 AI 插入")
	}
	if modeLab {
		return fmt.Errorf("%w: 实验模式下禁止直接插入结构化实验笔记", tx.ErrModeLabShield)
	}
	ld, err := a.docStore.Open(rel)
	if err != nil {
		return err
	}
	_, _ = ld.ReloadIfExternalChanged()
	next := appendAsterMLBlockToSource(ld.Source, block)
	if _, pErr := asterdoc.Parse(next); pErr != nil {
		return fmt.Errorf("笔记语法校验未通过：%w", pErr)
	}
	diffPreview := tx.UnifiedDiff(ld.Source, next, rel)
	if a.nousAlwaysAskEdit() {
		if a.nousApproveInsertFn != nil {
			if !a.nousApproveInsertFn(diffPreview) {
				return fmt.Errorf("%w: 用户取消了 AI 文档写入", tx.ErrDeclined)
			}
			return a.commitNousInsertSource(rel, next)
		}
		a.pendingNousInsert = &pendingNousInsertState{
			Open:        true,
			RelPath:     rel,
			Markdown:    block,
			NextSource:  next,
			DiffPreview: diffPreview,
		}
		a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: shell.ErrInsertPendingApproval.Error()})
		a.invalidateUI()
		return shell.ErrInsertPendingApproval
	}
	return a.commitNousInsertSource(rel, next)
}

func (a *app) confirmPendingNousInsert() error {
	if a == nil || a.pendingNousInsert == nil {
		return nil
	}
	req := a.pendingNousInsert
	a.pendingNousInsert = nil
	if err := a.guardEditableMarkdownNote(req.RelPath, true); err != nil {
		a.invalidateUI()
		return err
	}
	ld, err := a.docStore.Open(req.RelPath)
	if err != nil {
		a.invalidateUI()
		return err
	}
	_, _ = ld.ReloadIfExternalChanged()
	next := appendAsterMLBlockToSource(ld.Source, req.Markdown)
	err = a.commitNousInsertSource(req.RelPath, next)
	if err != nil && err.Error() != errReadOnlyPreviewInsertMsg && a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
	}
	a.invalidateUI()
	return err
}

func (a *app) cancelPendingNousInsert() {
	if a == nil {
		return
	}
	if a.pendingNousInsert != nil {
		a.pendingNousInsert = nil
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已取消 AI 文档写入"})
		}
		a.invalidateUI()
	}
}

func (a *app) handleNousCommitted(newSource string) {
	if a == nil || a.shell == nil || a.docStore == nil {
		return
	}
	a.postUI(func() {
		a.applyNousCommittedOnUI(newSource)
	})
}

func (a *app) applyNousCommittedOnUI(newSource string) {
	if a == nil || a.shell == nil || a.docStore == nil {
		return
	}
	rel := a.activeDocRelPath()
	if rel != "" && vault.IsNoteFileName(rel) {
		_, sealed := a.isPathInModeLabOrLocked(rel)
		if !sealed {
			if ld, err := a.docStore.Open(rel); err == nil && ld != nil {
				reloaded, _ := ld.ReloadIfExternalChanged()
				if !reloaded && newSource != "" && ld.Source != newSource {
					if a.vault != nil {
						_ = a.vault.RecordSnapshot(rel, ld.Source, false)
					}
					if err := ld.ApplyEdit(newSource); err != nil {
						a.syncErr = fmt.Sprintf("AI 编辑同步失败：%v", err)
						return
					}
					_ = ld.Flush()
				}
				if a.vault != nil {
					ld.NotifySaved(a.vault, false)
				}
				if a.vaultIndex != nil {
					a.vaultIndex.UpsertSource(rel, ld.Source)
				}
				a.resetLiveDraftCachesForFile(rel)
				a.syncOpenLiveViewsForFile(rel, ld)
				a.lastCompanionKey = ""
				a.syncActiveDocCompanionState(rel, ld.Source, ld.Parsed)
			}
		}
	}
	// Also refresh any non-active open split-pane liveViews whose underlying file
	// was updated on disk by an AI edit/run commit.
	a.refreshOtherOpenLiveViews(rel)
	a.refreshVaultTreeAndCalendar()
	a.invalidateUI()
}

// refreshLiveDocViewsAfterExternalMutation reloads open LiveDocuments and
// liveViews (including ModeLab / Run views and split panes) on the UI thread.
func (a *app) refreshLiveDocViewsAfterExternalMutation(relHint string) {
	if a == nil || a.docStore == nil {
		return
	}
	activeRel := a.activeDocRelPath()
	seen := map[string]bool{}
	refreshOne := func(rel string) {
		rel = normalizeVaultRelPath(rel)
		if rel == "" || seen[rel] {
			return
		}
		seen[rel] = true
		_, sealed := a.isPathInModeLabOrLocked(rel)
		if sealed {
			return
		}
		ld, err := a.docStore.Open(rel)
		if err != nil || ld == nil {
			return
		}
		_, _ = ld.ReloadIfExternalChanged()
		if a.vaultIndex != nil {
			a.vaultIndex.UpsertSource(rel, ld.Source)
		}
		a.resetLiveDraftCachesForFile(rel)
		a.syncOpenLiveViewsForFile(rel, ld)
		if rel == activeRel {
			a.lastCompanionKey = ""
			a.syncActiveDocCompanionState(rel, ld.Source, ld.Parsed)
		}
	}
	refreshOne(relHint)
	refreshOne(activeRel)
	for key := range a.liveViews {
		if rel, ok := extractRelPathFromPipeKey(key); ok {
			refreshOne(rel)
		} else {
			refreshOne(key)
		}
	}
}

func (a *app) refreshOtherOpenLiveViews(skipRel string) {
	if a == nil || a.docStore == nil {
		return
	}
	seen := map[string]bool{normalizeVaultRelPath(skipRel): true}
	for key := range a.liveViews {
		otherRel, ok := extractRelPathFromPipeKey(key)
		if !ok {
			otherRel = key
		}
		otherRel = normalizeVaultRelPath(otherRel)
		if otherRel == "" || seen[otherRel] {
			continue
		}
		seen[otherRel] = true
		ld, err := a.docStore.Open(otherRel)
		if err != nil || ld == nil {
			continue
		}
		if reloaded, _ := ld.ReloadIfExternalChanged(); reloaded {
			if a.vaultIndex != nil {
				a.vaultIndex.UpsertSource(otherRel, ld.Source)
			}
			a.resetLiveDraftCachesForFile(otherRel)
			a.syncOpenLiveViewsForFile(otherRel, ld)
		}
	}
}

func (a *app) renderNousInsertApprovalDialog() {
	if a == nil || a.pendingNousInsert == nil {
		return
	}
	req := a.pendingNousInsert
	if !req.Open {
		a.cancelPendingNousInsert()
		return
	}
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	openSig := a.pool().Bool("nous-insert-approve-open", &req.Open)
	ui.Box().Key("nous-insert-approve-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("确认写入 AI 生成内容").Style(style.Width(float32(tok.Spacing48)*11), style.Gap(float32(tok.Spacing12)))
			panel.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.IconBox(tok, lucide.ShieldCheck(), tok.Accent)
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("确认将 AI 生成的实验内容写入文档？").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						ui.Text("目标记录："+filepath.Base(req.RelPath)+"（写入后可随时 Ctrl+Z 撤销）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					})
				})
				previewBox := ui.ScrollView().Style(
					style.Width(style.Fill),
					style.MaxHeight(float32(tok.Spacing48)*5),
					style.Padding(float32(tok.Spacing12)),
					style.Radius(tok.InnerPanelRadius(tok.Spacing8)),
					style.Background(tok.CodeBg),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
				)
				previewBox.Children(func() {
					preview := strings.TrimSpace(req.DiffPreview)
					if preview == "" {
						preview = req.Markdown
					}
					ui.Text(preview).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("取消", components.ButtonGhost).OnClick(func() {
						req.Open = false
						openSig.Set(false)
						a.cancelPendingNousInsert()
					})
					components.Button("确认写入", components.ButtonPrimary).OnClick(func() {
						req.Open = false
						openSig.Set(false)
						_ = a.confirmPendingNousInsert()
					})
				})
			})
		})
	})
}

type watchIngestPersistedConfig struct {
	Enabled bool   `json:"enabled"`
	Dir     string `json:"dir"`
}

func (a *app) watchIngestConfigPath() string {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return ""
	}
	return filepath.Join(a.vault.Root, ".asterlab", "watch_ingest_config.json")
}

func (a *app) loadWatchIngestConfig() watchIngestPersistedConfig {
	p := a.watchIngestConfigPath()
	if p == "" {
		return watchIngestPersistedConfig{}
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return watchIngestPersistedConfig{}
	}
	var cfg watchIngestPersistedConfig
	if json.Unmarshal(raw, &cfg) != nil {
		return watchIngestPersistedConfig{}
	}
	return cfg
}

func (a *app) saveWatchIngestConfig(enabled bool, dir string) {
	p := a.watchIngestConfigPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	cfg := watchIngestPersistedConfig{
		Enabled: enabled,
		Dir:     strings.TrimSpace(dir),
	}
	if raw, err := json.MarshalIndent(cfg, "", "  "); err == nil {
		_ = asterdoc.WriteFileAtomic(p, raw)
	}
}

func (a *app) stopInstrumentWatcher() {
	if a == nil || a.instrumentWatcher == nil {
		return
	}
	a.instrumentWatcher.Stop()
	a.instrumentWatcher = nil
}

func (a *app) buildInstrumentWatcherForDir(dir string) (*vault.InstrumentWatcher, error) {
	if a == nil || a.vault == nil {
		return nil, errors.New("本地实验库未初始化")
	}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("请先设置仪器导出监听目录")
	}
	return vault.NewInstrumentWatcher(a.vault, vault.WatchIngestConfig{
		WatchDirs:    []string{dir},
		Extensions:   []string{".csv", ".tsv", ".xlsx"},
		PollInterval: 1500 * time.Millisecond,
		OnIngest: func(file vault.IngestedInstrumentFile) {
			a.handleInstrumentFileIngested(file)
		},
		OnError: func(path string, err error) {
			if a.shell != nil && a.windowReady {
				mygo.RunOnMain(func() {
					a.shell.WatchIngestStatus = fmt.Sprintf("读取失败 (%s)：%v", filepath.Base(path), err)
					a.invalidateUI()
				})
			}
		},
	})
}

func (a *app) handleInstrumentFileIngested(file vault.IngestedInstrumentFile) {
	apply := func() {
		if a.shell != nil {
			a.shell.WatchIngestStatus = fmt.Sprintf("最近归档：%s -> %s", file.FileName, file.AssetPath)
		}
		if a.watchIngestPendingDismissed != "" && a.watchIngestPendingDismissed == file.SHA256 {
			a.invalidateUI()
			return
		}
		fc := file
		a.watchIngestPending = &fc
		a.watchIngestPendingDismissed = ""
		a.refreshVaultTreeAndCalendar()
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{
				Tone:      kit.ToastInfo,
				Message:   fmt.Sprintf("发现新酶标仪数据：%s", file.FileName),
				UndoLabel: "一键导入绑定孔板",
				Duration:  8 * time.Second,
				OnUndo: func() {
					a.openWatchIngestIntoPlate(fc)
				},
			})
		}
		a.invalidateUI()
	}
	if a.windowReady {
		mygo.RunOnMain(apply)
		return
	}
	apply()
}

func (a *app) restartInstrumentWatcher(enabled bool, dir string) {
	a.stopInstrumentWatcher()
	dir = strings.TrimSpace(dir)
	if !enabled || dir == "" {
		if a.shell != nil {
			a.shell.WatchIngestStatus = ""
		}
		return
	}
	if testing.Testing() {
		if a.shell != nil {
			a.shell.WatchIngestStatus = "已配置监听目录：" + dir
		}
		return
	}
	w, err := a.buildInstrumentWatcherForDir(dir)
	if err != nil {
		if a.shell != nil {
			a.shell.WatchIngestStatus = "监听初始化失败：" + err.Error()
		}
		return
	}
	a.instrumentWatcher = w
	_ = w.Start(context.Background())
	if a.shell != nil {
		a.shell.WatchIngestStatus = "正在监听：" + dir
	}
}

func (a *app) scanWatchDirNow() ([]vault.IngestedInstrumentFile, error) {
	if a == nil || a.shell == nil {
		return nil, errors.New("应用尚未就绪")
	}
	dir := strings.TrimSpace(a.shell.WatchIngestDir)
	w := a.instrumentWatcher
	if w == nil {
		var err error
		w, err = a.buildInstrumentWatcherForDir(dir)
		if err != nil {
			a.shell.WatchIngestStatus = err.Error()
			return nil, err
		}
	}
	files, err := w.ScanOnce(context.Background())
	if err != nil {
		a.shell.WatchIngestStatus = "扫描失败：" + err.Error()
		return nil, err
	}
	if len(files) == 0 {
		a.shell.WatchIngestStatus = fmt.Sprintf("已扫描 %s，未发现新文件", filepath.Base(dir))
	} else {
		a.shell.WatchIngestStatus = fmt.Sprintf("已扫描并归档 %d 个新文件", len(files))
	}
	a.invalidateUI()
	return files, nil
}

func (a *app) loadAndWireWatchIngest() {
	if a == nil || a.shell == nil {
		return
	}
	cfg := a.loadWatchIngestConfig()
	a.shell.WatchIngestEnabled = cfg.Enabled
	a.shell.WatchIngestDir = cfg.Dir
	a.shell.OnPickWatchDir = func() string {
		startDir := strings.TrimSpace(a.shell.WatchIngestDir)
		if startDir == "" && a.vault != nil {
			startDir = a.vault.Root
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      mygo.FocusedWindow(),
			Title:       "选择仪器导出监听目录",
			DefaultPath: startDir,
			Directory:   true,
		})
		if err != nil || len(paths) == 0 {
			return ""
		}
		return paths[0]
	}
	a.shell.OnSaveWatchIngest = func(enabled bool, dir string) {
		a.saveWatchIngestConfig(enabled, dir)
		a.restartInstrumentWatcher(enabled, dir)
	}
	a.shell.OnScanWatchDirNow = func() {
		_, _ = a.scanWatchDirNow()
	}
	a.restartInstrumentWatcher(cfg.Enabled, cfg.Dir)
}

func (a *app) openWatchIngestIntoPlate(file vault.IngestedInstrumentFile) {
	if a == nil {
		return
	}
	rel := a.activeDocRelPath()
	if rel == "" {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "请先打开一个实验文档，再绑定导入酶标仪数据"})
		}
		return
	}
	var raw []byte
	if a.vault != nil && strings.TrimSpace(file.AssetPath) != "" {
		raw, _ = os.ReadFile(a.vault.AbsPath(file.AssetPath))
	}
	if len(raw) == 0 && strings.TrimSpace(file.SourcePath) != "" {
		raw, _ = os.ReadFile(file.SourcePath)
	}
	if len(raw) == 0 {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "未能读取归档仪器文件内容：" + file.FileName})
		}
		return
	}
	draft, err := a.preparePlateImportDraft(rel, raw, file.FileName, "", a.isPathInLabMode(rel))
	if err != nil {
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "解析酶标仪数据失败：" + err.Error()})
		}
		return
	}
	if strings.TrimSpace(file.AssetPath) != "" {
		draft.ArchivedAssetRel = file.AssetPath
	}
	draft.Open = true
	a.setPlateImportDraft(draft)
	a.watchIngestPending = nil
	a.watchIngestPendingDismissed = file.SHA256
	a.invalidateUI()
}
