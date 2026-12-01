package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
)

// Setup uses the same controller, installation service and status as Settings.
// Closing this modal only dismisses the guide; it does not stop downloads.
func (v *RuntimeView) Setup(c *ui.Context, configure func()) {
	controller := v.Client
	if controller == nil {
		return
	}
	if !controller.SetupOpen {
		v.setupShowing = false
		return
	}
	if !v.setupShowing {
		v.carousel = setupCarousel{}
		v.setupSource = ""
	}
	v.setupShowing = true
	title := localized(v.Locale, "欢迎使用 Liberty", "Welcome to Liberty")
	width, height := c.Size()
	availableHeight := max(float32(0), height-c.Theme().Space(10)-2) // Panel margins and border.
	// Keep the two halves balanced, allowing the download list to scroll in short windows.
	introHeight := min(float32(336), max(availableHeight*.44, availableHeight-282))
	runtimeSetupDialog(c.Key("runtime-first-use"), controller.DismissSetup, title, func() {
		ui.Column(c).Width(min(float32(552), max(float32(0), width-48))).Children(func() {
			v.setupSlides(c, title, introHeight)
			separator(c)
			const footerHeight = 12 + 38 + 18
			contentScroll(c).FillWidth().MaxHeight(max(float32(0), availableHeight-introHeight-1-footerHeight)).Children(func() {
				ui.Column(c).FillWidth().Padding(18, 24, 0).Gap(11).Children(func() {
					v.setupIntroduction(c)
					if controller.SetupError != nil {
						ui.Text(c, localized(v.Locale, "未能保存引导状态，请重试。", "Could not save setup preferences. Please retry.")).FillWidth().Role(ui.RoleAlert).TextColor(c.Theme().Danger)
					}
					if !controller.PanelAvailable() {
						ui.Text(c, localized(v.Locale, "正在检查本地模型…", "Checking local models…")).Role(ui.RoleStatus).Busy(controller.Refreshing())
						if controller.Error != nil && ui.Button(c, localized(v.Locale, "重试检查", "Retry check")).Clicked() {
							controller.Refresh()
						}
						return
					}
					panel := controller.Panel
					if panel.Overview.Status == "unsupported" {
						ui.Text(c, localized(v.Locale, "此平台暂不支持本地转写，请在设置中查看可用方式。", "Local transcription is unavailable on this platform. Review available options in Settings.")).FillWidth().Role(ui.RoleAlert)
						return
					}
					ui.Column(c).FillWidth().Radius(8).Background(palette(c).Panel).Padding(2, 12).Children(func() {
						v.setupDownloadSource(c, *panel)
						separator(c)
						for i, component := range []domain.RuntimeComponent{panel.Overview.Models, panel.Overview.Python, panel.Overview.FFmpeg} {
							if i > 0 {
								separator(c)
							}
							// The chooser is a draft until the user starts setup.
							v.setupComponent(c, component, v.setupSource)
						}
					})
				})
			})
			ready := controller.PanelAvailable() && controller.Panel.Overview.ShellReady
			busy := controller.Busy || controller.Refreshing() || controller.SetupSaving
			if controller.PanelAvailable() {
				busy = busy || setupInstalling(controller.Panel.Overview)
			}
			unsupported := controller.PanelAvailable() && controller.Panel.Overview.Status == "unsupported"
			label := localized(v.Locale, "开始下载", "Start download")
			if controller.Error != nil || controller.PanelAvailable() && controller.Panel.Overview.Status == "failed" {
				label = localized(v.Locale, "重试准备", "Retry setup")
			}
			if busy {
				label = localized(v.Locale, "正在准备…", "Setting up…")
			}
			if ready {
				label = localized(v.Locale, "开始使用", "Get started")
			}
			ui.Row(c).FillWidth().Padding(12, 24, 18).Gap(12).AlignItems(ui.Center).Children(func() {
				if setupTextButton(c, localized(v.Locale, "模型设置", "Model settings")).Disabled(controller.SetupSaving).Clicked() {
					controller.DismissSetup()
					if configure != nil {
						configure()
					}
				}
				ui.Box(c).Grow(1)
				later := localized(v.Locale, "稍后配置", "Set up later")
				if busy {
					later = localized(v.Locale, "在后台继续", "Continue in background")
				}
				if setupTextButton(c, later).TextColor(c.Theme().TextMuted).Disabled(controller.SetupSaving).Clicked() {
					controller.DismissSetup()
				}
				button := ui.PrimaryButton(c, label).Height(38).Radius(8).FontSize(14).FontWeight(600).
					AutoFocus().Disabled(busy || unsupported || !controller.PanelAvailable() || !ready && v.setupSource == "")
				// Keep the main action distinct even when the window loses focus.
				button.Border(0, ui.Transparent).Background(c.Theme().Accent).TextColor(c.Theme().AccentText)
				if button.Pressed() {
					button.Background(c.Theme().AccentPressed)
				} else if button.Hovered() {
					button.Background(c.Theme().AccentHover)
				}
				if button.Clicked() {
					if ready {
						controller.DismissSetup()
					} else {
						controller.PrepareSetup(v.setupSource)
					}
				}
			})
		})
	})
	v.setupShowing = controller.SetupOpen
}

// Keep backdrop clicks inside the modal without dismissing first-use setup.
// MyGo's modal scope still owns focus, keyboard navigation and accessibility.
func runtimeSetupDialog(c *ui.Context, dismiss func(), title string, content func()) {
	width, height := c.Size()
	theme := c.Theme()
	ui.Overlay(c, func() {
		backdrop := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Modal().Background(ui.RGBA(0, 0, 0, 0.4))
		backdrop.Clicked()
		if backdrop.OverlayShortcut(0, ui.KeyEscape) {
			dismiss()
		}
		backdrop.Children(func() {
			modalTitlebar(c)
			panel := ui.Box(c).Role(ui.RoleDialog).Label(title).
				Radius(16).Background(palette(c).Content).
				MaxWidth(width-theme.Space(10)).MaxHeight(height-theme.Space(10)).
				Border(1, theme.Border).Shadow(0, 16, 48, 0, ui.RGBA(0, 0, 0, 0.22))
			panel.Clicked()
			panel.Children(content)
		})
	})
}

func setupInstalling(status domain.RuntimeOverview) bool {
	return status.Python.Operation.Active() || status.FFmpeg.Operation.Active() || status.Models.Operation.Active()
}

func (v *RuntimeView) setupComponent(c *ui.Context, component domain.RuntimeComponent, source string) {
	name := map[string]string{
		"python": localized(v.Locale, "本地运行环境", "Local runtime"),
		"ffmpeg": localized(v.Locale, "音视频处理工具", "Audio and video tools"),
		"model":  localized(v.Locale, "语音识别与说话人", "Speech and speaker models"),
	}[component.Component]
	status := v.msg(runtimeComponentKey(component, source))
	if component.Operation.Kind == "waiting_for_python" {
		status = localized(v.Locale, "等待运行环境", "Waiting for runtime")
	} else if component.Operation.Active() && component.Operation.Progress != nil {
		status = fmt.Sprintf("%s · %d%%", status, min(100, *component.Operation.Progress))
	}
	icon := map[string]string{"python": "chip", "ffmpeg": "processing", "model": "microphone"}[component.Component]
	color := c.Theme().TextMuted
	switch {
	case component.Operation.Kind == "failed":
		color, icon = c.Theme().Danger, "close"
	case component.Operation.Active():
		color = palette(c).NavAccent
	case component.Ready():
		color, icon = palette(c).NavAccent, "checkmark"
	}
	ui.Column(c.Key(component.Component)).FillWidth().Padding(7, 0).Gap(5).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, presentation.Icon(icon)).Size(18, 18).Shrink(0).TextColor(color)
			ui.Text(c, name).Grow(1).Basis(0).FontSize(13)
			ui.Text(c, status).MaxWidth(152).FontSize(12).TextColor(color).Role(ui.RoleStatus).Busy(component.Operation.Active())
		})
		if component.Operation.Active() && component.Operation.Kind != "waiting_for_python" {
			value, indeterminate := runtimeProgress(component)
			runtimeProgressBar(c, value, name+": "+status, indeterminate)
		}
	})
}

func setupTextButton(c *ui.Context, label string) ui.Element {
	button := textButton(c, label).Height(32)
	if button.Hovered() || button.Pressed() {
		button.Background(palette(c).NavHover)
	}
	return button
}

func (v *RuntimeView) setupIntroduction(c *ui.Context) {
	title := localized(v.Locale, "下载转写模型", "Download transcription models")
	detail := localized(v.Locale, "首次下载需要联网。准备完成后即可离线转写。", "Connect to the internet for setup. Once ready, transcribe offline.")
	failed := v.Client.Error != nil
	if v.Client.PanelAvailable() {
		status := v.Client.Panel.Overview
		failed = failed || status.Status == "failed"
		if status.ShellReady {
			title = localized(v.Locale, "一切就绪，开始第一场会议", "Ready for your first meeting")
			detail = localized(v.Locale, "现在可以导入音视频或录音，生成转写和说话人结果。", "Import media or record a meeting to get transcripts and speaker labels.")
		} else if setupInstalling(status) || v.Client.Busy {
			title = localized(v.Locale, "正在为你准备…", "Getting things ready…")
			ready := 0
			for _, component := range []domain.RuntimeComponent{status.Models, status.Python, status.FFmpeg} {
				if component.Ready() {
					ready++
				}
			}
			detail = fmt.Sprintf(localized(v.Locale, "%d / 3 项已就绪。你可以在后台继续，稍后在模型设置查看进度。", "%d of 3 ready. You can continue in the background and check progress in Model settings."), ready)
		}
	}
	if failed {
		title = localized(v.Locale, "准备还差一步", "Let’s finish setup")
		detail = localized(v.Locale, "准备未完成，请检查网络后重试；已就绪的组件会保留。", "Setup did not finish. Check your connection and retry; ready components will be kept.")
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, title).FillWidth().FontSize(17).FontWeight(600).Role(ui.RoleHeading).Level(2)
		text := ui.Text(c, detail).FillWidth().FontSize(13).TextColor(c.Theme().TextMuted)
		if failed {
			text.Role(ui.RoleAlert).TextColor(c.Theme().Danger)
		}
	})
}

func (v *RuntimeView) setupDownloadSource(c *ui.Context, panel domain.RuntimePanel) {
	if v.setupSource == "" {
		v.setupSource = panel.DownloadSource
		if v.setupSource == "" {
			for _, source := range panel.Sources {
				if source.ID == "official" {
					v.setupSource = source.ID
				}
			}
		}
	}
	labels, ids, selected := []string{}, []string{}, ""
	for _, source := range panel.Sources {
		label := source.Name
		if v.Locale == "en-US" {
			label = map[string]string{"official": "Official", "nju": "Nanjing University", "tsinghua": "Tsinghua University", "aliyun": "Alibaba Cloud"}[source.ID]
			if label == "" {
				label = source.ID
			}
		}
		labels, ids = append(labels, label), append(ids, source.ID)
		if source.ID == v.setupSource {
			selected = label
		}
	}
	ui.Row(c).FillWidth().Padding(6, 0).Gap(12).AlignItems(ui.Center).Children(func() {
		label := localized(v.Locale, "下载源", "Download source")
		ui.Icon(c, presentation.Icon("download")).Size(18, 18).TextColor(c.Theme().TextMuted)
		ui.Text(c, label).Grow(1).FontSize(13)
		busy := setupInstalling(panel.Overview) || v.Client.Busy || v.Client.SetupSaving
		if selectControl(c, &selected, labels).Width(198).Height(32).Label(label).Disabled(busy).Changed() {
			for i, label := range labels {
				if label == selected {
					v.setupSource = ids[i]
				}
			}
		}
	})
}
