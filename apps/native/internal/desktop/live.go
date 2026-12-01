package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
	"liberty.local/liberty/internal/infrastructure/fileout"
)

type LiveView struct {
	Client           *client.LiveController
	Locale           string
	OpenSettings     func()
	ConfirmDelete    func()
	list             ui.ListState
	listSession      string
	feed             ui.ListState
	feedSession      string
	editing          *domain.LiveSegment
	mode             string
	historyOpen      bool
	historyPanel     ui.Handle
	mainSplitPercent float32
	settingsOpen     bool
	avatar           liveAvatar
}

func (v *LiveView) text(zh, en string) string { return localized(v.Locale, zh, en) }
func liveStatus(locale, state string) string {
	values := map[string][2]string{"preparing": {"正在加载模型", "Preparing model"}, "listening": {"正在收听", "Listening"}, "paused": {"已暂停", "Paused"}, "stopping": {"正在结束与保存", "Finishing and saving"}, "completed": {"已结束", "Completed"}, "failed": {"会话未完成", "Session failed"}, "interrupted": {"会话已中断", "Interrupted"}}
	if value, ok := values[state]; ok {
		return localized(locale, value[0], value[1])
	}
	return localized(locale, "准备就绪", "Ready")
}
func liveError(locale string, err error, code string) string {
	if errors.Is(err, domain.ErrLiveBusy) {
		return localized(locale, "请先结束当前实时会话，或等待文件转写完成。", "Finish the current live session or wait for file transcription to complete.")
	}
	if errors.Is(err, domain.ErrConflict) {
		return localized(locale, "字幕已被更新，请重新打开片段再编辑。", "This caption changed. Reopen it before editing.")
	}
	if errors.Is(err, domain.ErrLiveModel) || code == "live_model_not_ready" {
		return localized(locale, "请先下载本地识别和翻译模型。", "Download the local recognition and translation models first.")
	}
	if errors.Is(err, domain.ErrLiveOverlapModel) || code == "live_overlap_model_not_ready" {
		return localized(locale, "请在收听设置中下载重叠增强模型，或关闭“增强两人同时讲话”后重试。", "Download overlap models in Listening settings, or turn off Enhance two overlapping voices and retry.")
	}
	if errors.Is(err, domain.ErrRuntime) {
		return localized(locale, "请先在系统设置中安装并验证本地运行环境。", "Install and verify the local runtime in Settings first.")
	}
	if errors.Is(err, domain.ErrLiveBackpressure) || code == "live_audio_backpressure" {
		return localized(locale, "音频处理已落后，已停止收听并保留定稿。请关闭其他转写任务后重试。", "Audio processing fell behind. Listening stopped and finalized text was kept. Close other transcription tasks and retry.")
	}
	if errors.Is(err, domain.ErrLiveSystemPermission) || code == "live_system_audio_permission_denied" {
		return localized(locale, "当前应用尚未获得系统声音录制权限。请在 macOS“隐私与安全性 → 录屏与系统录音”中允许当前运行的 Liberty 应用，然后重新打开它。开发版与候选版需分别授权。", "This app does not have system audio recording permission. Allow the running Liberty app in macOS Privacy & Security → Screen & System Audio Recording, then reopen it. Development and candidate apps need separate permission.")
	}
	if errors.Is(err, domain.ErrLiveCapture) || code == "live_audio_capture_failed" {
		return localized(locale, "无法使用所选音频输入，请检查麦克风或屏幕与系统音频录制权限并刷新设备。", "Cannot use the selected audio input. Check microphone or screen/system audio recording permissions and refresh devices.")
	}
	if errors.Is(err, domain.ErrLiveInput) {
		return localized(locale, "输入无效，请检查当前填写的内容或选择项。", "Invalid input. Check the current text or selection.")
	}
	if code == "live_session_interrupted" {
		return localized(locale, "上次会话被中断，已保存的文字仍可查看与导出。", "The previous session was interrupted. Saved text is available for review and export.")
	}
	if code == "live_translation_incomplete" {
		return localized(locale, "部分译文尚未完成，原文已保留；可在历史会话中补译。", "Some translations are incomplete. Original text is retained; retry from session history.")
	}
	if errors.Is(err, context.Canceled) {
		return localized(locale, "操作已取消。", "Operation cancelled.")
	}
	return localized(locale, "操作未完成，已保存的文字会保留。请检查设备、运行环境或本地翻译模型后重试。", "The operation could not complete. Saved text is retained. Check the device, runtime or local translation model and retry.")
}
func liveStamp(ms int64) string {
	return fmt.Sprintf("%02d:%02d:%02d", ms/3600000, (ms/60000)%60, (ms/1000)%60)
}

func (v *LiveView) View(c *ui.Context) {
	width, height := c.Size()
	main := func() {
		ui.Column(c.Key("live-content")).Fill().MinHeight(0).Children(func() {
			ui.Column(c).Fill().MinHeight(0).MaxWidth(1120).AlignSelf(ui.Center).Padding(20, 28).Gap(12).Children(func() {
				v.liveContent(c, width, height)
			})
		})
	}
	if !v.historyOpen {
		v.historyPanel = ui.Handle{}
		main()
		return
	}
	const defaultMainPercent = 68
	if v.mainSplitPercent <= 0 {
		v.mainSplitPercent = defaultMainPercent
	}
	ui.SplitPercent(c, &v.mainSplitPercent, main, func() {
		v.history(c)
	}).Fill().MinHeight(0).SplitReset(defaultMainPercent)
}

func (v *LiveView) liveContent(c *ui.Context, width, height float32) {
	state := v.Client
	if v.mode == "review" {
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if textButton(c, v.text("返回收听", "Back to listening")).MinHeight(40).Disabled(v.editing != nil).Clicked() {
				v.mode = ""
				v.historyOpen = false
				state.ShowCurrent()
			}
		})
	}
	if state.Error != nil {
		ui.Text(c, liveError(v.Locale, state.Error, "")).FillWidth().Padding(12).Radius(8).Background(c.Theme().Danger.Alpha(.08)).TextColor(c.Theme().Danger).Role(ui.RoleStatus)
	}
	if state.Snapshot.EnhancementPaused && domain.LiveActive(state.Snapshot.Session.State) {
		ui.Text(c, v.text("设备处理较慢，已暂时暂停重叠增强；原音频继续转写，稍后自动重试。", "Processing is slow. Overlap enhancement is temporarily paused; original audio is still transcribed. Enhancement will retry automatically.")).FillWidth().FontSize(13).TextColor(c.Theme().Warning).Role(ui.RoleStatus)
	}
	if code := state.Snapshot.Session.ErrorCode; code != "" {
		ui.Text(c, liveError(v.Locale, nil, code)).FillWidth().FontSize(13).TextColor(c.Theme().Warning).Role(ui.RoleStatus)
	}
	if v.mode != "" && domain.LiveActive(state.Snapshot.Session.State) {
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Text(c, liveStatus(v.Locale, state.Snapshot.Session.State)).Grow(1).FontSize(13).TextColor(palette(c).NavAccent).Role(ui.RoleStatus)
			label, command := v.text("暂停", "Pause"), "pause"
			if state.Snapshot.Session.State == "paused" {
				label, command = v.text("继续收听", "Resume listening"), "resume"
			}
			if ui.Button(c, label).MinHeight(40).Disabled(state.Busy || (state.Snapshot.Session.State != "listening" && state.Snapshot.Session.State != "paused")).Clicked() {
				state.Control(command)
			}
			if ui.Button(c, v.text("结束", "Finish")).MinHeight(40).Disabled(state.Busy || state.Snapshot.Session.State == "stopping").Clicked() {
				state.Control("stop")
			}
		})
	}
	v.liveMain(c, width, height)
}

func (v *LiveView) titlebarActions(c *ui.Context) {
	label := v.text("历史记录", "History")
	button := ui.ButtonBase(c).Size(28, 28).Shrink(0).Padding(0).Center().Radius(14).Label(label).Tooltip(label).
		Expanded(v.historyOpen).Selected(v.historyOpen).Background(ui.Transparent).FocusRingColor(c.Theme().TextMuted)
	_, iconColor := navigationColors(c, button, v.historyOpen)
	button.Children(func() {
		ui.Icon(c, presentation.Icon("historySidebar")).Size(16, 16).TextColor(iconColor)
	})
	if button.Clicked() {
		v.historyOpen = !v.historyOpen
		if v.historyOpen {
			v.settingsOpen = false
		}
		c.Invalidate()
	}
}

func (v *LiveView) liveMain(c *ui.Context, width, height float32) {
	ui.Column(c.Key("live-main")).Fill().MinWidth(0).MinHeight(0).Children(func() {
		if v.mode == "review" {
			v.captions(c)
		} else {
			v.listening(c, width, height)
		}
	})
}

func (v *LiveView) listening(c *ui.Context, width, height float32) {
	s := v.Client
	phase := s.Snapshot.Session.State
	active := domain.LiveActive(phase)
	busy := s.Busy || s.Preparing
	ui.Column(c).Fill().MinHeight(0).Gap(16).Children(func() {
		ui.Column(c).FillWidth().Shrink(0).MaxWidth(760).AlignSelf(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Row(c).AlignSelf(ui.Center).Gap(14).Children(func() {
				label := v.text("自动识别 · 中英互译", "Auto-detect · Chinese ↔ English")
				if !s.Request.Translate {
					label = v.text("自动识别 · 中英转写", "Auto-detect · Chinese & English")
				}
				ui.Text(c, label).FontSize(13).Padding(7, 16).Radius(18).Background(palette(c).Subpanel)
			})
			v.pickup(c, min(float32(144), max(96, height*.16)))
			ui.Column(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				title := v.text("让语言，跟上你的声音", "Let your words flow")
				subtitle := v.text("开始收听，原文与译文随声呈现。", "Start listening. See your words and their translation.")
				if active || phase == "completed" || phase == "failed" || phase == "interrupted" {
					title = liveStatus(v.Locale, phase)
					switch phase {
					case "listening":
						subtitle = v.text("像平常一样说话就好。", "Just speak naturally.")
					case "paused":
						subtitle = v.text("音频采集已暂停，准备好后继续。", "Audio capture paused. Resume whenever you’re ready.")
					case "preparing":
						subtitle = v.text("正在加载本地模型，准备好后再开始说话。", "Loading local models. Speak once listening starts.")
					case "stopping":
						subtitle = v.text("正在保存最后一段字幕。", "Saving the final captions.")
					default:
						if stateHasLiveCaptions(s.Snapshot) {
							subtitle = v.text("字幕已保留，可查看、编辑与导出。", "Your captions are saved for review and export.")
						} else {
							subtitle = v.text("本次没有识别到语音，可检查音频输入后重试。", "No speech was recognized. Check the audio input and try again.")
						}
					}
				}
				if s.Preparing {
					title = v.text("正在准备模型", "Preparing your models")
					subtitle = v.text("首次下载完成后，即可离线使用。", "Once downloaded, everything works offline.")
				}
				ui.Text(c, title).FillWidth().TextAlign(ui.Center).FontSize(22).Role(ui.RoleStatus)
				ui.Text(c, subtitle).FillWidth().TextAlign(ui.Center).FontSize(14).TextColor(c.Theme().TextMuted)
			})
			ui.Row(c).AlignSelf(ui.Center).Gap(10).Children(func() {
				if !active {
					label := v.text("开始收听", "Start listening")
					needsModels := !s.Options.ModelReady || (s.Request.Translate && !s.Options.TranslationReady)
					if needsModels {
						label = v.text("下载本地模型", "Download local models")
					}
					needsOverlap := s.Request.EnhanceOverlap && !s.Options.OverlapReady
					if !needsModels && needsOverlap {
						label = v.text("下载重叠增强模型", "Download overlap models")
					}
					if s.Preparing {
						label = v.text("正在下载…", "Downloading…")
					}
					if ui.PrimaryButton(c, label).MinWidth(160).Height(42).Radius(21).Disabled(busy || v.editing != nil || needsModels && v.OpenSettings == nil).Clicked() {
						if needsModels && v.OpenSettings != nil {
							v.settingsOpen = false
							v.OpenSettings()
						} else if needsOverlap {
							s.PrepareOverlap()
						} else if s.Request.DeviceID == "" {
							v.settingsOpen = true
						} else {
							s.Begin()
						}
					}
					if s.Preparing && textButton(c, v.text("取消下载", "Cancel download")).MinHeight(44).Clicked() {
						s.CancelPrepare()
					}
				} else {
					label, command := v.text("暂停", "Pause"), "pause"
					if phase == "paused" {
						label, command = v.text("继续收听", "Resume listening"), "resume"
					}
					if ui.PrimaryButton(c, label).MinWidth(132).Height(42).Radius(21).Disabled(busy || (phase != "listening" && phase != "paused")).Clicked() {
						s.Control(command)
					}
					if ui.Button(c, v.text("结束", "Finish")).MinWidth(88).Height(42).Radius(21).Disabled(busy || phase == "stopping").Clicked() {
						s.Control("stop")
					}
				}
				anchor := ui.ButtonBase(c).Size(42, 42).Radius(21).Background(palette(c).Subpanel).Label(v.text("收听设置", "Listening settings")).Expanded(v.settingsOpen).Disabled(active || busy).Children(func() {
					ui.Icon(c, presentation.Icon("accent")).Size(18, 18).TextColor(c.Theme().TextMuted).AlignSelf(ui.Center)
				}).Justify(ui.Center)
				if anchor.Clicked() {
					v.settingsOpen = !v.settingsOpen
				}
				v.settings(c, anchor, min(float32(340), width-64), active || busy)
			})
			device := v.text("选择音频输入", "Choose an audio input")
			for _, d := range s.Options.Devices {
				if d.ID == s.Request.DeviceID {
					device = d.Name
					break
				}
			}
			if active {
				ui.Text(c, device).MaxWidth(480).MinHeight(28).TextAlign(ui.Center).FontSize(12).TextColor(c.Theme().TextMuted)
			} else if textButton(c, device).MaxWidth(480).MinHeight(28).Disabled(busy).Clicked() {
				v.settingsOpen = true
			}
		})
		v.captionFeed(c)
	})
}

func livePickupLevel(phase string, level float64) float32 {
	if phase != "listening" || math.IsNaN(level) || math.IsInf(level, 0) {
		return 0
	}
	return float32(math.Sqrt(max(0, min(1, level))))
}

func (v *LiveView) pickup(c *ui.Context, size float32) {
	phase := v.Client.Snapshot.Session.State
	if v.Client.Preparing {
		phase = "preparing"
	}
	level := livePickupLevel(phase, v.Client.Snapshot.Level)
	stage := ui.Box(c.Key("live-pickup")).Size(size, size).AlignSelf(ui.Center).Role(ui.RoleProgress).
		Label(v.text("音频输入电平", "Audio input level")).Range(0, 100, float64(level*level*100))
	motion := !c.WindowHidden() && c.WindowActive() && !c.Preferences().ReduceMotion
	amplitude := level
	if phase == "listening" && motion {
		amplitude = stage.Animate("input", level, 180*time.Millisecond)
	}
	v.avatar.observe(phase, c.Now())
	colors := liveAvatarColors(c)
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		v.avatar.draw(p, r, amplitude, motion, colors)
	})
}

func (v *LiveView) settings(c *ui.Context, anchor ui.Element, width float32, disabled bool) {
	s := v.Client
	ui.Popover(c, anchor, &v.settingsOpen, func() {
		ui.Column(c).Width(width).Padding(12).Gap(14).Children(func() {
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, v.text("收听设置", "Listening settings")).Grow(1).FontSize(16)
				if textButton(c, v.text("完成", "Done")).Clicked() {
					v.settingsOpen = false
				}
			})
			ids, labels := []string{""}, []string{v.text("请选择音频输入", "Select an audio input")}
			for index, d := range s.Options.Devices {
				ids = append(ids, d.ID)
				labels = append(labels, fmt.Sprintf("%s (%d)", d.Name, index+1))
			}
			v.selectField(c, v.text("输入设备", "Input device"), &s.Request.DeviceID, ids, labels, disabled)
			if strings.HasPrefix(s.Request.DeviceID, "system") {
				ui.Text(c, v.text("开始后将采集电脑播放的声音。混合麦克风时建议使用耳机，避免重复收录；macOS 需允许屏幕与系统音频录制。", "Starting captures sound played by your computer. Use headphones when mixing the microphone to avoid duplicate audio. macOS requires screen and system audio recording permission.")).FillWidth().FontSize(12)
			}
			if textButton(c, v.text("刷新设备", "Refresh devices")).Disabled(disabled).Clicked() {
				s.RefreshOptions()
			}
			separator(c)
			ui.Checkbox(c, &s.Request.Translate, v.text("自动中英互译", "Automatically translate Chinese ↔ English")).Disabled(disabled)
			ui.Checkbox(c, &s.Request.EnhanceOverlap, v.text("增强两人同时讲话", "Enhance two overlapping voices")).Disabled(disabled)
			if s.Request.EnhanceOverlap {
				ui.Text(c, v.text("本地处理；字幕延后数秒。首次需额外下载约 50 MiB。", "Local processing adds several seconds of caption delay. First use downloads about 50 MiB.")).FillWidth().FontSize(12).TextColor(c.Theme().TextMuted)
				if !s.Options.OverlapReady && textButton(c, v.text("下载重叠增强模型", "Download overlap models")).Disabled(disabled).Clicked() {
					s.PrepareOverlap()
				}
			}
			if !s.Options.ModelReady || !s.Options.TranslationReady {
				ui.Text(c, v.text("首次使用需下载约 990 MiB 本地模型。", "First use downloads about 990 MiB of local models.")).FontSize(12).TextColor(c.Theme().TextMuted)
			}
			if textButton(c, v.text("运行环境设置", "Runtime settings")).Disabled(domain.LiveActive(s.Snapshot.Session.State)).Clicked() && v.OpenSettings != nil {
				v.settingsOpen = false
				v.OpenSettings()
			}
		})
	}).Label(v.text("收听设置面板", "Listening settings panel"))
}

func (v *LiveView) selectField(c *ui.Context, label string, id *string, ids, labels []string, disabled bool) {
	selected := labels[0]
	for index, value := range ids {
		if value == *id {
			selected = labels[index]
		}
	}
	ui.Text(c, label).FontSize(12)
	if selectControl(c, &selected, labels).FillWidth().Label(label).Disabled(disabled).Changed() {
		for index, value := range labels {
			if value == selected {
				*id = ids[index]
				break
			}
		}
	}
}
func (v *LiveView) history(c *ui.Context) {
	s := v.Client
	title := v.text("历史会话", "Session history")
	ui.Column(c.Key("live-history-panel")).Bind(&v.historyPanel).Fill().MinWidth(0).MinHeight(0).
		Role(ui.RoleComplementary).Label(v.text("历史记录", "History")).Children(func() {
		ui.Row(c).FillWidth().Padding(12, 10, 10, 18).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).Grow(1).MinWidth(0).SingleLine().FontSize(17).FontWeight(600).Role(ui.RoleHeading).Level(2)
			if ui.Button(c, v.text("刷新", "Refresh")).MinHeight(32).Disabled(s.Busy || s.Preparing).Clicked() {
				s.RefreshHistory(s.HistoryOffset)
			}
			if ui.Button(c, v.text("关闭", "Close")).MinHeight(32).Clicked() {
				v.historyOpen = false
			}
		})
		if len(s.History) == 0 {
			v.historyEmpty(c)
		} else {
			contentScroll(c).Key("live-history-scroll").FillWidth().Grow(1).MinHeight(0).Role(ui.RoleList).Label(title).Children(func() {
				ui.Column(c).FillWidth().Padding(0, 8, 12).Children(func() {
					previousDate := ""
					for _, session := range s.History {
						stamp := createdText(v.Locale, session.CreatedAt)
						rowTime := stamp
						if ts, err := time.Parse(time.RFC3339Nano, session.CreatedAt); err == nil {
							local := ts.Local()
							date := local.Format(v.text("2006年1月2日", "Jan 2, 2006"))
							if date != previousDate {
								ui.Text(c, date).Padding(12, 10, 6).FontSize(12).FontWeight(600).TextColor(c.Theme().TextMuted).Role(ui.RoleHeading).Level(3)
								previousDate = date
							}
							rowTime = local.Format(v.text("15:04", "3:04 PM"))
						}
						v.historySession(c, session, stamp, rowTime)
					}
				})
			})
		}
		const pageSize = 20
		if s.HistoryOffset > 0 || len(s.History) >= pageSize {
			separator(c)
			ui.Row(c).FillWidth().Padding(6, 10, 6, 18).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf(v.text("第 %d 页", "Page %d"), 1+s.HistoryOffset/pageSize)).Grow(1).FontSize(12).TextColor(c.Theme().TextMuted)
				if iconButton(c, "back", v.text("上一页", "Previous"), s.Busy || s.HistoryOffset == 0).Clicked() {
					s.RefreshHistory(max(0, s.HistoryOffset-pageSize))
				}
				if iconButton(c, "forward", v.text("下一页", "Next"), s.Busy || len(s.History) < pageSize).Clicked() {
					s.RefreshHistory(s.HistoryOffset + pageSize)
				}
			})
		}
	})
}

func (v *LiveView) historyEmpty(c *ui.Context) {
	title := v.text("暂无历史会话", "No sessions yet")
	hint := v.text("收听结束后，可在这里回看字幕。", "After listening, review your captions here.")
	if v.Client.HistoryOffset > 0 {
		title = v.text("本页没有会话", "No sessions on this page")
		hint = v.text("返回上一页查看较新的会话。", "Go back one page to see newer sessions.")
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Padding(16).Center().Gap(8).Children(func() {
		ui.Box(c).Size(44, 44).Center().Radius(12).Background(palette(c).Subpanel).Children(func() {
			ui.Icon(c, presentation.Icon("tray")).Size(23, 23).TextColor(c.Theme().TextMuted)
		})
		ui.Text(c, title).FillWidth().TextAlign(ui.Center).FontSize(15).FontWeight(600)
		ui.Text(c, hint).FillWidth().TextAlign(ui.Center).FontSize(13).TextColor(c.Theme().TextMuted)
	})
}

func (v *LiveView) historySession(c *ui.Context, session domain.LiveSession, stamp, rowTime string) {
	count := fmt.Sprintf(v.text("字幕 %d 条", "Captions: %d"), session.SegmentCount)
	detail := liveStatus(v.Locale, session.State) + " · " + count
	row := ui.ButtonBase(c.Key(session.ID)).FillWidth().Padding(10).Radius(8).Gap(10).AlignItems(ui.Center).
		Label(stamp).Description(detail).Disabled(v.Client.Busy || v.editing != nil)
	if row.Hovered() {
		row.Background(palette(c).NavHover)
	}
	row.Children(func() {
		ui.Icon(c, presentation.Icon("doc")).Size(18, 18).TextColor(c.Theme().TextMuted)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, rowTime).FontSize(14).FontWeight(600)
			ui.Text(c, detail).FontSize(12).TextColor(c.Theme().TextMuted)
		})
		ui.Icon(c, presentation.Icon("forward")).Size(12, 12).TextColor(c.Theme().TextMuted)
	})
	if row.Clicked() {
		v.mode = "review"
		v.historyOpen = false
		v.Client.Select(session, 0)
	}
}

func (v *LiveView) captions(c *ui.Context) {
	s := v.Client
	session := s.Snapshot.Session
	segments := s.Snapshot.Segments
	partial := s.Snapshot.Partial
	if s.Selected != nil {
		session = *s.Selected
		segments = s.Segments
		partial = nil
	}
	identity := session.ID + fmt.Sprint(s.Selected != nil, s.SegmentAfter)
	if identity != v.listSession {
		v.list = ui.ListState{FollowEnd: s.Selected == nil}
		v.listSession = identity
		v.editing = nil
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, v.text("双语字幕", "Bilingual captions")).Grow(1).FontSize(17)
		for _, format := range []string{"srt", "vtt", "txt"} {
			if textButton(c, strings.ToUpper(format)).Disabled(s.Busy || v.editing != nil || session.ID == "" || domain.LiveActive(session.State)).Clicked() {
				s.Export(format)
			}
		}
	})
	if s.Exported {
		ui.Text(c, v.text("已导出。", "Exported.")).TextColor(c.Theme().Success).FontSize(12).Role(ui.RoleStatus)
	}
	if v.editing != nil {
		ui.Column(c).FillWidth().Padding(16).Gap(8).Radius(8).Background(palette(c).Subpanel).Children(func() {
			ui.Text(c, v.text("编辑定稿", "Edit finalized caption")).FontSize(14)
			ui.TextArea(c, &v.editing.Text).FillWidth().Height(70).Label(v.text("原文", "Original text")).Disabled(s.Busy)
			if session.Translate {
				ui.TextArea(c, &v.editing.Translation).FillWidth().Height(70).Label(v.text("译文", "Translation")).Disabled(s.Busy)
				ui.Text(c, v.text("修改原文后，请同步修改译文，或清空译文后补译。", "After editing the original, update the translation or clear it and retry translation.")).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, v.text("保存修改", "Save changes")).Disabled(s.Busy || strings.TrimSpace(v.editing.Text) == "").Clicked() {
					s.Edit(*v.editing, func() { v.editing = nil })
				}
				if textButton(c, v.text("取消", "Cancel")).Disabled(s.Busy).Clicked() {
					v.editing = nil
				}
			})
		})
	}
	if s.Selected == nil && s.Snapshot.TranslationPending > 0 {
		ui.Text(c, fmt.Sprintf(v.text("%d 段译文正在处理或等待补译。", "%d translations are processing or awaiting retry."), s.Snapshot.TranslationPending)).TextColor(c.Theme().TextMuted).FontSize(12).Role(ui.RoleStatus)
	}
	count := len(segments)
	if partial != nil {
		count++
	}
	if count == 0 {
		ui.Column(c).Fill().MinHeight(0).Padding(28).Radius(10).Background(palette(c).Panel).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Text(c, v.text("原文与译文会显示在这里", "Original text and translations appear here")).FontSize(17)
			ui.Text(c, v.text("选择音频输入后开始收听。暂停会释放音频设备。", "Select an audio input and start listening. Pausing releases the audio devices.")).FontSize(12).TextColor(c.Theme().TextMuted)
		})
		if s.Selected != nil && textButton(c, v.text("删除空会话", "Delete empty session")).Disabled(s.Busy || domain.LiveActive(session.State)).Clicked() && v.ConfirmDelete != nil {
			v.ConfirmDelete()
		}
		return
	}
	v.list.Key = func(index int) any {
		if index < len(segments) {
			return segments[index].ID
		}
		return partial.ID
	}
	ui.List(c, &v.list, count, func(index int) {
		pending := index >= len(segments)
		var segment domain.LiveSegment
		if pending {
			segment = *partial
		} else {
			segment = segments[index]
		}
		ui.Column(c).FillWidth().Padding(12, 8).Gap(7).Children(func() {
			label := liveStamp(segment.StartMS)
			if pending {
				label += " · " + v.text("识别中", "Recognizing")
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).Grow(1).FontSize(12).TextColor(c.Theme().TextMuted)
				if s.Selected != nil && !domain.LiveActive(session.State) && textButton(c, v.text("编辑", "Edit")).MinHeight(32).Disabled(s.Busy || v.editing != nil).Clicked() {
					copy := segment
					v.editing = &copy
				}
			})
			ui.Text(c, segment.Text).FillWidth().FontSize(16).Selectable()
			if segment.Translation != "" {
				ui.Text(c, segment.Translation).FillWidth().FontSize(15).TextColor(c.Theme().Accent).Selectable()
			} else if session.Translate && !pending {
				label := v.text("等待翻译…", "Waiting for translation…")
				if segment.TranslationState == "failed" {
					label = v.text("翻译未完成，可在会话结束后补译。", "Translation failed. Retry after the session ends.")
				}
				ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
			}
			separator(c)
		})
	}).FillWidth().Grow(1).MinHeight(0).Gap(2).Label(v.text("字幕列表", "Captions"))
	if s.Selected != nil {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if textButton(c, v.text("回到开头", "First page")).Disabled(s.Busy || v.editing != nil || s.SegmentAfter == 0).Clicked() {
				s.Select(session, 0)
			}
			if textButton(c, v.text("后续字幕", "More captions")).Disabled(s.Busy || v.editing != nil || len(segments) < domain.LiveVisibleSegments).Clicked() {
				s.Select(session, segments[len(segments)-1].ID)
			}
			if textButton(c, v.text("补译失败片段", "Retry translations")).Disabled(s.Busy || v.editing != nil || !session.Translate || domain.LiveActive(session.State)).Clicked() {
				s.Retry()
			}
			if textButton(c, v.text("删除会话", "Delete session")).TextColor(c.Theme().Danger).Disabled(s.Busy || v.editing != nil || domain.LiveActive(session.State)).Clicked() && v.ConfirmDelete != nil {
				v.ConfirmDelete()
			}
		})
	}
}

type NativeLiveFiles struct {
	Parent  *mygo.Window
	Service *application.LiveService
}

func (f *NativeLiveFiles) Export(ctx context.Context, id, format string) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if format != "srt" && format != "vtt" && format != "txt" {
		return false, domain.ErrLiveInput
	}
	filename, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: f.Parent, DefaultPath: "Liberty-live." + format, Filters: []mygo.FileFilter{{Name: strings.ToUpper(format), Extensions: []string{format}}}})
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		return false, fileout.ErrOutput
	}
	if filename == "" {
		return false, nil
	}
	err = f.Service.Export(ctx, id, format, func(data []byte) error { return fileout.Write(ctx, filename, data) })
	return err == nil, err
}
func (w *Workspace) AttachLive(service *application.LiveService) {
	controller := client.NewLive(service, &NativeLiveFiles{Parent: w.main, Service: service}, mygo.RunOnMain, func() {
		if !w.closed {
			w.main.Invalidate()
			if w.companions != nil {
				w.companions.updateLiveCaption()
			}
		}
	})
	w.live = &LiveView{Client: controller, Locale: w.preferences.Locale, OpenSettings: w.openRuntimeSettings}
	if w.pet != nil {
		w.pet.Live = controller
	}
	if w.companions != nil {
		controller.SetCompanionVisible(w.companions.visibleCount() > 0)
	}
	if w.runtime != nil {
		w.runtime.Live = controller
	}
	if w.settings != nil && w.settings.Client != nil && w.settings.Client.Loaded {
		w.applyLiveSettings(w.settings.Client.Draft)
	}
	w.closing.register(&closeGuard{check: func() closeCheck {
		draft := w.live.editing
		var value domain.LiveSegment
		if draft != nil {
			value = *draft
		}
		return closeCheck{busy: controller.Busy && draft != nil, dirty: draft != nil, unchanged: func() bool { return !controller.Busy && w.live.editing == draft && (draft == nil || *draft == value) }}
	}, focus: func() { w.navigate("/live"); w.main.Focus() }})
	w.live.ConfirmDelete = func() {
		answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.main, Type: mygo.MessageWarning, Title: localized(w.view.Locale, "删除会话", "Delete session"), Message: localized(w.view.Locale, "删除此会话及其原文、译文？", "Delete this session and its original text and translations?"), Buttons: []string{localized(w.view.Locale, "取消", "Cancel"), localized(w.view.Locale, "删除", "Delete")}, DefaultButton: 0, CancelButton: 0})
		if err == nil && answer.Button == 1 {
			controller.DeleteSelected()
		}
	}
	w.main.OnHide(func() { controller.SetVisible(false) })
	w.main.OnMinimize(func() { controller.SetVisible(false) })
	w.main.OnShow(func() { controller.SetVisible(w.tab == "/live") })
	w.main.OnRestore(func() { controller.SetVisible(w.tab == "/live") })
	controller.StartPolling()
	controller.SetVisible(w.tab == "/live")
}
