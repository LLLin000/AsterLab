package shell

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

func (s *Shell) renderCrashOrWatchdogBanner(tok theme.Tokens) {
	if strings.TrimSpace(s.CrashNotice) == "" {
		return
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Warning.Alpha(0.10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("crash-watchdog-banner").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Background(tok.Warning.Alpha(0.10)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(lucide.TriangleAlert()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Warning), style.NoShrink(true))
		components.Text(s.CrashNotice).FontSize(float32(tok.TextData)).TextColor(tok.Text).Grow(1).MinWidth(0)
		if components.Button("导出诊断包", components.ButtonSecondary).Clicked() && s.OnExportDiagBundle != nil {
			s.OnExportDiagBundle()
		}
		if components.Button("反馈问题", components.ButtonPrimary).Clicked() {
			s.FeedbackCategory = "程序异常"
			s.FeedbackOpen = true
		}
		if components.Button("忽略", components.ButtonGhost).Clicked() {
			s.CrashNotice = ""
			if s.OnDismissCrashNotice != nil {
				s.OnDismissCrashNotice()
			}
		}
	})
	// TODO(mygo 1.0): .Background(tok.Warning.Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Warning.Alpha(0.25)))
}

func (s *Shell) renderFeedbackDialog() {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.FeedbackOpen {
		ui.Box().Key("feedback-dlg").Children(func() {
			components.Dialog(&s.FeedbackOpen, components.DialogOptions{Label: "反馈与诊断中心"}, nil)
		})
		return
	}
	tok := theme.GetTokens(c.Theme())
	if strings.TrimSpace(s.FeedbackCategory) == "" {
		s.FeedbackCategory = "程序异常"
	}
	if s.IsMobileLayout() {
		s.renderMobileFeedbackPage(tok)
		return
	}
	open := s.FeedbackOpen
	ui.Box().Key("feedback-dlg").Children(func() {
		components.Dialog(&open, components.DialogOptions{Label: "反馈与诊断中心"}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 11.5).Padding(float32(tok.Spacing24)).Gap(float32(tok.Spacing12)).
				Transition(theme.ModalDialogTransition())
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.LifeBuoy()).Size(float32(tok.Spacing24), float32(tok.Spacing24)).Style(style.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("反馈与诊断中心").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					ver := firstNonEmptyStr(s.AppVersion, "0.1.0-dev")
					kit.Badge("v"+strings.TrimPrefix(ver, "v"), components.BadgeOptions{Tone: components.BadgeNeutral})
				})

				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Camera()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent), style.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("可视化截图标注反馈模式").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						if s.FeedbackMode {
							kit.Badge("已开启", components.BadgeOptions{Tone: components.BadgeAccent})
						} else {
							kit.Badge("默认关闭", components.BadgeOptions{Tone: components.BadgeNeutral})
						}
					})
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("支持随时开启并在界面红框截图批注、一键直传开发者（Ctrl+Shift+D），无需单独下载内测版。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						if components.Switch(&s.FeedbackMode, "显示右下角悬浮反馈条", components.SwitchOptions{}).Changed() {
							s.notifySettingsChanged()
						}
						ui.Spacer()
						if s.OnOpenFeedbackQueue != nil {
							if components.Button("反馈队列", components.ButtonSecondary).Clicked() {
								s.OnOpenFeedbackQueue()
							}
						}
						if s.OnStartFeedbackPick != nil {
							if components.Button("立即框选截图", components.ButtonPrimary).Clicked() {
								s.OnStartFeedbackPick()
							}
						}
					})
				})

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("反馈类别").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
						for _, cat := range []string{"程序异常", "安装与更新", "界面排版与显示", "功能建议"} {
							cat := cat
							variant := components.ButtonOutline
							if s.FeedbackCategory == cat {
								variant = components.ButtonPrimary
							}
							if components.Button(cat, variant).Clicked() {
								s.FeedbackCategory = cat
							}
						}
					})
				})

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("现象描述与复现步骤").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					components.TextBox(&s.FeedbackText, components.TextBoxOptions{Multiline: true}).
						Placeholder("请简要描述您做了什么操作、遇到了什么报错或希望改进的体验…").
						Height(float32(tok.Spacing48) * 2.2)
				})

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Switch(&s.FeedbackIncludeLogs, "附加最近脱敏运行日志与环境摘要", components.SwitchOptions{})
				})

				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.ShieldCheck()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Success), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("隐私保护：用户名、本机用户目录与令牌均自动脱敏为 <USER_HOME> / <REDACTED_TOKEN>，诊断包绝不包含您的 .asterml 实验内容与附件。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if s.FeedbackStatus != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s.FeedbackStatus).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent))
				}

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button("导出脱敏诊断包 (.zip)", components.ButtonSecondary).Clicked() && s.OnExportDiagBundle != nil {
						s.OnExportDiagBundle()
					}
					if components.Button("复制报告摘要", components.ButtonGhost).Clicked() && s.OnCopyFeedbackReport != nil {
						s.OnCopyFeedbackReport()
					}
					ui.Spacer()
					if components.Button("关闭", components.ButtonGhost).Clicked() {
						open = false
					}
					if components.Button("前往 GitHub 提交", components.ButtonPrimary).Clicked() && s.OnSubmitFeedback != nil {
						s.OnSubmitFeedback()
					}
				})
			})
		})
	})
	s.FeedbackOpen = open
}

func (s *Shell) renderWelcomeDialog() {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.WelcomeOpen {
		ui.Box().Key("welcome-dlg").Children(func() {
			components.Dialog(&s.WelcomeOpen, components.DialogOptions{Label: "欢迎使用 AsterLab"}, nil)
		})
		return
	}
	tok := theme.GetTokens(c.Theme())
	if s.IsMobileLayout() {
		s.renderMobileWelcomePage(tok)
		return
	}
	open := s.WelcomeOpen
	choiceHandled := false
	ui.Box().Key("welcome-dlg").Children(func() {
		components.Dialog(&open, components.DialogOptions{Label: "欢迎使用 AsterLab"}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 12).Padding(float32(tok.Spacing24)).Gap(float32(tok.Spacing16)).
				Transition(theme.ModalDialogTransition())
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(float32(tok.Spacing48) * 0.85) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Image(theme.LogoParsedTriStream(tok.Dark)).Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)*0.85))
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("欢迎使用 AsterLab").Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("本地科研实验工作台 · 所有实验档案与照片安全保存在你自己的电脑中").
							Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
					})
				})

				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(tok.InnerDialogRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("3 步快速上手（无需懂任何代码语法）：").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("1. 写方案：左侧管理实验档案与模板，画布像普通文档一样打字，点 + 或右键即可插入分组、孔板、计算器和计时器。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("2. 文字变工具：写完稀释或孵育句子后，点行尾 ✦（或按住 Alt 悬停）即可一键转为交互组件。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("3. 台面执行：走进实验室点右上角「实验」开启防误触，直接计时、勾待办、从 Excel 粘贴读数并自动汇总。").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					card := func(key, title, desc string, badge string, primary bool, choice string) {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(tok.InnerDialogRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						row := ui.Row().Key("welcome-opt-"+key).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing12)))
						if primary {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							row.Border(1, tok.BorderStrong).Background(tok.SelectedRow)
						}
						theme.ApplyTactilePress(row)
						row.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									if badge != "" {
										components.Badge(badge)
									}
								})
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(desc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
							btnStyle := components.ButtonSecondary
							if primary {
								btnStyle = components.ButtonPrimary
							}
							if components.Button("开始", btnStyle).Clicked() {
								open = false
								choiceHandled = true
								if s.OnOnboardingChoice != nil {
									s.OnOnboardingChoice(choice)
								}
							}
						})
					}
					card("guide", "打开「新手入门指南」互动文档（推荐）", "边看边动手：内含可试玩的 12 孔板、配液计算器、计时器、快捷键与全部右键功能速查。", "5 分钟上手", true, "guide")
					card("new", "新建空白实验文档", "打开干净白纸，直接输入笔记，随时点击 + 插入步骤、孔板、计算器与数据表。", "", false, "new")
					card("demo", "体验「CCK-8 细胞活力」完整示范实验", "一键生成含分组、96 孔板、显色计时器与 OD450 汇总统计的真实示范实验。", "", false, "demo")
					card("existing", "打开电脑已有实验库文件夹", fmt.Sprintf("当前目录：%s", firstNonEmptyStr(s.VaultPathInput, "默认实验库目录")), "", false, "existing")
				})

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button("1 分钟界面区域导览", components.ButtonOutline).Clicked() {
						open = false
						choiceHandled = true
						if s.OnOnboardingChoice != nil {
							s.OnOnboardingChoice("tour")
						}
					}
					ui.Spacer()
					if components.Button("稍后探索", components.ButtonGhost).Clicked() {
						open = false
						choiceHandled = true
						if s.OnOnboardingChoice != nil {
							s.OnOnboardingChoice("skip")
						}
					}
				})
			})
		})
	})
	if !open && !choiceHandled && s.WelcomeOpen && s.OnOnboardingChoice != nil {
		s.OnOnboardingChoice("skip")
	}
	s.WelcomeOpen = open
}

func (s *Shell) renderMobileFeedbackPage(tok theme.Tokens) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		s.renderMobileSwipeBackContainer("mb-feedback-root", tok, func() {
			s.FeedbackOpen = false
		}, func() {
			// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.Button(c.Key("mb-fb-cancel"), "取消", components.ButtonGhost).Shrink(0).Clicked() {
					s.FeedbackOpen = false
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("反馈与诊断").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				if components.Button(c.Key("mb-fb-submit"), "提交", components.ButtonPrimary).Shrink(0).Clicked() && s.OnSubmitFeedback != nil {
					s.OnSubmitFeedback()
				}
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Key("mb-fb-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("反馈类别").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
							for _, cat := range []string{"程序异常", "安装与更新", "界面排版与显示", "功能建议"} {
								cat := cat
								variant := components.ButtonOutline
								if s.FeedbackCategory == cat {
									variant = components.ButtonPrimary
								}
								if components.Button(cat, variant).Clicked() {
									s.FeedbackCategory = cat
								}
							}
						})
					})

					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("现象描述与复现步骤").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						components.TextBox(&s.FeedbackText, components.TextBoxOptions{Multiline: true}).
							Placeholder("请简述操作路径、报错信息或建议…").
							FillWidth().Height(float32(tok.Spacing48) * 2.4)
					})

					// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
						components.Switch(&s.FeedbackIncludeLogs, "附加脱敏运行日志与环境摘要", components.SwitchOptions{})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							kit.IconBox(tok, lucide.ShieldCheck(), tok.Success)
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("目录与令牌已脱敏，不含实验内容与附件。").
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
						})
					})

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if s.FeedbackStatus != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(s.FeedbackStatus).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent))
					}

					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						if components.Button("导出诊断包 (.zip)", components.ButtonSecondary).Clicked() && s.OnExportDiagBundle != nil {
							s.OnExportDiagBundle()
						}
						if components.Button("复制报告摘要", components.ButtonGhost).Clicked() && s.OnCopyFeedbackReport != nil {
							s.OnCopyFeedbackReport()
						}
					})
				})
			})
		})
	})
}

func (s *Shell) renderMobileWelcomePage(tok theme.Tokens) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		choose := func(choice string) {
			s.WelcomeOpen = false
			if s.OnOnboardingChoice != nil {
				s.OnOnboardingChoice(choice)
			}
		}
		s.renderMobileSwipeBackContainer("mb-welcome-root", tok, func() {
			choose("skip")
		}, func() {
			// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("欢迎使用 AsterLab").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.Button(c.Key("mb-welcome-skip"), "稍后探索", components.ButtonGhost).Shrink(0).Clicked() {
					choose("skip")
				}
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Key("mb-welcome-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(4))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(float32(tok.Spacing48) * 0.85) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Image(theme.LogoParsedTriStream(tok.Dark)).Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)*0.85))
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("本地科研实验工作台").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("所有实验档案与照片保存在本地目录").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					})

					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
						// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						for i, ch := range choices {
							ch := ch
							if i > 0 {
								// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
							}
							bg := tok.Surface
							if ch.primary {
								bg = tok.AccentSoftBg.Alpha(0.35)
							}
							// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48) + t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							row := ui.ButtonBase().Key("mb-welcome-opt-"+ch.key).Label(ch.title).
								Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)+t.Space(2)), style.Padding(t.Space(3), t.Space(4)), style.Background(bg), style.Justify(style.Start)).
								OnClick(func() { choose(ch.choice) })
							theme.ApplyTactilePress(row)
							row.Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
									kit.IconBox(tok, ch.ico, tok.Accent)
									// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(ch.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(ch.desc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.ChevronRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted))
								})
							})
						}
					})

					ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
						if components.Button("1 分钟界面区域导览", components.ButtonOutline).Clicked() {
							choose("tour")
						}
					})
				})
			})
		})
	})
}
