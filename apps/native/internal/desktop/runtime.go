package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
)

type RuntimeView struct {
	Client            *client.RuntimeController
	Live              *client.LiveController
	Locale            string
	Back              func()
	NavigateSection   func(string)
	section           string
	search            string
	logComponent      string
	expandedComponent string
	logsExpanded      bool
	setupSource       string
	setupShowing      bool
	carousel          setupCarousel
	openGuide         func()
}

func (v *RuntimeView) msg(key string) string { return presentation.Message(v.Locale, "settings."+key) }
func (v *RuntimeView) Sidebar(c *ui.Context) {
	settingsSidebar(c, v.Locale, v.currentSection(), &v.search, v.Back, runtimeSettingsSection, func(section string) { v.section = section })
}
func (v *RuntimeView) currentSection() string {
	if runtimeSettingsSection(v.section) {
		return v.section
	}
	return "localRuntime"
}

func (v *RuntimeView) View(c *ui.Context) {
	section := v.currentSection()
	if section == "speechModels" && v.Live != nil {
		v.Live.EnsureModelStatus()
	}
	settingsPageWithHeader(c, v.Locale, section, func() {
		if section == "localRuntime" && v.Client.PanelAvailable() {
			status := v.Client.Panel.Overview
			if v.openGuide != nil && ui.Button(c, localized(v.Locale, "打开配置引导", "Open setup guide")).Disabled(v.Client.SetupSaving).Clicked() {
				v.openGuide()
			}
			ui.Text(c, v.msg(runtimeOverviewKey(status.Status))).FontSize(12).Padding(4, 10).Radius(6).Background(palette(c).Subpanel).Role(ui.RoleStatus).Busy(v.installBusy()).SingleLine()
		}
	}, func() {
		if v.Client.Error != nil {
			message := localized(v.Locale, "运行环境操作失败，请重试。", "Runtime operation failed. Please retry.")
			if v.Client.ReadError != nil {
				message = localized(v.Locale, "运行环境状态读取失败，请重试。", "Could not read runtime status. Please retry.")
			}
			ui.Row(c).FillWidth().Padding(0, 14).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, message).Grow(1).TextColor(c.Theme().Danger).Role(ui.RoleAlert).Selectable()
				if ui.Button(c, presentation.Message(v.Locale, "common.retry")).Disabled(v.Client.Busy || v.Client.Refreshing()).Clicked() {
					v.Client.Refresh()
				}
			})
		}
		panel := v.Client.Panel
		if !v.Client.PanelAvailable() {
			if v.Client.Error != nil {
				return
			}
			ui.Text(c, localized(v.Locale, "正在读取…", "Loading…")).Role(ui.RoleStatus).Busy(true)
			return
		}
		status := panel.Overview
		unsupported := status.Status == "unsupported"
		switch section {
		case "runtimeDownloads":
			settingsGroup(c, v.msg("downloadsGroup"), func() {
				settingsRow(c, v.msg("runtimeDownloadSource"), v.msg("runtimeDownloadSourceHint"), func() {
					labels := []string{v.msg("runtimeDownloadSourcePlaceholder")}
					ids := []string{""}
					selected := labels[0]
					for _, source := range panel.Sources {
						label := source.Name
						if v.Locale == "en-US" {
							label = map[string]string{"official": "Official", "nju": "Nanjing University", "tsinghua": "Tsinghua University", "aliyun": "Alibaba Cloud"}[source.ID]
							if label == "" {
								label = source.ID
							}
						}
						labels = append(labels, label)
						ids = append(ids, source.ID)
						if source.ID == panel.DownloadSource {
							selected = label
						}
					}
					if selectControl(c, &selected, labels).Width(240).Label(v.msg("runtimeDownloadSource")).Disabled(v.Client.Busy || unsupported).Changed() {
						for j, label := range labels {
							if selected == label && ids[j] != "" {
								v.Client.SelectDownloadSource(ids[j])
								break
							}
						}
					}
				})
			})
			settingsGroup(c, v.msg("installHistoryGroup"), func() { v.installLogs(c, *panel) })
		case "speechModels":
			settingsGroup(c, v.msg("runtimeModelsGroup"), func() {
				v.component(c, status.Models, panel.DownloadSource, unsupported)
				v.sourceNotice(c, panel.DownloadSource)
			})
			if v.Live != nil {
				v.liveModels(c, status.ShellReady, v.Client.Busy || v.Client.Refreshing())
			}
		default:
			settingsGroup(c, v.msg("runtimeSetupGroup"), func() {
				settingsRow(c, v.msg("managedRuntime"), v.msg("runtimeSetupHint"), func() {
					disabled := v.installBusy() || unsupported || panel.DownloadSource == ""
					label := "runtimeInstallAction"
					if status.ShellReady {
						label = "runtimeReinstallAction"
					}
					if ui.Button(c, v.msg(label)).Disabled(disabled).Clicked() {
						v.Client.InstallAll()
					}
				})
				v.sourceNotice(c, panel.DownloadSource)
			})
			settingsGroup(c, v.msg("runtimeEnvironmentGroup"), func() {
				v.component(c, status.Python, panel.DownloadSource, unsupported)
				v.component(c, status.FFmpeg, panel.DownloadSource, unsupported)
			})
		}
		settingsGroup(c, v.msg("relatedSettingsGroup"), func() {
			for _, destination := range []string{"localRuntime", "speechModels", "runtimeDownloads"} {
				if destination != section {
					settingsSectionLink(c, v.Locale, destination, true, func() { v.openSection(destination) })
				}
			}
		})
	})
}

func (v *RuntimeView) openSection(section string) {
	if v.NavigateSection != nil {
		v.NavigateSection(section)
	} else {
		v.section = section
	}
}

func (v *RuntimeView) sourceNotice(c *ui.Context, source string) {
	if source == "" {
		hint := v.msg("runtimeDownloadSourceMissingHint")
		ui.Row(c).FillWidth().Padding(8, 0).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, hint).Grow(1).FontSize(12).TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
			if ui.Button(c, v.msg("runtimeDownloadSourceRequired")).Description(hint).Clicked() {
				v.openSection("runtimeDownloads")
			}
		})
	}
}

func (v *RuntimeView) installBusy() bool {
	overview := v.Client.Panel.Overview
	return v.Client.Busy || v.Client.Refreshing() || overview.Python.Operation.Active() || overview.FFmpeg.Operation.Active() || overview.Models.Operation.Active() || v.Live != nil && (v.Live.Busy || v.Live.Preparing)
}

func (v *RuntimeView) liveModels(c *ui.Context, runtimeReady, runtimeBusy bool) {
	live := v.Live
	settingsGroup(c, v.msg("liveModelsGroup"), func() {
		hint := v.msg("liveModelsHint")
		if !runtimeReady {
			hint = v.msg("liveModelsNeedsRuntime")
		}
		settingsRow(c, v.msg("voiceModelsGroup"), hint, func() {
			if live.Preparing {
				if ui.Button(c, presentation.Message(v.Locale, "common.cancel")).Clicked() {
					live.CancelPrepare()
				}
				return
			}
			label := "liveModelsDownload"
			if live.Options.ModelReady && live.Options.TranslationReady {
				label = "liveModelsRedownload"
			}
			if ui.Button(c, v.msg(label)).Disabled(!runtimeReady || live.Busy || live.ModelStatusBusy || runtimeBusy || domain.LiveActive(live.Snapshot.Session.State)).Clicked() {
				live.Prepare()
			}
		})
		for _, model := range []struct {
			key   string
			ready bool
		}{{"liveASRModel", live.Options.ModelReady}, {"liveTranslationModels", live.Options.TranslationReady}} {
			settingsRow(c, v.msg(model.key), "", func() {
				status, busy := v.msg("runtimeResourcePending"), false
				if live.Preparing {
					status, busy = v.msg("runtimeResourceDownloading"), true
				} else if live.ModelStatusBusy || live.Busy {
					status, busy = v.msg("runtimeResourceValidating"), true
				} else if model.ready {
					status = v.msg("runtimeResourceReady")
				}
				ui.Text(c, status).FontSize(12).TextColor(runtimeLiveModelStatusColor(c, busy, model.ready)).Role(ui.RoleStatus).Busy(busy)
			})
		}
		if live.Error != nil && !live.Busy && !live.Preparing {
			ui.Text(c, v.msg("liveModelsFailed")).FillWidth().FontSize(12).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
		}
	})
}

func runtimeLiveModelStatusColor(c *ui.Context, busy, ready bool) ui.Color {
	if busy {
		return c.Theme().Accent
	}
	if ready {
		return c.Theme().Success
	}
	return c.Theme().TextMuted
}
func (v *RuntimeView) component(c *ui.Context, s domain.RuntimeComponent, source string, unsupported bool) {
	busy := v.Client.Busy || v.Client.Refreshing() || s.Operation.Active()
	unsupported = unsupported || s.Availability == "unsupported"
	name := v.msg(runtimeNameKey(s.Component))
	status := v.msg(runtimeComponentKey(s, source))
	statusColor := c.Theme().TextMuted
	if s.Operation.Kind == "failed" {
		statusColor = c.Theme().Danger
	} else if s.Operation.Active() {
		statusColor = c.Theme().Accent
	} else if s.Ready() {
		statusColor = c.Theme().Success
	}
	metadata := v.msg(runtimeNameKey(s.Component) + "Hint")
	if s.Component != "model" {
		sourceKey := "runtimeResourceManaged"
		if s.SourceName() == "system" {
			sourceKey = "runtimeResourceSystem"
		}
		metadata = v.msg(sourceKey) + " · " + metadata
	}
	ui.Column(c.Key(s.Component)).FillWidth().Children(func() {
		settingsRow(c, name, metadata, func() {
			ui.Text(c, status).MaxWidth(210).FontSize(12).TextColor(statusColor).Role(ui.RoleStatus).Busy(s.Operation.Active())
			if s.Component != "model" {
				label := name + " · " + v.msg("runtimeResourceConfigure")
				if iconButton(c, "accent", label, busy || unsupported).Expanded(v.expandedComponent == s.Component).Clicked() {
					if v.expandedComponent == s.Component {
						v.expandedComponent = ""
					} else {
						v.expandedComponent = s.Component
					}
				}
			}
			label := "runtimeResourceDownload"
			icon := "download"
			if s.Ready() {
				label = "runtimeResourceRedownload"
			}
			if s.SourceName() == "system" {
				label = "runtimeResourceDetect"
				icon = "refresh"
				if s.Ready() {
					label = "runtimeResourceDetectAgain"
				}
			}
			if iconButton(c, icon, name+" · "+v.msg(label), busy || unsupported || (s.SourceName() == "managed" && source == "")).Clicked() {
				if s.SourceName() == "system" {
					v.Client.Detect(s.Component)
				} else {
					v.Client.Install(s.Component)
				}
			}
		})
		if s.Operation.Active() {
			percent, indeterminate := runtimeProgress(s)
			ui.Row(c).FillWidth().Padding(0, 0, 10).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Children(func() { runtimeProgressBar(c, percent, status, indeterminate) })
				if !indeterminate {
					ui.Text(c, fmt.Sprintf("%.0f%%", percent)).FontSize(11).TextColor(c.Theme().TextMuted)
				}
			})
		}
		if s.Component != "model" && v.expandedComponent == s.Component {
			settingsRow(c, v.msg("runtimeResourceSource"), "", func() {
				labels := []string{v.msg("runtimeResourceManaged"), v.msg("runtimeResourceSystem")}
				selected := labels[0]
				if s.SourceName() == "system" {
					selected = labels[1]
				}
				if selectControl(c, &selected, labels).Width(200).Label(name + " " + v.msg("runtimeResourceSource")).Disabled(busy || unsupported).Changed() {
					next := "managed"
					if selected == labels[1] {
						next = "system"
					}
					v.Client.SwitchSource(s.Component, next)
				}
			})
		}
	})
}

func (v *RuntimeView) installLogs(c *ui.Context, panel domain.RuntimePanel) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		emptySummary := ""
		if !v.logsExpanded && strings.TrimSpace(panel.Logs["python"]) == "" && strings.TrimSpace(panel.Logs["ffmpeg"]) == "" && strings.TrimSpace(panel.Logs["model"]) == "" {
			emptySummary = v.msg("runtimeInstallLogEmpty")
		}
		settingsRow(c, v.msg("runtimeInstallLog"), emptySummary, func() {
			label := localized(v.Locale, "展开", "Expand")
			if v.logsExpanded {
				label = localized(v.Locale, "收起", "Collapse")
			}
			if ui.Button(c, label).Label(v.msg("runtimeInstallLog")).Description(emptySummary).Expanded(v.logsExpanded).Clicked() {
				v.logsExpanded = !v.logsExpanded
			}
		})
		if !v.logsExpanded {
			return
		}
		ui.ScrollHorizontal(c).FillWidth().MinWidth(0).Children(func() {
			segmentedControl(c, &v.logComponent, []string{"", "python", "ffmpeg", "model"},
				localized(v.Locale, "全部", "All"), v.msg(runtimeNameKey("python")), v.msg(runtimeNameKey("ffmpeg")), v.msg(runtimeNameKey("model"))).
				Label(localized(v.Locale, "日志组件", "Log component"))
		})
		text := strings.TrimSpace(panel.Logs[v.logComponent])
		if v.logComponent == "" {
			text = strings.TrimSpace(panel.InstallLog())
		}
		if text == "" {
			ui.Text(c, v.msg("runtimeInstallLogEmpty")).FillWidth().Padding(12).Background(palette(c).Panel).Radius(6).FontSize(12).TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
			return
		}
		lines := strings.Split(text, "\n")
		if len(lines) > 200 {
			lines = lines[len(lines)-200:]
		}
		for a, b := 0, len(lines)-1; a < b; a, b = a+1, b-1 {
			lines[a], lines[b] = lines[b], lines[a]
		}
		contentScroll(c).FillWidth().MaxHeight(220).Padding(12).Background(palette(c).Panel).Radius(6).Label(v.msg("runtimeInstallLog")).Children(func() {
			ui.Text(c, strings.Join(lines, "\n")).FontSize(12).FillWidth().Selectable()
		})
	})
}

func runtimeProgressBar(c *ui.Context, value float32, label string, indeterminate bool) {
	if !indeterminate {
		progressBar(c, value, label)
		return
	}
	p := palette(c)
	value = max(0, min(100, value))
	ui.Row(c).FillWidth().Height(6).Radius(3).Background(p.Separator).Label(label).Role(ui.RoleProgress).Range(0, 100, float64(value)).Busy(true).Children(func() {
		ui.Row(c).WidthPercent(value).Height(6).Radius(3).Background(c.Theme().Accent)
	})
}
func runtimeNameKey(component string) string {
	switch component {
	case "python":
		return "runtimeResourcePython"
	case "ffmpeg":
		return "runtimeResourceFfmpeg"
	default:
		return "runtimeResourceFunasr"
	}
}
func runtimeOverviewKey(status string) string {
	switch status {
	case "ready":
		return "runtimeStatusReady"
	case "system_ready":
		return "runtimeStatusSystemReady"
	case "installing":
		return "runtimeStatusInstalling"
	case "failed":
		return "runtimeStatusFailed"
	case "unsupported":
		return "runtimeStatusUnsupported"
	default:
		return "runtimeStatusMissing"
	}
}
func runtimeDescriptionKey(status string) string {
	switch status {
	case "ready":
		return "runtimeDescriptionReady"
	case "system_ready":
		return "runtimeDescriptionSystemReady"
	case "installing":
		return "runtimeDescriptionInstalling"
	case "failed":
		return "runtimeDescriptionFailed"
	default:
		return "runtimeDescriptionMissing"
	}
}
func runtimeComponentKey(s domain.RuntimeComponent, downloadSource string) string {
	switch s.Operation.Kind {
	case "waiting_for_python":
		return "runtimeResourceWaitingPython"
	case "detecting":
		return "runtimeResourceDetecting"
	case "validating":
		return "runtimeResourceValidating"
	case "downloading", "installing":
		return "runtimeResourceDownloading"
	case "failed":
		if s.SourceName() == "system" {
			return "runtimeResourceNotDetected"
		}
		return "runtimeResourceFailed"
	}
	if s.Availability == "unsupported" {
		return "runtimeStatusUnsupported"
	}
	if s.Ready() {
		if s.SourceName() == "system" {
			return "runtimeResourceSystemSelected"
		}
		return "runtimeResourceReady"
	}
	if s.SourceName() == "managed" && downloadSource == "" {
		return "runtimeDownloadSourceRequired"
	}
	if s.SourceName() == "system" {
		return "runtimeResourceNotDetected"
	}
	return "runtimeResourcePending"
}

func runtimeProgress(s domain.RuntimeComponent) (float32, bool) {
	if s.Operation.Active() {
		if s.Operation.Progress != nil {
			return float32(*s.Operation.Progress), false
		}
		return 36, true
	}
	if s.Ready() {
		return 100, false
	}
	if s.Operation.Progress != nil {
		return float32(*s.Operation.Progress), false
	}
	return 0, false
}
