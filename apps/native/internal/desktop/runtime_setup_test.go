package desktop

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
)

func TestRuntimeSetupBackdropDoesNotDismissOrReachBackground(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, size := range [][2]int{{1100, 760}, {640, 540}} {
			for _, installing := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%dx%d/installing=%t", locale, size[0], size[1], installing), func(t *testing.T) {
					callbacks := make(chan func(), 8)
					service := &runtimeInteractionService{panel: runtimeInteractionPanel(), calls: make(chan runtimeInteractionCall, 8)}
					if installing {
						service.panel.Overview.Python.Operation.Kind = "installing"
					}
					controller := client.NewRuntime(service, func(f func()) { callbacks <- f }, func() {})
					defer controller.Close()
					controller.Panel, controller.SetupOpen = &service.panel, true
					view := &RuntimeView{Client: controller, Locale: locale}
					backgroundClicks := 0
					tester := ui.NewTester(func(c *ui.Context) {
						if ui.Button(c, "Background action").Absolute().Left(8).Top(8).Width(120).Height(40).Clicked() {
							backgroundClicks++
						}
						view.Setup(c, nil)
					}, size[0], size[1])
					for _, point := range [][2]float32{{16, 16}, {float32(size[0] - 8), float32(size[1] - 8)}} {
						tester.ClickAt(point[0], point[1])
						tester.Frame()
						if !controller.SetupOpen || controller.SetupSaving || backgroundClicks != 0 {
							t.Fatal("backdrop click dismissed setup or reached the background")
						}
						if _, ok := tester.AccessByRole(ui.RoleDialog, localized(locale, "欢迎使用 Liberty", "Welcome to Liberty")); !ok {
							t.Fatal("setup dialog is no longer accessible")
						}
					}
					for range 8 {
						tester.Key(0, ui.KeyTab)
						if tester.Focused("Background action") {
							t.Fatal("keyboard focus escaped the setup dialog")
						}
					}
					select {
					case call := <-service.calls:
						t.Fatal("backdrop click invoked setup service", call)
					default:
					}
				})
			}
		}
	}
}

func TestRuntimeSetupModalActionsAndLayout(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, size := range [][2]int{{1100, 760}, {640, 540}} {
			t.Run(locale, func(t *testing.T) {
				callbacks := make(chan func(), 8)
				service := &runtimeInteractionService{panel: runtimeInteractionPanel(), calls: make(chan runtimeInteractionCall, 8)}
				service.panel.SetupRequired = true
				controller := client.NewRuntime(service, func(f func()) { callbacks <- f }, func() {})
				defer controller.Close()
				controller.Refresh()
				view := &RuntimeView{Client: controller, Locale: locale}
				tester := ui.NewTester(func(c *ui.Context) { view.Setup(c, nil) }, size[0], size[1])
				flushView(t, callbacks, tester)
				label := localized(locale, "开始下载", "Start download")
				for _, label := range []string{label, localized(locale, "稍后配置", "Set up later"), localized(locale, "模型设置", "Model settings")} {
					button, ok := tester.AccessByRole(ui.RoleButton, label)
					if !ok || button.Disabled || button.Offscreen || button.Bounds.X < 0 || button.Bounds.Y+button.Bounds.H > float32(size[1]) || button.Bounds.X+button.Bounds.W > float32(size[0]) {
						t.Fatal("setup action clipped", label, button)
					}
					captureParity(t, tester, fmt.Sprintf("runtime-setup-%s-%dx%d", locale, size[0], size[1]))
				}
				runtimeClickControl(t, tester, ui.RoleButton, label)
				flushView(t, callbacks, tester)
				if call := <-service.calls; call.operation != "setup" || call.source != "official" {
					t.Fatal("wrong setup action", call)
				}
				tester.Key(0, ui.KeyEscape)
				flushView(t, callbacks, tester)
				if call := <-service.calls; call.operation != "dismiss" || controller.SetupOpen {
					t.Fatal("escape did not dismiss guide", call)
				}
			})
		}
	}
}

func TestRuntimeSetupFailureRetryAndBackgroundDismiss(t *testing.T) {
	callbacks := make(chan func(), 8)
	service := &runtimeInteractionService{panel: runtimeInteractionPanel(), calls: make(chan runtimeInteractionCall, 8), nextError: errors.New("network failed")}
	service.panel.SetupRequired = true
	controller := client.NewRuntime(service, func(f func()) { callbacks <- f }, func() {})
	defer controller.Close()
	controller.Panel, controller.SetupOpen = &service.panel, true
	view := &RuntimeView{Client: controller, Locale: "zh-CN"}
	tester := ui.NewTester(func(c *ui.Context) { view.Setup(c, nil) }, 640, 540)
	runtimeClickControl(t, tester, ui.RoleButton, "开始下载")
	flushView(t, callbacks, tester)
	<-service.calls
	if !tester.HasText("准备未完成，请检查网络后重试；已就绪的组件会保留。") {
		t.Fatal("setup failure not visible")
	}
	service.nextError = nil
	runtimeClickControl(t, tester, ui.RoleButton, "重试准备")
	flushView(t, callbacks, tester)
	<-service.calls
	controller.Panel.Overview.Python.Operation.Kind = "installing"
	tester.Frame()
	button, ok := tester.AccessByRole(ui.RoleButton, "正在准备…")
	if !ok || !button.Disabled {
		t.Fatal("active installation can be duplicated")
	}
	runtimeClickControl(t, tester, ui.RoleButton, "在后台继续")
	flushView(t, callbacks, tester)
	if call := <-service.calls; call.operation != "dismiss" {
		t.Fatal(call)
	}
	if !controller.Panel.Overview.Python.Operation.Active() || controller.SetupOpen {
		t.Fatal("dismiss cancelled installation")
	}
}

func TestRuntimeSetupReadyFinishesWithoutAnotherDownload(t *testing.T) {
	callbacks := make(chan func(), 4)
	service := &runtimeInteractionService{panel: runtimeInteractionPanel(), calls: make(chan runtimeInteractionCall, 4)}
	for _, component := range []*domain.RuntimeComponent{&service.panel.Overview.Python, &service.panel.Overview.FFmpeg, &service.panel.Overview.Models} {
		component.Availability = "ready"
		component.Artifact = &domain.RuntimeArtifact{GenerationID: "1", Version: "synthetic"}
	}
	service.panel.Overview.Aggregate()
	controller := client.NewRuntime(service, func(f func()) { callbacks <- f }, func() {})
	defer controller.Close()
	controller.Panel, controller.SetupOpen = &service.panel, true
	view := &RuntimeView{Client: controller, Locale: "en-US"}
	tester := ui.NewTester(func(c *ui.Context) { view.Setup(c, nil) }, 640, 540)
	runtimeClickControl(t, tester, ui.RoleButton, "Get started")
	flushView(t, callbacks, tester)
	if call := <-service.calls; call.operation != "dismiss" {
		t.Fatal("ready setup started a download", call)
	}
}

func TestRuntimeSetupSelectedSourceIsADraftUntilDownload(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		t.Run(locale, func(t *testing.T) {
			callbacks := make(chan func(), 8)
			service := &runtimeInteractionService{panel: runtimeInteractionPanel(), calls: make(chan runtimeInteractionCall, 8)}
			service.panel.DownloadSource = ""
			controller := client.NewRuntime(service, func(f func()) { callbacks <- f }, func() {})
			defer controller.Close()
			controller.Panel, controller.SetupOpen = &service.panel, true
			view := &RuntimeView{Client: controller, Locale: locale}
			tester := ui.NewTester(func(c *ui.Context) { view.Setup(c, nil) }, 640, 540)
			if tester.HasText(view.msg("runtimeDownloadSourceRequired")) || !tester.HasText(view.msg("runtimeResourcePending")) {
				t.Fatal("default source and component status disagree")
			}
			runtimeClickControl(t, tester, ui.RolePopUpButton, localized(locale, "下载源", "Download source"))
			if err := tester.Click(localized(locale, "南京大学", "Nanjing University")); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
			if view.setupSource != "nju" || controller.Panel.DownloadSource != "" || tester.HasText(view.msg("runtimeDownloadSourceRequired")) {
				t.Fatal("source draft was not reflected consistently or saved early")
			}
			select {
			case call := <-service.calls:
				t.Fatal("selecting a source must not download or save", call)
			default:
			}
			runtimeClickControl(t, tester, ui.RoleButton, localized(locale, "开始下载", "Start download"))
			flushView(t, callbacks, tester)
			if call := <-service.calls; call.operation != "setup" || call.source != "nju" {
				t.Fatal("setup ignored selected source", call)
			}
		})
	}
}

func TestRuntimeSetupAppearanceAndStates(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, dark := range []bool{false, true} {
			for _, state := range []string{"initial", "installing", "failed", "ready", "unsupported", "loading"} {
				for _, size := range [][2]int{{1440, 960}, {640, 540}} {
					name := fmt.Sprintf("%s-dark=%t-%s-%dx%d", locale, dark, state, size[0], size[1])
					t.Run(name, func(t *testing.T) {
						panel := runtimeInteractionPanel()
						panel.DownloadSource = ""
						switch state {
						case "installing":
							percent := uint32(38)
							panel.Overview.Python.Operation = domain.RuntimeOperation{Kind: "downloading", Progress: &percent}
							panel.Overview.Models.Operation.Kind = "waiting_for_python"
							panel.Overview.FFmpeg.Availability = "ready"
							panel.Overview.FFmpeg.Artifact = &domain.RuntimeArtifact{GenerationID: "1"}
						case "failed":
							panel.Overview.Models.Operation.Kind = "failed"
						case "ready":
							for _, component := range []*domain.RuntimeComponent{&panel.Overview.Models, &panel.Overview.Python, &panel.Overview.FFmpeg} {
								component.Availability = "ready"
								component.Artifact = &domain.RuntimeArtifact{GenerationID: "1"}
							}
						case "unsupported":
							panel.Overview.Python.Availability = "unsupported"
						}
						panel.Overview.Aggregate()
						controller := &client.RuntimeController{Panel: &panel, SetupOpen: true}
						if state == "loading" {
							controller.Panel = nil
						}
						view := &RuntimeView{Client: controller, Locale: locale}
						dashboard := NewDashboardView(&client.DashboardController{Overview: &domain.DashboardOverview{Source: "local", Range: "7d"}}, locale)
						shell := Shell{Locale: locale, Route: "/", Source: "local", Preferences: domain.DefaultUIPreferences(), Content: dashboard.View}
						tester := ui.NewTesterWith(func(c *ui.Context) {
							if size[0] >= 1100 {
								shell.View(c)
							}
							colors := presentation.PreferenceColors(c.Theme().Dark, shell.Preferences)
							ui.Themed(c, &colors.Theme).Children(func() { view.Setup(c, nil) })
						}, size[0], size[1], ui.TesterOptions{Dark: dark})
						tester.Frame()
						dialog, ok := tester.AccessByRole(ui.RoleDialog, localized(locale, "欢迎使用 Liberty", "Welcome to Liberty"))
						if !ok || dialog.Bounds.X < 0 || dialog.Bounds.Y < 0 || dialog.Bounds.X+dialog.Bounds.W > float32(size[0]) || dialog.Bounds.Y+dialog.Bounds.H > float32(size[1]) {
							t.Fatal("dialog escaped the window", dialog)
						}
						label := localized(locale, "开始下载", "Start download")
						switch state {
						case "installing":
							label = localized(locale, "正在准备…", "Setting up…")
						case "failed":
							label = localized(locale, "重试准备", "Retry setup")
						case "ready":
							label = localized(locale, "开始使用", "Get started")
						}
						button, ok := tester.AccessByRole(ui.RoleButton, label)
						if !ok || button.Offscreen || button.Bounds.Y+button.Bounds.H > dialog.Bounds.Y+dialog.Bounds.H || button.Disabled != (state == "installing" || state == "unsupported" || state == "loading") {
							t.Fatal("main action is clipped or has the wrong availability", button)
						}
						if state == "failed" {
							message := localized(locale, "准备未完成，请检查网络后重试；已就绪的组件会保留。", "Setup did not finish. Check your connection and retry; ready components will be kept.")
							alert, ok := tester.AccessByRole(ui.RoleAlert, message)
							if !ok || alert.Offscreen || alert.Bounds.Y+alert.Bounds.H > button.Bounds.Y {
								t.Fatal("retry explanation is hidden", alert)
							}
						}
						captureParity(t, tester, "runtime-setup-"+name)
					})
				}
			}
		}
	}
}

func TestRuntimeSetupUsesWorkspaceAppearanceAndKeepsPrimaryEmphasis(t *testing.T) {
	workspace, _, _ := newWorkspaceJobs(t, "zh-CN")
	panel := runtimeInteractionPanel()
	workspace.runtime.Client.Panel = &panel
	workspace.runtime.Client.SetupOpen = true
	workspace.preferences.ThemeMode = "dark"
	workspace.preferences.AccentColor = "#7c3aed"
	tester := ui.NewTester(workspace.View, 1100, 760)
	tester.Frame()
	label := "开始下载"
	if !tester.Focused(label) {
		t.Fatal("setup main action did not receive initial keyboard focus")
	}
	for _, mode := range []string{"dark", "light"} {
		workspace.preferences.ThemeMode = mode
		for _, active := range []bool{true, false} {
			tester.SetWindowActive(active)
			tester.Frame()
			colors := presentation.PreferenceColors(false, workspace.preferences)
			button, ok := tester.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatal("setup action disappeared")
			}
			pixel := tester.Image().RGBAAt(int(button.Bounds.X+12), int(button.Bounds.Y+button.Bounds.H/2))
			if pixel.R != colors.Theme.Accent.R || pixel.G != colors.Theme.Accent.G || pixel.B != colors.Theme.Accent.B {
				t.Fatal("setup action lost the user's accent or primary emphasis", mode, active, pixel)
			}
			dialog, _ := tester.AccessByRole(ui.RoleDialog, "欢迎使用 Liberty")
			pixel = tester.Image().RGBAAt(int(dialog.Bounds.X+10), int(dialog.Bounds.Y+dialog.Bounds.H-24))
			if pixel.R != colors.Content.R || pixel.G != colors.Content.G || pixel.B != colors.Content.B {
				t.Fatal("setup did not inherit workspace appearance", mode, pixel)
			}
		}
	}
}

func TestRuntimeSetupCarouselKeepsDownloadsInPlace(t *testing.T) {
	panel := runtimeInteractionPanel()
	view := &RuntimeView{Client: &client.RuntimeController{Panel: &panel, SetupOpen: true}, Locale: "en-US"}
	tester := ui.NewTester(func(c *ui.Context) { view.Setup(c, nil) }, 640, 540)
	tester.SetWindowActive(true)
	download, ok := tester.AccessByRole(ui.RoleButton, "Start download")
	if !ok {
		t.Fatal("missing download button")
	}
	checkSlide := func(index int) {
		t.Helper()
		heading, ok := tester.AccessByRole(ui.RoleHeading, setupSlides[index].titleEn)
		if !ok || heading.Offscreen {
			t.Fatal("missing visible slide", index)
		}
		button, ok := tester.AccessByRole(ui.RoleButton, "Start download")
		if !ok || button.Bounds != download.Bounds || button.Disabled {
			t.Fatal("carousel moved or disabled download")
		}
	}
	checkSlide(0)
	tester.Advance(setupSlideInterval + time.Second)
	checkSlide(1)
	runtimeClickControl(t, tester, ui.RoleButton, "Pause slideshow")
	tester.Advance(2 * setupSlideInterval)
	checkSlide(1)
	runtimeClickControl(t, tester, ui.RoleButton, setupSlides[2].titleEn)
	tester.Frame()
	checkSlide(2)
	runtimeClickControl(t, tester, ui.RoleButton, "Resume slideshow")
	tester.Advance(setupSlideInterval + time.Second)
	checkSlide(0)
	tester.SetPreferences(ui.Preferences{ReduceMotion: true})
	tester.Advance(2 * setupSlideInterval)
	checkSlide(0)
}
