package shell

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

const nousTargetPickerLayerID = "nous-target-note-picker"

// flushActiveNousDraftCheckpoint silently persists the active editor's unsaved draft
// via LiveDocument.Flush() so the user's typing remains an independent Undo step before
// an approved AI patch re-hashes and commits onto disk (FS-2026-023 D-023-2).
func (s *Shell) flushActiveNousDraftCheckpoint() error {
	if s == nil {
		return nil
	}
	fn := s.nousLiveDocProvider()
	if fn == nil {
		return nil
	}
	ld := fn()
	if ld == nil {
		return nil
	}
	if err := ld.Flush(); err != nil {
		return fmt.Errorf("自动保存当前草稿失败：%w", err)
	}
	return nil
}

// SuggestNousTargetMarkdownNotes returns prioritized editable same-project .md notes
// suitable for routing AI conclusions away from a read-only CSV/PDF/image asset page.
func (s *Shell) SuggestNousTargetMarkdownNotes(assetRelPath string) []nousadapter.TargetNoteCandidate {
	if s == nil {
		return nil
	}
	entries := make([]nousadapter.VaultFileEntry, 0, len(s.VaultFiles))
	for _, f := range s.VaultFiles {
		if f.IsAsset || f.IsTemplate {
			continue
		}
		entries = append(entries, nousadapter.VaultFileEntry{
			RelPath: f.RelPath,
			Title:   f.Title,
			Folder:  f.Folder,
			Date:    f.Date,
		})
	}
	return nousadapter.SuggestSameProjectMarkdownNotes(
		entries,
		assetRelPath,
		nil,
		s.isTemplateRelPath,
		s.IsDocumentSealed,
	)
}

func (s *Shell) validateTargetMarkdownNote(relPath string) error {
	rel := strings.TrimSpace(relPath)
	if rel == "" || !vault.IsNoteFileName(rel) {
		return ErrNousInsertReadOnlyTarget
	}
	if s.isTemplateRelPath(rel) {
		return nousadapter.ErrReadOnlyTemplateTarget
	}
	if s.IsDocumentSealed != nil && s.IsDocumentSealed(rel) {
		return nousadapter.ErrSealedDocumentTarget
	}
	return nil
}

// RouteNousInsertToMarkdownNote routes AI-generated content from a read-only CSV/PDF
// page into an explicitly selected editable .md note in one click.
// Hard-forbids non-.md files, templates, and sealed notes.
func (s *Shell) RouteNousInsertToMarkdownNote(targetRelPath, asterml string) error {
	if s == nil {
		return ErrNousInsertReadOnlyTarget
	}
	rel := strings.TrimSpace(targetRelPath)
	if err := s.validateTargetMarkdownNote(rel); err != nil {
		return err
	}
	title := fileStem(rel)
	for _, f := range s.VaultFiles {
		if strings.EqualFold(filepath.ToSlash(strings.TrimSpace(f.RelPath)), filepath.ToSlash(rel)) && strings.TrimSpace(f.Title) != "" {
			title = f.Title
			break
		}
	}
	s.OpenFileInPane("", rel, title, ModeEdit, false)
	if strings.TrimSpace(asterml) == "" {
		s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已切换到实验笔记：" + title})
		return nil
	}
	if err := s.ensureNous().InsertAsterML(asterml); err != nil {
		tone := kit.ToastWarning
		if errors.Is(err, ErrInsertPendingApproval) || errors.Is(err, ErrNousInsertReadOnlyTarget) || errors.Is(err, nousadapter.ErrReadOnlyNonNoteTarget) {
			tone = kit.ToastInfo
		}
		s.PushToast(kit.Toast{Tone: tone, Message: err.Error()})
		return err
	}
	s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已写入实验笔记：" + title})
	return nil
}

func (s *Shell) activeAssetRelPath() string {
	if s == nil {
		return ""
	}
	if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile {
		return strings.TrimSpace(tab.FilePath)
	}
	return strings.TrimSpace(s.CurrentDocRelPath)
}

func (s *Shell) openNousTargetNoteSelector(assetRelPath, pendingAsterML string) bool {
	if s == nil {
		return false
	}
	candidates := s.SuggestNousTargetMarkdownNotes(assetRelPath)
	if len(candidates) == 0 {
		return false
	}
	s.nousTargetPickerOpen = true
	s.nousTargetPickerAsset = strings.TrimSpace(assetRelPath)
	s.nousTargetPickerPayload = pendingAsterML
	s.nousTargetPickerCandidates = candidates
	s.captureModalFocusAnchor(nousTargetPickerLayerID)
	s.registerNousTargetPickerLayer()
	s.Invalidate()
	return true
}

func (s *Shell) closeNousTargetNoteSelector() {
	if s == nil {
		return
	}
	s.nousTargetPickerOpen = false
	s.nousTargetPickerAsset = ""
	s.nousTargetPickerPayload = ""
	s.nousTargetPickerCandidates = nil
	s.registerNousTargetPickerLayer()
	s.layerArbiter().RestoreFocusFor(nousTargetPickerLayerID, kit.SafeCurrentContext())
	s.Invalidate()
}

func (s *Shell) registerNousTargetPickerLayer() {
	if s == nil {
		return
	}
	s.layerArbiter().Register(LayerSpec{
		ID:            nousTargetPickerLayerID,
		Tier:          TierModalNested,
		BlocksCanvas:  true,
		BlocksTooltip: true,
		StillOpen:     func() bool { return s.nousTargetPickerOpen },
		OnDismiss: func() bool {
			if !s.nousTargetPickerOpen {
				return false
			}
			s.closeNousTargetNoteSelector()
			return true
		},
	}, s.nousTargetPickerOpen)
}

func targetReasonLabelZH(reason string) string {
	switch reason {
	case "backlink":
		return "反向链接"
	case "same_dir":
		return "同目录"
	case "same_project":
		return "同课题"
	default:
		return "实验笔记"
	}
}

func (s *Shell) renderNousTargetPickerDialog(tok theme.Tokens) {
	if s == nil {
		return
	}
	s.registerNousTargetPickerLayer()
	openSig := s.signalPool().Bool("nous-target-picker-open", &s.nousTargetPickerOpen)
	if !s.nousTargetPickerOpen {
		return
	}
	ui.Box().Key("nous-target-picker-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("选择写入的实验笔记").Style(
				style.MaxWidth(float32(tok.Spacing48)*10),
				style.Width(style.Fill),
				style.Padding(0),
				style.Gap(0),
				style.Radius(float32(tok.DialogRadius)),
				style.Overflow(style.Clip),
				theme.ModalDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing16), float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
					style.Background(tok.Surface),
				).Children(func() {
					kit.IconBox(tok, lucide.FileText(), tok.Accent)
					ui.Text("选择写入的实验笔记").Style(
						style.FontSize(float32(tok.TextSection)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.Text),
					)
					ui.Spacer()
					components.IconButton(lucide.X(), "关闭", components.ButtonGhost).OnClick(func() {
						s.closeNousTargetNoteSelector()
						openSig.Set(false)
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing16), float32(tok.Spacing20)),
					style.Gap(float32(tok.Spacing8)),
					style.Background(tok.Surface),
				).Children(func() {
					assetName := filepath.Base(s.nousTargetPickerAsset)
					if assetName == "." || assetName == "" {
						assetName = "当前只读文件"
					}
					ui.Text(assetName+" 为只读原始文件，禁止直接写入。请选择同课题的 .md 实验笔记：").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
					)
					for _, cand := range s.nousTargetPickerCandidates {
						item := cand
						label := firstNonEmptyStr(item.Title, fileStem(item.RelPath), item.RelPath)
						row := ui.ButtonBase().Key("nous-target-" + item.RelPath).Label(label).Style(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.RecessedWell),
							style.BorderWidth(1),
							style.BorderColor(tok.BorderSubtle),
							style.Hover(style.Background(tok.GhostHover)),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
						).OnClick(func() {
							payload := s.nousTargetPickerPayload
							s.closeNousTargetNoteSelector()
							openSig.Set(false)
							_ = s.RouteNousInsertToMarkdownNote(item.RelPath, payload)
						})
						row.Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								ui.Text(label).Style(
									style.FontSize(float32(tok.TextData)),
									style.FontWeight(style.Medium),
									style.TextColor(tok.Text),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
								ui.Text(item.RelPath).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
							})
							kit.Badge(targetReasonLabelZH(item.Reason), components.BadgeNeutral)
						})
					}
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing12), float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Justify(style.End),
					style.Background(tok.Surface),
				).Children(func() {
					components.Button("取消", components.ButtonGhost).OnClick(func() {
						s.closeNousTargetNoteSelector()
						openSig.Set(false)
					})
				})
			})
		})
	})
}
