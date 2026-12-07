package shell

import (
	"fmt"
	"strings"

	"github.com/LLLin000/asterui/components"
	"github.com/LLLin000/asterui/icons/lucide"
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
	tok := theme.GetTokens(c.Theme())
	if strings.TrimSpace(s.FeedbackCategory) == "" {
		s.FeedbackCategory = "程序异常"
	}
	openSig := s.signalPool().Bool("feedback-open", &s.FeedbackOpen)
	modeSig := s.signalPool().Bool("feedback-mode", &s.FeedbackMode)
	logsSig := s.signalPool().Bool("feedback-include-logs", &s.FeedbackIncludeLogs)
	textSig := s.signalPool().String("feedback-text", &s.FeedbackText)

	if s.IsMobileLayout() {
		if s.FeedbackOpen {
			s.renderMobileFeedbackPage(tok, openSig, logsSig, textSig)
		}
		return
	}

	ui.Box().Key("feedback-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("反馈与诊断中心").Style(
				style.Width(float32(tok.Spacing48)*11.5),
				style.Padding(float32(tok.Spacing24)),
				style.Gap(float32(tok.Spacing12)),
				theme.ModalDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.LifeBuoy()).Style(style.Width(float32(tok.Spacing24)), style.Height(float32(tok.Spacing24)), style.TextColor(tok.Accent))
					ui.Text("反馈与诊断中心").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					ver := firstNonEmptyStr(s.AppVersion, "0.1.0-dev")
					kit.Badge("v"+strings.TrimPrefix(ver, "v"), components.BadgeNeutral)
				})

				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Icon(lucide.Camera()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent), style.NoShrink(true))
						ui.Text("可视化截图标注反馈模式").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						if s.FeedbackMode {
							kit.Badge("已开启", components.BadgeAccent)
						} else {
							kit.Badge("默认关闭", components.BadgeNeutral)
						}
					})
					ui.Text("支持随时开启并在界面红框截图批注、一键直传开发者（Ctrl+Shift+D），无需单独下载内测版。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.Switch(modeSig, "显示右下角悬浮反馈条").OnChange(func() {
							s.FeedbackMode = modeSig.Peek()
							s.notifySettingsChanged()
							s.Invalidate()
						})
						ui.Spacer()
						if s.OnOpenFeedbackQueue != nil {
							components.Button("反馈队列", components.ButtonSecondary).OnClick(func() {
								s.OnOpenFeedbackQueue()
							})
						}
						if s.OnStartFeedbackPick != nil {
							components.Button("立即框选截图", components.ButtonPrimary).OnClick(func() {
								s.OnStartFeedbackPick()
							})
						}
					})
				})

				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("反馈类别").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
						for _, cat := range []string{"程序异常", "安装与更新", "界面排版与显示", "功能建议"} {
							cat := cat
							variant := components.ButtonOutline
							if s.FeedbackCategory == cat {
								variant = components.ButtonPrimary
							}
							components.Button(cat, variant).OnClick(func() {
								s.FeedbackCategory = cat
								s.Invalidate()
							})
						}
					})
				})

				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("现象描述与复现步骤").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					components.TextArea(textSig).
						Placeholder("请简要描述您做了什么操作、遇到了什么报错或希望改进的体验…").
						Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2.2))
				})

				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Switch(logsSig, "附加最近脱敏运行日志与环境摘要")
				})

				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.ShieldCheck()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Success), style.NoShrink(true))
					ui.Text("隐私保护：用户名、本机用户目录与令牌均自动脱敏为 <USER_HOME> / <REDACTED_TOKEN>，诊断包绝不包含您的 .asterml 实验内容与附件。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
				})

				if s.FeedbackStatus != "" {
					ui.Text(s.FeedbackStatus).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent))
				}

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("导出脱敏诊断包 (.zip)", components.ButtonSecondary).OnClick(func() {
						if s.OnExportDiagBundle != nil {
							s.OnExportDiagBundle()
						}
					})
					components.Button("复制报告摘要", components.ButtonGhost).OnClick(func() {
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
	tok := theme.GetTokens(c.Theme())
	openSig := s.signalPool().Bool("welcome-open", &s.WelcomeOpen)
	if s.IsMobileLayout() {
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
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("欢迎使用 AsterLab").Style(
				style.Width(float32(tok.Spacing48)*12),
				style.Padding(float32(tok.Spacing24)),
				style.Gap(float32(tok.Spacing16)),
				theme.ModalDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
					ui.Image(theme.LogoParsedTriStream(tok.Dark)).Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)*0.85))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("欢迎使用 AsterLab").Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						ui.Text("本地科研实验工作台 · 所有实验档案与照片安全保存在你自己的电脑中").
							Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
					})
				})

				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("3 步快速上手（无需懂任何代码语法）：").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Text("1. 写方案：左侧管理实验档案与模板，画布像普通文档一样打字，点 + 或右键即可插入分组、孔板、计算器和计时器。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Text("2. 文字变工具：写完稀释或孵育句子后，点行尾 ✦（或按住 Alt 悬停）即可一键转为交互组件。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Text("3. 台面执行：走进实验室点右上角「实验」开启防误触，直接计时、勾待办、从 Excel 粘贴读数并自动汇总。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})

				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					card := func(key, title, desc string, badge string, primary bool, choice string) {
						bg := tok.Surface
						borderCol := tok.BorderSubtle
						if primary {
							bg = tok.SelectedRow
							borderCol = tok.BorderStrong
						}
						row := ui.Row().Key("welcome-opt-"+key).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(bg), style.BorderWidth(1), style.BorderColor(borderCol), style.Align(style.Center), style.Gap(float32(tok.Spacing12)))
						theme.ApplyTactilePress(row)
						row.Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									if badge != "" {
										components.Badge(badge)
									}
								})
								ui.Text(desc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
							btnStyle := components.ButtonSecondary
							if primary {
								btnStyle = components.ButtonPrimary
							}
							components.Button("开始", btnStyle).OnClick(func() {
								choiceHandled = true
								s.WelcomeOpen = false
								openSig.Set(false)
								if s.OnOnboardingChoice != nil {
									s.OnOnboardingChoice(choice)
								}
								s.Invalidate()
							})
						})
					}
					card("guide", "打开「新手入门指南」互动文档（推荐）", "边看边动手：内含可试玩的 12 孔板、配液计算器、计时器、快捷键与全部右键功能速查。", "5 分钟上手", true, "guide")
					card("new", "新建空白实验文档", "打开干净白纸，直接输入笔记，随时点击 + 插入步骤、孔板、计算器与数据表。", "", false, "new")
					card("demo", "体验「CCK-8 细胞活力」完整示范实验", "一键生成含分组、96 孔板、显色计时器与 OD450 汇总统计的真实示范实验。", "", false, "demo")
					card("existing", "打开电脑已有实验库文件夹", fmt.Sprintf("当前目录：%s", firstNonEmptyStr(s.VaultPathInput, "默认实验库目录")), "", false, "existing")
				})

				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("1 分钟界面区域导览", components.ButtonOutline).OnClick(func() {
						choiceHandled = true
						s.WelcomeOpen = false
						openSig.Set(false)
						if s.OnOnboardingChoice != nil {
							s.OnOnboardingChoice("tour")
						}
						s.Invalidate()
					})
					ui.Spacer()
					components.Button("稍后探索", components.ButtonGhost).OnClick(func() {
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
	ui.Overlay(func() {
		t := c.Theme()
		insets := c.SafeArea().Get()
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
				ui.Text("反馈与诊断").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				components.Button("提交", components.ButtonPrimary).Key("mb-fb-submit").Style(style.Shrink(0)).OnClick(func() {
					if s.OnSubmitFeedback != nil {
						s.OnSubmitFeedback()
					}
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Key("mb-fb-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						ui.Text("反馈类别").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
							for _, cat := range []string{"程序异常", "安装与更新", "界面排版与显示", "功能建议"} {
								cat := cat
								variant := components.ButtonOutline
								if s.FeedbackCategory == cat {
									variant = components.ButtonPrimary
								}
								components.Button(cat, variant).OnClick(func() {
									s.FeedbackCategory = cat
									s.Invalidate()
								})
							}
						})
					})

					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
						ui.Text("现象描述与复现步骤").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						components.TextArea(textSig).
							Placeholder("请简述操作路径、报错信息或建议…").
							Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2.4))
					})

					ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
						components.Switch(logsSig, "附加脱敏运行日志与环境摘要")
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							kit.IconBox(tok, lucide.ShieldCheck(), tok.Success)
							ui.Text("目录与令牌已脱敏，不含实验内容与附件。").
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
						})
					})

					if s.FeedbackStatus != "" {
						ui.Text(s.FeedbackStatus).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent))
					}

					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						components.Button("导出诊断包 (.zip)", components.ButtonSecondary).OnClick(func() {
							if s.OnExportDiagBundle != nil {
								s.OnExportDiagBundle()
							}
						})
						components.Button("复制报告摘要", components.ButtonGhost).OnClick(func() {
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
		t := c.Theme()
		insets := c.SafeArea().Get()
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
				ui.Text("欢迎使用 AsterLab").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				components.Button("稍后探索", components.ButtonGhost).Key("mb-welcome-skip").Style(style.Shrink(0)).OnClick(func() {
					choose("skip")
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Key("mb-welcome-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
						ui.Image(theme.LogoParsedTriStream(tok.Dark)).Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)*0.85))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("本地科研实验工作台").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							ui.Text("所有实验档案与照片保存在本地目录").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					})

					ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
						choices := []struct {
							key, title, desc string
							ico              *ui.SVG
							primary          bool
							choice           string
						}{
							{"guide", "新手入门指南（推荐）", "内含可交互 12 孔板、配液计算器与计时器", lucide.BookOpen(), true, "guide"},
							{"new", "新建空白实验文档", "直接开始记录步骤、试剂与数据", lucide.FilePlus(), false, "new"},
							{"demo", "体验「CCK-8」完整示范", "生成分组、96 孔板与 OD450 汇总实例", lucide.FlaskConical(), false, "demo"},
							{"existing", "打开已有实验库目录", firstNonEmptyStr(s.VaultPathInput, "默认实验库目录"), lucide.FolderOpen(), false, "existing"},
						}
						for i, ch := range choices {
							ch := ch
							if i > 0 {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
							}
							bg := tok.Surface
							if ch.primary {
								bg = tok.AccentSoftBg.Alpha(0.35)
							}
							row := ui.ButtonBase().Key("mb-welcome-opt-"+ch.key).Label(ch.title).
								Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)+t.Space(2)), style.Padding(t.Space(3), t.Space(4)), style.Background(bg), style.Justify(style.Start)).
								OnClick(func() { choose(ch.choice) })
							theme.ApplyTactilePress(row)
							row.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
									kit.IconBox(tok, ch.ico, tok.Accent)
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
										ui.Text(ch.title).
											Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
										ui.Text(ch.desc).
											Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									})
									ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								})
							})
						}
					})

					ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
						components.Button("1 分钟界面区域导览", components.ButtonOutline).OnClick(func() {
							choose("tour")
						})
					})
				})
			})
		})
	})
}
