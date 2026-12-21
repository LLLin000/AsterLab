package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/crashguard"
	"asterlab-mygo-prototype/internal/recovery"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/updater"
	"asterlab-mygo-prototype/internal/vault"
	"github.com/LLLin000/AsterUI/components"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *app) historyManager() *recovery.HistoryManager {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return nil
	}
	root := filepath.Clean(a.vault.Root)
	if a.recoveryHistory == nil || filepath.Clean(a.recoveryHistory.VaultRoot) != root {
		a.recoveryHistory = recovery.NewHistoryManager(root, recovery.DefaultSnapshotPolicy())
	}
	return a.recoveryHistory
}

func (a *app) crashLogDir() string {
	if a != nil && strings.TrimSpace(a.crashGuardLogDir) != "" {
		return a.crashGuardLogDir
	}
	if dir := workspaceDataDir(); strings.TrimSpace(dir) != "" {
		return filepath.Join(dir, "logs")
	}
	if a != nil && a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
		return filepath.Join(a.vault.Root, ".asterlab", "cache")
	}
	return ""
}

func (a *app) emergencyDraftBaseDir() string {
	if a != nil && a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
		return a.vault.Root
	}
	return workspaceDataDir()
}

// installCrashGuard configures secret-sanitized crash logging via `internal/crashguard`.
func (a *app) installCrashGuard() {
	if a == nil {
		return
	}
	logDir := a.crashLogDir()
	if logDir != "" {
		_ = os.MkdirAll(logDir, 0o755)
		a.crashGuardLogDir = logDir
	}
	a.crashGuardInstalled = true
}

func (a *app) recordCrashGuardPanic(tag string, panicVal any) string {
	if panicVal == nil {
		return ""
	}
	logDir := a.crashLogDir()
	if logDir == "" {
		return ""
	}
	meta := map[string]string{
		"tag":     tag,
		"version": updater.Version,
	}
	if a != nil && a.vault != nil && a.vault.Root != "" {
		meta["vault"] = filepath.Base(a.vault.Root)
	}
	p, _ := crashguard.WriteCrashReport(logDir, panicVal, debug.Stack(), meta)
	return p
}

// stageEmergencyDraft atomically stages unsaved document edits via `crashguard.SaveEmergencyDraft`.
func (a *app) stageEmergencyDraft(relPath, content string, cursorOffset int) {
	if a == nil || strings.TrimSpace(relPath) == "" || content == "" {
		return
	}
	baseDir := a.emergencyDraftBaseDir()
	if baseDir == "" {
		return
	}
	_, _ = crashguard.SaveEmergencyDraft(baseDir, relPath, content, cursorOffset, updater.Version)
}

func (a *app) clearEmergencyDraft(relPath string) {
	if a == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	if baseDir := a.emergencyDraftBaseDir(); baseDir != "" {
		_ = crashguard.ClearEmergencyDraft(baseDir, relPath)
	}
}

// snapshotDocFile records a SHA-256 deduplicated File Recovery snapshot via `internal/recovery`.
// Returns (entry, created, err) where created is false when throttled or identical.
func (a *app) snapshotDocFile(relPath, reason string, force bool) (recovery.SnapshotEntry, bool, error) {
	hm := a.historyManager()
	if hm == nil {
		return recovery.SnapshotEntry{}, false, errors.New("recovery: no active vault")
	}
	entry, created, err := hm.SnapshotFile(relPath, reason, force)
	if err == nil && created && a.shell != nil && a.shell.CurrentDocRelPath == relPath {
		a.syncRecoverySnapshotsToShell(relPath)
	}
	return entry, created, err
}

// backupVaultToZip exports the active Vault into a checksum-verified `.zip` archive.
func (a *app) backupVaultToZip(destZipPath string, opts ...recovery.BackupOptions) (recovery.BackupResult, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return recovery.BackupResult{}, errors.New("recovery: no active vault")
	}
	if a.docStore != nil {
		for _, ld := range a.docStore.Docs {
			if ld != nil {
				_ = ld.Flush()
			}
		}
	}
	return recovery.BackupVaultZip(a.vault.Root, destZipPath, opts...)
}

// restoreVaultFromZip verifies and atomically restores a Vault backup `.zip` with rollback safety,
// then reloads the live workspace state cleanly.
func (a *app) restoreVaultFromZip(zipPath string) (recovery.RestoreResult, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return recovery.RestoreResult{}, errors.New("recovery: no active vault")
	}
	root := a.vault.Root
	res, err := recovery.RestoreVaultZip(zipPath, root)
	if err != nil {
		return res, err
	}
	a.liveViews = map[string]*asterdoc.View{}
	a.liveEditors = map[string]*editor.State{}
	if a.liveEditorSynced != nil {
		clear(a.liveEditorSynced)
	}
	if a.liveTitleDrafts != nil {
		clear(a.liveTitleDrafts)
	}
	if a.liveDateDrafts != nil {
		clear(a.liveDateDrafts)
	}
	a.recoveryHistory = nil
	if initErr := a.initVaultWorkspace(root); initErr != nil {
		return res, initErr
	}
	a.wireRecoveryHost()
	return res, nil
}

// checkAndRecoverEmergencyDrafts inspects staged `crashguard` emergency drafts on startup,
// discards stale identical drafts, and safely recovers any unsaved edits while taking a
// `pre-draft-recovery` snapshot first.
func (a *app) checkAndRecoverEmergencyDrafts() ([]crashguard.EmergencyDraft, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(a.vault.Root) == "" {
		return nil, nil
	}
	baseDir := a.emergencyDraftBaseDir()
	drafts, err := crashguard.ListEmergencyDrafts(baseDir)
	if err != nil || len(drafts) == 0 {
		return nil, err
	}

	var recovered []crashguard.EmergencyDraft
	var titles []string
	for _, d := range drafts {
		rel := filepath.ToSlash(strings.TrimSpace(d.DocRelPath))
		if rel == "" {
			continue
		}
		abs := a.vault.AbsPath(rel)
		if diskBytes, rErr := os.ReadFile(abs); rErr == nil {
			sum := sha256.Sum256(diskBytes)
			if strings.EqualFold(hex.EncodeToString(sum[:]), d.SHA256) {
				_ = crashguard.ClearEmergencyDraft(baseDir, rel)
				continue
			}
			// Preserve current disk content before applying emergency draft.
			_, _, _ = a.snapshotDocFile(rel, "pre-draft-recovery", true)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			continue
		}
		if err := asterdoc.WriteFileAtomic(abs, []byte(d.Content)); err != nil {
			continue
		}
		if a.docStore != nil {
			a.docStore.Evict(rel)
		}
		if a.vaultIndex != nil {
			a.vaultIndex.UpsertSource(rel, d.Content)
		}
		a.resetLiveDraftCachesForFile(rel)
		_ = crashguard.ClearEmergencyDraft(baseDir, rel)
		recovered = append(recovered, d)
		titles = append(titles, filepath.Base(rel))
	}

	if len(recovered) > 0 {
		a.refreshVaultTreeAndCalendar()
		if a.shell != nil {
			msg := fmt.Sprintf("检测到上次异常退出，已从应急草稿恢复 %d 份实验文档：%s", len(recovered), strings.Join(titles, "、"))
			if strings.TrimSpace(a.shell.CrashNotice) == "" {
				a.shell.CrashNotice = msg
			} else {
				a.shell.CrashNotice += "；" + msg
			}
		}
	}
	return recovered, nil
}

// wireRecoveryHost connects `a.shell.OnRestoreSnapshot` and `a.shell.OnVaultRestoreTrash`
// to `internal/recovery` with collision-safe trash restoration and history snapshot rollback.
func (a *app) wireRecoveryHost() {
	if a == nil || a.shell == nil {
		return
	}
	a.shell.OnVaultRestoreTrash = func(trashName string) {
		a.restoreVaultTrashSafely(trashName)
	}
	a.shell.OnRestoreSnapshot = func(relPath, snapshotID string) {
		a.restoreDocSnapshotSafely(relPath, snapshotID)
	}
	a.shell.RenderRecoverySnapshots = func(relPath string) {
		a.renderRecoverySnapshotHistory(relPath)
	}
}

func (a *app) restoreVaultTrashSafely(trashName string) {
	if a == nil || a.vault == nil || strings.TrimSpace(trashName) == "" {
		return
	}
	restoredRel, err := recovery.RestoreFromTrash(a.vault.Root, trashName, false)
	if err != nil {
		a.syncErr = fmt.Sprintf("恢复回收站文件失败：%v", err)
		return
	}
	a.refreshVaultTreeAndCalendar()
	if strings.HasSuffix(strings.ToLower(restoredRel), ".asterml") {
		a.openVaultFileInActivePane(restoredRel, "")
	}
}

func (a *app) restoreDocSnapshotSafely(relPath, snapshotID string) {
	if a == nil || a.vault == nil || relPath == "" || snapshotID == "" {
		return
	}
	hm := a.historyManager()
	if hm != nil {
		if err := hm.RestoreSnapshot(relPath, snapshotID); err == nil {
			if a.docStore != nil {
				a.docStore.Evict(relPath)
			}
			if a.vaultIndex != nil {
				if raw, rErr := os.ReadFile(a.vault.AbsPath(relPath)); rErr == nil {
					a.vaultIndex.UpsertSource(relPath, string(raw))
				}
			}
			a.resetLiveDraftCachesForFile(relPath)
			a.lastCompanionKey = ""
			a.refreshVaultTreeAndCalendar()
			if a.docStore != nil {
				if ld, oErr := a.docStore.Open(relPath); oErr == nil {
					a.syncActiveDocCompanionState(relPath, ld.Source, ld.Parsed)
				}
			}
			return
		}
	}
	// Fall back to legacy `.asterlab/snapshots/` if snapshotID belongs to an older vault snapshot.
	a.restoreSnapshotFromHistory(relPath, snapshotID)
}

func (a *app) syncRecoverySnapshotsToShell(relPath string) {
	if a == nil || a.shell == nil || a.vault == nil || relPath == "" {
		return
	}
	seen := map[string]bool{}
	var merged []vault.SnapshotMeta
	if hm := a.historyManager(); hm != nil {
		if list, err := hm.ListSnapshots(relPath); err == nil {
			for _, sn := range list {
				seen[sn.ID] = true
				merged = append(merged, vault.SnapshotMeta{
					ID:        sn.ID,
					RelPath:   sn.RelPath,
					CreatedAt: sn.CreatedAt,
					Size:      sn.Size,
					SHA256:    sn.SHA256,
				})
			}
		}
	}
	for _, sn := range a.vault.ListSnapshots(relPath) {
		if !seen[sn.ID] {
			merged = append(merged, sn)
		}
	}
	a.shell.CurrentSnapshots = merged
}

var (
	recoveryDiffCache        = map[string]*editor.DiffState{}
	recoveryPreviewSnapByDoc = map[string]string{}
)

func (a *app) readSnapshotSource(relPath, snapshotID string) (string, error) {
	if a == nil || a.vault == nil || strings.TrimSpace(relPath) == "" || strings.TrimSpace(snapshotID) == "" {
		return "", errors.New("recovery: missing vault, path, or snapshot id")
	}
	if hm := a.historyManager(); hm != nil {
		if raw, err := hm.ReadSnapshot(relPath, snapshotID); err == nil {
			return string(raw), nil
		}
	}
	return a.vault.ReadSnapshot(relPath, snapshotID)
}

func (a *app) currentDocumentSourceForRecovery(relPath string) string {
	if a == nil || strings.TrimSpace(relPath) == "" {
		return ""
	}
	if a.docStore != nil {
		if ld, err := a.docStore.Open(relPath); err == nil && ld != nil {
			return ld.Source
		}
	}
	if a.vault != nil {
		if raw, err := os.ReadFile(a.vault.AbsPath(relPath)); err == nil {
			return string(raw)
		}
	}
	return ""
}

// snapshotDiffState constructs and caches a read-only MyGo native editor.DiffState
// comparing the selected historical snapshot (Old) against the live document source (New).
func (a *app) snapshotDiffState(relPath, snapshotID string) (*editor.DiffState, bool, error) {
	snapSrc, err := a.readSnapshotSource(relPath, snapshotID)
	if err != nil {
		return nil, false, err
	}
	curSrc := a.currentDocumentSourceForRecovery(relPath)
	normSnap := strings.ReplaceAll(snapSrc, "\r\n", "\n")
	normCur := strings.ReplaceAll(curSrc, "\r\n", "\n")
	if normSnap == normCur {
		return nil, true, nil
	}
	curSum := sha256.Sum256([]byte(normCur))
	cacheKey := relPath + "|" + snapshotID + "|" + hex.EncodeToString(curSum[:8])
	if st, ok := recoveryDiffCache[cacheKey]; ok && st != nil {
		return st, false, nil
	}
	oldBuf := editor.NewBuffer(normSnap)
	newBuf := editor.NewBuffer(normCur)
	if lang := editor.LanguageFor("design.md"); lang != nil {
		oldBuf.SetLanguage(lang)
		newBuf.SetLanguage(lang)
	}
	st := &editor.DiffState{
		Old:          oldBuf,
		New:          newBuf,
		Layout:       editor.DiffUnified,
		Inline:       editor.DiffInlineWordAlt,
		Indicators:   editor.DiffBars,
		ContextLines: 3,
		FitContent:   true,
		Wrap:         true,
		NoScrollbars: true,
		Editable:     false,
	}
	recoveryDiffCache[cacheKey] = st
	return st, false, nil
}

// renderSnapshotDiffPreview renders a read-only MyGo native editor.DiffView comparing
// snapshotID against the current document source so researchers can audit exact line/word
// diffs before restoring a historical version.
func (a *app) renderSnapshotDiffPreview(relPath, snapshotID string) {
	c := ui.Current()
	if c == nil || a == nil || strings.TrimSpace(relPath) == "" || strings.TrimSpace(snapshotID) == "" {
		return
	}
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	diffState, identical, err := a.snapshotDiffState(relPath, snapshotID)

	ui.Column().Key("recovery-diff-preview:"+relPath+":"+snapshotID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("版本差异对比（历史快照 → 当前文档）").Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
			)
			if err != nil {
				components.Badge("读取失败", components.BadgeDanger)
			} else if identical {
				components.Badge("内容一致", components.BadgeNeutral)
			} else {
				components.Badge("只读统一差异", components.BadgeAccent)
			}
			ui.Spacer()
			components.Button("恢复此版本", components.ButtonPrimary).OnClick(func() {
				a.restoreDocSnapshotSafely(relPath, snapshotID)
				if a.shell != nil {
					a.shell.Invalidate()
				}
			})
		})

		if err != nil {
			ui.Text(fmt.Sprintf("无法读取历史快照内容：%v", err)).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.DangerText),
			)
			return
		}
		if identical {
			ui.Text("该历史快照与当前文档内容完全一致，无需恢复。").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
			)
			return
		}

		ui.Box().Style(
			style.Width(style.Fill),
			style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Background(tok.Canvas),
			style.Padding(float32(tok.Spacing4)),
			style.Overflow(style.Clip),
		).Children(func() {
			editor.DiffView(diffState).Style(style.Width(style.Fill))
		})
	})
}

// renderRecoverySnapshotHistory renders the snapshot history selector paired with
// an inline native editor.DiffView comparison preview before clicking "恢复此版本".
func (a *app) renderRecoverySnapshotHistory(relPath string) {
	c := ui.Current()
	if c == nil || a == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	a.syncRecoverySnapshotsToShell(relPath)
	var snaps []vault.SnapshotMeta
	if a.shell != nil {
		snaps = a.shell.CurrentSnapshots
	}
	if len(snaps) == 0 {
		ui.Text("暂无历史快照").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		return
	}
	selectedID := recoveryPreviewSnapByDoc[relPath]
	ui.Column().Key("recovery-history:"+relPath).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		limit := len(snaps)
		if limit > 8 {
			limit = 8
		}
		for i := 0; i < limit; i++ {
			sn := snaps[i]
			isSelected := selectedID == sn.ID
			bg := tok.Elevated
			if isSelected {
				bg = tok.AccentSoftBg
			}
			ui.Column().Key("recovery-snap-row:"+sn.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(bg),
					style.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(sn.CreatedAt.Format("2006-01-02 15:04:05")).Style(
							style.FontSize(float32(tok.TextBody)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.Text),
							style.FontFeatures("tnum"),
						)
						ui.Text(fmt.Sprintf("%d B · %s", sn.Size, sn.RelPath)).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
							style.Ellipsis("…"),
							style.FontFeatures("tnum"),
						)
					})
					diffLbl := "对比差异"
					if isSelected {
						diffLbl = "收起差异"
					}
					components.Button(diffLbl, components.ButtonGhost).OnClick(func() {
						if recoveryPreviewSnapByDoc[relPath] == sn.ID {
							delete(recoveryPreviewSnapByDoc, relPath)
						} else {
							recoveryPreviewSnapByDoc[relPath] = sn.ID
						}
						if a.shell != nil {
							a.shell.Invalidate()
						}
					})
					components.Button("恢复此版本", components.ButtonSecondary).OnClick(func() {
						a.restoreDocSnapshotSafely(relPath, sn.ID)
						if a.shell != nil {
							a.shell.Invalidate()
						}
					})
				})
				if isSelected {
					a.renderSnapshotDiffPreview(relPath, sn.ID)
				}
			})
		}
	})
}
