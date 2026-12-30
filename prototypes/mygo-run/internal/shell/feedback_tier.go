package shell

import (
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// ErrorFeedbackTier classifies workspace errors under the two-tier restrained
// feedback model (FS-2026-022 / SCI-005.2): no scary red banners in main workspace.
type ErrorFeedbackTier int

const (
	FeedbackTierNone ErrorFeedbackTier = iota
	// FeedbackTierToast routes transient/retryable errors to the restrained top-right toast.
	FeedbackTierToast
	// FeedbackTierBlocking routes persistent/blocking errors to a calm neutral modal dialog.
	FeedbackTierBlocking
)

const blockingErrorLayerID = "blocking-error-dialog"

// ClassifyErrorFeedback classifies a raw error string into either transient toast
// (Tier 1) or persistent blocking neutral modal (Tier 2).
func ClassifyErrorFeedback(msg string) ErrorFeedbackTier {
	raw := strings.TrimSpace(msg)
	if raw == "" {
		return FeedbackTierNone
	}
	lower := strings.ToLower(raw)
	blockingKeywords := []string{
		"permission denied",
		"access is denied",
		"access denied",
		"disk full",
		"no space left",
		"read-only",
		"readonly",
		"corrupt",
		"manifest rollback",
		"tamper",
		"worm",
		"device revoked",
		"权限",
		"无权限",
		"拒绝访问",
		"磁盘已满",
		"空间不足",
		"只读",
		"无法写入",
		"已封存",
		"防篡改",
		"回滚",
		"损坏",
		"吊销",
		"撤销配对",
	}
	for _, kw := range blockingKeywords {
		if strings.Contains(lower, kw) {
			return FeedbackTierBlocking
		}
	}
	return FeedbackTierToast
}

// FormatFeedbackErrorZH converts a raw error message into a restrained Chinese
// summary (with draft-safety reassurance for blocking errors) plus technical detail.
func FormatFeedbackErrorZH(raw string) (summary string, detail string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	detail = trimmed
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "permission") || strings.Contains(lower, "access is denied") || strings.Contains(lower, "access denied") || strings.Contains(lower, "权限") || strings.Contains(lower, "拒绝访问"):
		return "目标目录暂无写入权限，无法保存更改", detail
	case strings.Contains(lower, "disk full") || strings.Contains(lower, "no space") || strings.Contains(lower, "磁盘已满") || strings.Contains(lower, "空间不足"):
		return "磁盘空间不足，无法完成保存", detail
	case strings.Contains(lower, "read-only") || strings.Contains(lower, "readonly") || strings.Contains(lower, "只读"):
		return "目标文件为只读状态，无法直接写入", detail
	case strings.Contains(lower, "已封存") || strings.Contains(lower, "worm"):
		return "当前实验笔记已封存锁定，无法继续写入", detail
	case strings.Contains(lower, "tamper") || strings.Contains(lower, "rollback") || strings.Contains(lower, "防篡改") || strings.Contains(lower, "回滚"):
		return "检测到本地记录校验异常，已暂停自动写入以保护数据", detail
	case strings.Contains(lower, "corrupt") || strings.Contains(lower, "损坏"):
		return "文件结构校验失败，已暂停覆盖写入", detail
	default:
		// Strip internal "未保存 · " prefix if callers already included it.
		clean := strings.TrimPrefix(trimmed, "未保存 · ")
		clean = strings.TrimSpace(clean)
		if clean == "" {
			clean = "操作暂时未能完成，请稍后重试"
		}
		return clean, detail
	}
}

// ClearShellError clears both the raw Error field and any active blocking error modal.
func (s *Shell) ClearShellError() {
	if s == nil {
		return
	}
	s.Error = ""
	s.lastRoutedError = ""
	s.blockingErrorOpen = false
	s.blockingErrorSummary = ""
	s.blockingErrorDetail = ""
	s.blockingErrorDetailExpanded = false
	s.registerBlockingErrorLayer()
	s.layerArbiter().RestoreFocusFor(blockingErrorLayerID, kit.SafeCurrentContext())
	s.Invalidate()
}

// RouteShellError routes a workspace error immediately into Tier 1 (restrained top-right
// toast) or Tier 2 (calm neutral blocking modal dialog) with zero red workspace banners.
func (s *Shell) RouteShellError(raw string) ErrorFeedbackTier {
	if s == nil {
		return FeedbackTierNone
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		s.lastRoutedError = ""
		if s.blockingErrorOpen {
			s.blockingErrorOpen = false
			s.blockingErrorSummary = ""
			s.blockingErrorDetail = ""
			s.blockingErrorDetailExpanded = false
			s.registerBlockingErrorLayer()
	s.layerArbiter().RestoreFocusFor(blockingErrorLayerID, kit.SafeCurrentContext())
		}
		return FeedbackTierNone
	}
	tier := ClassifyErrorFeedback(trimmed)
	summary, detail := FormatFeedbackErrorZH(trimmed)
	s.lastRoutedError = trimmed
	switch tier {
	case FeedbackTierBlocking:
		s.blockingErrorOpen = true
		s.blockingErrorSummary = summary
		s.blockingErrorDetail = detail
		s.blockingErrorDetailExpanded = false
		s.captureModalFocusAnchor(blockingErrorLayerID)
		s.registerBlockingErrorLayer()
	case FeedbackTierToast:
		s.blockingErrorOpen = false
		s.PushToast(kit.Toast{
			Tone:    kit.ToastWarning,
			Message: summary,
		})
	}
	return tier
}

// SyncPendingShellError observes s.Error and routes newly set values into the
// two-tier feedback system exactly once per distinct error string.
func (s *Shell) SyncPendingShellError() {
	if s == nil {
		return
	}
	trimmed := strings.TrimSpace(s.Error)
	if trimmed == "" {
		if s.lastRoutedError != "" || s.blockingErrorOpen {
			s.lastRoutedError = ""
			s.blockingErrorOpen = false
			s.blockingErrorSummary = ""
			s.blockingErrorDetail = ""
			s.blockingErrorDetailExpanded = false
			s.registerBlockingErrorLayer()
	s.layerArbiter().RestoreFocusFor(blockingErrorLayerID, kit.SafeCurrentContext())
		}
		return
	}
	if trimmed == s.lastRoutedError {
		return
	}
	tier := ClassifyErrorFeedback(trimmed)
	summary, detail := FormatFeedbackErrorZH(trimmed)
	s.lastRoutedError = trimmed
	if tier == FeedbackTierBlocking {
		s.blockingErrorOpen = true
		s.blockingErrorSummary = summary
		s.blockingErrorDetail = detail
		s.blockingErrorDetailExpanded = false
		s.captureModalFocusAnchor(blockingErrorLayerID)
		s.registerBlockingErrorLayer()
		return
	}
	s.blockingErrorOpen = false
	s.PushToast(kit.Toast{
		Tone:    kit.ToastWarning,
		Message: summary,
	})
}

func (s *Shell) registerBlockingErrorLayer() {
	if s == nil {
		return
	}
	s.layerArbiter().Register(LayerSpec{
		ID:            blockingErrorLayerID,
		Tier:          TierModalNested,
		BlocksCanvas:  true,
		BlocksTooltip: true,
		StillOpen:     func() bool { return s.blockingErrorOpen },
		OnDismiss: func() bool {
			if !s.blockingErrorOpen {
				return false
			}
			s.ClearShellError()
			return true
		},
	}, s.blockingErrorOpen)
}

func (s *Shell) ensureToastInsetSig() *ui.Signal[float32] {
	if s.toastInsetSig == nil {
		s.toastInsetSig = ui.NewSignal(float32(0))
	}
	return s.toastInsetSig
}

// ToastRightInset computes the dynamic right inset for top-right restrained toasts
// so notices never overlap an open right drawer or the floating PrepPad (FS-2026-022 G-022-2).
func (s *Shell) ToastRightInset() float32 {
	if s == nil {
		return 0
	}
	const gap = float32(8)
	const prepPadMaxW = float32(332)
	const prepPadBaseInset = float32(16)

	var inset float32
	if s.RightOpen {
		if rw := s.RightDrawerWidth(); rw > 0 {
			inset = rw + gap
		}
	}
	if s.PrepPadOpen {
		padRight := prepPadBaseInset
		if s.RightOpen {
			if rw := s.RightDrawerWidth(); rw > 0 {
				padRight = rw + prepPadBaseInset
			}
		}
		if padSpan := padRight + prepPadMaxW + gap; padSpan > inset {
			inset = padSpan
		}
	}
	return inset
}

// SyncToastRightInset updates the reactive toast inset signal without remounting
// the editor subtree.
func (s *Shell) SyncToastRightInset() {
	if s == nil || s.toastInsetSig == nil {
		return
	}
	next := s.ToastRightInset()
	if s.toastInsetSig.Peek() == next {
		return
	}
	if c := kit.SafeCurrentContext(); c != nil {
		sig := s.toastInsetSig
		c.Post(func() {
			if sig.Peek() != next {
				sig.Set(next)
			}
		})
		return
	}
	s.toastInsetSig.Set(next)
}

// renderBlockingErrorDialog renders the calm neutral modal for persistent/blocking
// workspace errors (Tier 2). Zero red banners, single primary CTA, collapsible details.
func (s *Shell) renderBlockingErrorDialog(tok theme.Tokens) {
	if s == nil {
		return
	}
	s.registerBlockingErrorLayer()
	openSig := s.signalPool().Bool("blocking-error-open", &s.blockingErrorOpen)
	if !s.blockingErrorOpen {
		return
	}
	ui.Box().Key("blocking-error-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("保存与写入提示").Style(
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
					kit.IconBox(tok, lucide.Info(), tok.TextMuted)
					ui.Text("未保存 · 无法完成写入").Style(
						style.FontSize(float32(tok.TextSection)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.Text),
					)
					ui.Spacer()
					components.IconButton(lucide.X(), "关闭", components.ButtonGhost).OnClick(func() {
						s.ClearShellError()
						openSig.Set(false)
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing16), float32(tok.Spacing20)),
					style.Gap(float32(tok.Spacing12)),
					style.Background(tok.Surface),
				).Children(func() {
					ui.Text(s.blockingErrorSummary).Style(
						style.FontSize(float32(tok.TextBody)),
						style.TextColor(tok.Text),
					)
					ui.Text("当前内存草稿完好未丢失。请检查目标目录权限、磁盘空间或文件锁定状态后再重试保存。").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
					)
					if s.blockingErrorDetail != "" && s.blockingErrorDetail != s.blockingErrorSummary {
						toggleLbl := "技术详情 ▸"
						if s.blockingErrorDetailExpanded {
							toggleLbl = "技术详情 ▾"
						}
						components.Button(toggleLbl, components.ButtonGhost).OnClick(func() {
							s.blockingErrorDetailExpanded = !s.blockingErrorDetailExpanded
							s.Invalidate()
						})
						if s.blockingErrorDetailExpanded {
							ui.Box().Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.RecessedWell),
								style.BorderWidth(1),
								style.BorderColor(tok.BorderSubtle),
							).Children(func() {
								ui.Text(s.blockingErrorDetail).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
								)
							})
						}
					}
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing12), float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Justify(style.End),
					style.Gap(float32(tok.Spacing8)),
					style.Background(tok.Surface),
				).Children(func() {
					if s.OnRetryError != nil {
						components.Button("重试", components.ButtonSecondary).OnClick(func() {
							retry := s.OnRetryError
							s.ClearShellError()
							openSig.Set(false)
							retry()
						})
					}
					components.Button("知道了", components.ButtonPrimary).OnClick(func() {
						s.ClearShellError()
						openSig.Set(false)
					})
				})
			})
		})
	})
}
