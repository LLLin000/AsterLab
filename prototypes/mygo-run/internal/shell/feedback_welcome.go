package shell

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

func (s *Shell) renderCrashOrWatchdogBanner(tok theme.Tokens) {
	if strings.TrimSpace(s.CrashNotice) == "" {
		return
	}
	ui.Row().Key("crash-watchdog-banner").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Background(tok.Warning.Alpha(0.10)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Icon(lucide.TriangleAlert()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Warning), style.NoShrink(true))
		ui.Text(s.CrashNotice).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
		components.Button("导出诊断包", components.ButtonSecondary).OnClick(func() {
			if s.OnExportDiagBundle != nil {
				s.OnExportDiagBundle()
			}
		})
		components.Button("反馈问题", components.ButtonPrimary).OnClick(func() {
			s.FeedbackCategory = "程序异常"
			s.FeedbackOpen = true
			s.Invalidate()
		})
		components.Button("忽略", components.ButtonGhost).OnClick(func() {
			s.CrashNotice = ""
			if s.OnDismissCrashNotice != nil {
				s.OnDismissCrashNotice()
			}
			s.Invalidate()
		})
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Warning.Alpha(0.25)))
}

func (s *Shell) renderFeedbackDialog() {
	c := ui.Current()
	tok := peekTokens(c)
	if strings.TrimSpace(s.FeedbackCategory) == "" {
		s.FeedbackCategory = "程序异常"
	}
	openSig := s.signalPool().Bool("feedback-open", &s.FeedbackOpen)
	modeSig := s.signalPool().Bool("feedback-mode", &s.FeedbackMode)
	logsSig := s.signalPool().Bool("feedback-include-logs", &s.FeedbackIncludeLogs)
	textSig := s.signalPool().String("feedback-text", &s.FeedbackText)

	if s.PeekMobileLayout() {
		if s.FeedbackOpen {
			s.renderMobileFeedbackPage(tok, openSig, logsSig, textSig)
		}
		return
	}

	ui.Box().Key("feedback-dlg").Children(func() {
		sz := c.Size().Peek()
		panelW := float32(580)
		if sz.Width > 0 && sz.Width-48 < panelW {
			panelW = max(float32(320), sz.Width-48)
		}
		panelH := float32(560)
		if sz.Height > 0 && sz.Height-64 < panelH {
			panelH = max(float32(320), sz.Height-64)
		}
		catSig := s.strChoiceSignal("feedback-cat-desktop", s.FeedbackCategory, nil)

		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("反馈与诊断中心").Style(
				style.Width(panelW),
				style.MaxWidth(panelW),
				style.MaxHeight(panelH),
				style.Padding(0),
				style.Gap(0),
				style.Overflow(style.Clip),
				theme.ModalDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				// Header
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing16), float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
					style.Background(tok.Surface),
					style.NoShrink(true),
				).Children(func() {
					kit.IconBox(tok, lucide.LifeBuoy(), tok.Accent)
					ui.Text("反馈与诊断中心").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ver := firstNonEmptyStr(s.AppVersion, "0.1.0-dev")
					kit.Badge("v"+strings.TrimPrefix(ver, "v"), components.BadgeNeutral)
					ui.Spacer()
					components.IconButton(lucide.X(), "关闭", components.ButtonGhost).OnClick(func() {
						s.FeedbackOpen = false
						openSig.Set(false)
						s.Invalidate()
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider), style.NoShrink(true))

				// Scrollable Body on Canvas
				ui.ScrollView().Key("fb-desktop-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Background(tok.Canvas)).Children(func() {
					ui.Column().Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing16), float32(tok.Spacing20)),
						style.Gap(float32(tok.Spacing12)),
					).Children(func() {
						// Inset-grouped 1-row Screenshot Mode Card
						fbModeCard := ui.Column().Style(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
							style.Radius(float32(tok.PanelRadius)),
							style.Background(tok.Surface),
							style.Gap(float32(tok.Spacing8)),
						)
						if tok.Dark {
							theme.ApplyTopLitBorder(fbModeCard, tok, 1)
						}
						fbModeCard.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								kit.IconBox(tok, lucide.Camera(), tok.Accent)
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Text("截图批注反馈").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
										if s.FeedbackMode {
											kit.Badge("已开启", components.BadgeAccent)
										}
									})
									ui.Text("框选界面批注并提交（Ctrl+Shift+D）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
								components.Switch(modeSig, "").OnChange(func() {
									s.FeedbackMode = modeSig.Peek()
									s.notifySettingsChanged()
									s.Invalidate()
								})
							})
							showPick := s.FeedbackMode && s.OnStartFeedbackPick != nil
							if s.OnOpenFeedbackQueue != nil || showPick {
								ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
									if s.OnOpenFeedbackQueue != nil {
										components.Button("反馈队列", components.ButtonSecondary).OnClick(func() {
											s.OnOpenFeedbackQueue()
										})
									}
									if showPick {
										components.Button("立即框选截图", components.ButtonSecondary).OnClick(func() {
											s.OnStartFeedbackPick()
										})
									}
								})
							}
						})

						// Category SharedPill
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("反馈类别").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
							shellSharedPill(tok, catSig, []craft.SharedPillOption[string]{
								{Value: "程序异常", Label: "程序异常"},
								{Value: "安装与更新", Label: "安装与更新"},
								{Value: "界面排版与显示", Label: "界面显示"},
								{Value: "功能建议", Label: "功能建议"},
							}, craft.SharedPillOptions{
								MatchKey:  "feedback-category-pill",
								FillWidth: true,
								Label:     "反馈类别",
							}, func(v string) {
								s.FeedbackCategory = v
							})
						})

						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("现象描述与复现步骤").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
							components.TextArea(textSig).
								Placeholder("请简要描述您做了什么操作、遇到了什么报错或希望改进的体验…").
								Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2.2))
						})

						// Inset-grouped logs & calm 1-line privacy note
						logsCard := ui.Column().Style(
							style.Width(style.Fill),
							style.Radius(float32(tok.PanelRadius)),
							style.Background(tok.Surface),
							style.Overflow(style.Clip),
						)
						if tok.Dark {
							theme.ApplyTopLitBorder(logsCard, tok, 1)
						}
						logsCard.Children(func() {
							ui.Row().Style(
								style.Width(style.Fill),
								style.MinHeight(float32(tok.Spacing48)),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
								style.Align(style.Center),
								style.Justify(style.SpaceBetween),
								style.Gap(float32(tok.Spacing12)),
							).Children(func() {
								ui.Text("附加脱敏运行日志与环境摘要").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
								components.Switch(logsSig, "")
							})
							ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							})
							ui.Row().Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
								style.Align(style.Center),
								style.Gap(float32(tok.Spacing8)),
							).Children(func() {
								ui.Icon(lucide.ShieldCheck()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Success), style.NoShrink(true))
								ui.Text("隐私保护：路径与凭据自动脱敏，不含实验内容与附件。").
									Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
							})
						})

						if s.FeedbackStatus != "" {
							ui.Text(s.FeedbackStatus).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.InfoText))
						}
					})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider), style.NoShrink(true))
				// Anchored Footer
				ui.Row().Style(
					style.Width(style.Fill),
					style.Wrap(true),
					style.Padding(float32(tok.Spacing12), float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
					style.Background(tok.Surface),
					style.NoShrink(true),
				).Children(func() {
					components.Button("导出诊断包 (.zip)", components.ButtonSecondary).OnClick(func() {
						if s.OnExportDiagBundle != nil {
							s.OnExportDiagBundle()
						}
					})
					components.Button("复制摘要", components.ButtonGhost).OnClick(func() {
						if s.OnCopyFeedbackReport != nil {
							s.OnCopyFeedbackReport()
						}
					})
					ui.Spacer()
					components.Button("关闭", components.ButtonGhost).OnClick(func() {
						s.FeedbackOpen = false
						openSig.Set(false)
						s.Invalidate()
					})
					components.Button("前往 GitHub 提交", components.ButtonPrimary).OnClick(func() {
						if s.OnSubmitFeedback != nil {
							s.OnSubmitFeedback()
						}
					})
				})
			})
		})
	})
}

func (s *Shell) renderWelcomeDialog() {
	c := ui.Current()
	tok := peekTokens(c)
	openSig := s.signalPool().Bool("welcome-open", &s.WelcomeOpen)
	if s.PeekMobileLayout() {
		if s.WelcomeOpen {
			s.renderMobileWelcomePage(tok, openSig)
		}
		return
	}
	choiceHandled := false
	ui.Watch(openSig.Get, func(isOpen, prev bool) {
		if prev && !isOpen && !choiceHandled && s.OnOnboardingChoice != nil {
			s.OnOnboardingChoice("skip")
		}
	})
	ui.Box().Key("welcome-dlg").Children(func() {
		sz := c.Size().Peek()
		panelW := float32(580)
		if sz.Width > 0 && sz.Width-48 < panelW {
			panelW = max(float32(320), sz.Width-48)
		}
		panelH := float32(560)
		if sz.Height > 0 && sz.Height-64 < panelH {
			panelH = max(float32(320), sz.Height-64)
		}
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("欢迎使用 AsterLab").Style(
				style.Width(panelW),
				style.MaxWidth(panelW),
				style.MaxHeight(panelH),
				style.Padding(0),
				style.Gap(0),
				style.Overflow(style.Clip),
				theme.ModalDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				ui.ScrollView().Key("welcome-desktop-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Background(tok.Canvas)).Children(func() {
					ui.Column().Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing24)),
						style.Gap(float32(tok.Spacing16)),
					).Children(func() {
						// Hero Logo + 1-line subtitle
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
							ui.Image(theme.LogoParsedTriStream(tok.Dark)).Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)*0.85))
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("欢迎使用 AsterLab").Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
								ui.Text("本地科研实验工作台 · 实验记录与图片保存在你自己的目录中").
									Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
							})
						})

						// 1 Inset-Grouped 4-Row Clickable List (zero box-in-box, zero wall of text)
						listCard := ui.Column().Style(
							style.Width(style.Fill),
							style.Radius(float32(tok.PanelRadius)),
							style.Background(tok.Surface),
							style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
							style.Overflow(style.Clip),
						)
						if tok.Dark {
							theme.ApplyTopLitBorder(listCard, tok, 1)
						}
						listCard.Children(func() {
							choices := []struct {
								key, title, desc, badge string
								ico                     *ui.SVG
								primary                 bool
								choice                  string
							}{
								{"guide", "新手入门指南", "边看边试玩 12 孔板、配液计算器与计时器", "推荐", lucide.BookOpen(), true, "guide"},
								{"new", "新建空白实验文档", "打开干净白纸，随时插入步骤、孔板与数据表", "", lucide.FilePlus(), false, "new"},
								{"demo", "体验 CCK-8 示范实验", "一键生成含分组、96 孔板与 OD450 汇总的实例", "", lucide.FlaskConical(), false, "demo"},
								{"existing", "打开已有实验库目录", fmt.Sprintf("当前目录：%s", firstNonEmptyStr(s.VaultPathInput, "默认实验库目录")), "", lucide.FolderOpen(), false, "existing"},
							}
							for i, ch := range choices {
								ch := ch
								if i > 0 {
									ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
										ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
									})
								}
								icoCol := tok.TextMuted
								if ch.primary {
									icoCol = tok.Accent
								}
								row := ui.ButtonBase().Key("welcome-opt-"+ch.key).Label(ch.title).Style(
									motion.TactileRowPress(),
									style.Width(style.Fill),
									style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
									style.Justify(style.Start),
									style.Align(style.Center),
									style.Gap(float32(tok.Spacing12)),
									style.Hover(style.Background(tok.GhostHover)),
									style.Pressed(style.Background(tok.GhostActive)),
								).OnClick(func() {
									choiceHandled = true
									s.WelcomeOpen = false
									openSig.Set(false)
									if s.OnOnboardingChoice != nil {
										s.OnOnboardingChoice(ch.choice)
									}
									s.Invalidate()
								})
								row.Children(func() {
									kit.IconBox(tok, ch.ico, icoCol)
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											ui.Text(ch.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
											if ch.badge != "" {
												kit.Badge(ch.badge, components.BadgeAccent)
											}
										})
										ui.Text(ch.desc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									})
									ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
								})
							}
						})
					})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider), style.NoShrink(true))
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing12), float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
					style.Background(tok.Surface),
					style.NoShrink(true),
				).Children(func() {
					components.Button("界面导览", components.ButtonGhost).OnClick(func() {
						choiceHandled = true
						s.WelcomeOpen = false
						openSig.Set(false)
						if s.OnOnboardingChoice != nil {
							s.OnOnboardingChoice("tour")
						}
						s.Invalidate()
					})
					ui.Spacer()
					components.Button("稍后", components.ButtonGhost).OnClick(func() {
						choiceHandled = true
						s.WelcomeOpen = false
						openSig.Set(false)
						if s.OnOnboardingChoice != nil {
							s.OnOnboardingChoice("skip")
						}
						s.Invalidate()
					})
				})
			})
		})
	})
}

func (s *Shell) renderMobileFeedbackPage(tok theme.Tokens, openSig, logsSig *ui.Signal[bool], textSig *ui.Signal[string]) {
	c := ui.Current()
	catSig := s.strChoiceSignal("feedback-cat-mobile", s.FeedbackCategory, nil)
	ui.Overlay(func() {
		t := peekTheme(c)
		insets := c.SafeArea().Peek()
		topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
		s.renderMobileSwipeBackContainer("mb-feedback-root", tok, func() {
			s.FeedbackOpen = false
			openSig.Set(false)
			s.Invalidate()
		}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				components.Button("取消", components.ButtonGhost).Key("mb-fb-cancel").Style(style.Shrink(0)).OnClick(func() {
					s.FeedbackOpen = false
					openSig.Set(false)
					s.Invalidate()
				})
				ui.Text("反馈与诊断").Style(style.Grow(1), style.MinWidth(0), style.TextAlign(style.Center), style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				components.Button("提交", components.ButtonPrimary).Key("mb-fb-submit").Style(style.Shrink(0)).OnClick(func() {
					if s.OnSubmitFeedback != nil {
						s.OnSubmitFeedback()
					}
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

			ui.ScrollView().Key("mb-fb-scroll").Scrollbars(false).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						ui.Text("反馈类别").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
						shellSharedPill(tok, catSig, []craft.SharedPillOption[string]{
							{Value: "程序异常", Label: "异常"},
							{Value: "安装与更新", Label: "安装"},
							{Value: "界面排版与显示", Label: "显示"},
							{Value: "功能建议", Label: "建议"},
						}, craft.SharedPillOptions{
							MatchKey:  "mb-feedback-cat-pill",
							FillWidth: true,
							Label:     "反馈类别",
						}, func(v string) {
							s.FeedbackCategory = v
						})
					})

					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
						ui.Text("现象描述与复现步骤").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
						components.TextArea(textSig).
							Placeholder("请简述操作路径、报错信息或建议…").
							Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2.4))
					})

					logsCard := ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.Overflow(style.Clip))
					if tok.Dark {
						theme.ApplyTopLitBorder(logsCard, tok, 1)
					}
					logsCard.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(t.Space(3), t.Space(4)), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(t.Space(3))).Children(func() {
							ui.Text("附加脱敏运行日志").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
							components.Switch(logsSig, "")
						})
						ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						})
						ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							kit.IconBox(tok, lucide.ShieldCheck(), tok.Success)
							ui.Text("隐私保护：路径与凭据自动脱敏，不含实验内容与附件。").
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
						})
					})

					if s.FeedbackStatus != "" {
						ui.Text(s.FeedbackStatus).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.InfoText))
					}

					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						components.Button("导出诊断包 (.zip)", components.ButtonSecondary).OnClick(func() {
							if s.OnExportDiagBundle != nil {
								s.OnExportDiagBundle()
							}
						})
						components.Button("复制摘要", components.ButtonGhost).OnClick(func() {
							if s.OnCopyFeedbackReport != nil {
								s.OnCopyFeedbackReport()
							}
						})
					})
				})
			})
		})
	})
}

func (s *Shell) renderMobileWelcomePage(tok theme.Tokens, openSig *ui.Signal[bool]) {
	c := ui.Current()
	ui.Overlay(func() {
		t := peekTheme(c)
		insets := c.SafeArea().Peek()
		topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
		choose := func(choice string) {
			s.WelcomeOpen = false
			openSig.Set(false)
			if s.OnOnboardingChoice != nil {
				s.OnOnboardingChoice(choice)
			}
			s.Invalidate()
		}
		s.renderMobileSwipeBackContainer("mb-welcome-root", tok, func() {
			choose("skip")
		}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				ui.Text("欢迎使用 AsterLab").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				components.Button("稍后", components.ButtonGhost).Key("mb-welcome-skip").Style(style.MinHeight(t.Space(11)), style.Shrink(0)).OnClick(func() {
					choose("skip")
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

			ui.ScrollView().Key("mb-welcome-scroll").Scrollbars(false).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
						ui.Image(theme.LogoParsedTriStream(tok.Dark)).Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)*0.85))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("本地科研实验工作台").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							ui.Text("所有实验档案与照片保存在本地目录").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					})

					welcomeCard := ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.Overflow(style.Clip))
					if tok.Dark {
						theme.ApplyTopLitBorder(welcomeCard, tok, 1)
					}
					welcomeCard.Children(func() {
						choices := []struct {
							key, title, desc, badge string
							ico                     *ui.SVG
							primary                 bool
							choice                  string
						}{
							{"guide", "新手入门指南", "内含可交互 12 孔板、配液计算器与计时器", "推荐", lucide.BookOpen(), true, "guide"},
							{"new", "新建空白实验文档", "直接开始记录步骤、试剂与数据", "", lucide.FilePlus(), false, "new"},
							{"demo", "体验 CCK-8 示范实验", "生成分组、96 孔板与 OD450 汇总实例", "", lucide.FlaskConical(), false, "demo"},
							{"existing", "打开已有实验库目录", firstNonEmptyStr(s.VaultPathInput, "默认实验库目录"), "", lucide.FolderOpen(), false, "existing"},
						}
						for i, ch := range choices {
							ch := ch
							if i > 0 {
								ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing16))).Children(func() {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								})
							}
							icoCol := tok.TextMuted
							if ch.primary {
								icoCol = tok.Accent
							}
							row := ui.ButtonBase().Key("mb-welcome-opt-"+ch.key).Label(ch.title).
								Style(motion.TactileRowPress(), style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)+t.Space(2)), style.Padding(t.Space(3), t.Space(4)), style.Hover(style.Background(tok.GhostHover)), style.Pressed(style.Background(tok.GhostActive)), style.Justify(style.Start)).
								OnClick(func() { choose(ch.choice) })
							row.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
									kit.IconBox(tok, ch.ico, icoCol)
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
										ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
											ui.Text(ch.title).
												Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
											if ch.badge != "" {
												kit.Badge(ch.badge, components.BadgeAccent)
											}
										})
										ui.Text(ch.desc).
											Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									})
									ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								})
							})
						}
					})

					ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
						components.Button("界面导览", components.ButtonGhost).Style(style.MinHeight(t.Space(11))).OnClick(func() {
							choose("tour")
						})
					})
				})
			})
		})
	})
}
