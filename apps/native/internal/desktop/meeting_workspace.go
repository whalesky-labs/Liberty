package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
	"liberty.local/liberty/internal/infrastructure/diagnostics"
)

type meetingWorkspace struct {
	result                              *ResultView
	notes                               *NotesView
	summary                             *SummaryView
	grant, notesGrant, summaryGrant     *application.JobWindow
	source, id, pane, narrow, notesMode string
	showLog, showHistory                bool
	wasSummarizing                      bool
	exportKind                          string
	back, configure                     func()
	jobs                                *Meetings
	guard                               *closeGuard
	stopCapabilities                    func()
	disposed                            bool
	switching                           bool
}

func (m *meetingWorkspace) text(zh, en string) string { return localized(m.result.Locale, zh, en) }
func (m *meetingWorkspace) dirty() bool {
	return m.result.Actions != nil && m.result.Actions.Correction != nil || m.result.People != nil && m.result.People.Original != nil || m.notes.Editor != nil && m.notes.Editor.Editing
}
func (m *meetingWorkspace) busy() bool {
	return m.result.Actions != nil && m.result.Actions.Busy || m.result.People != nil && m.result.People.Busy || m.notes.Editor != nil && m.notes.Editor.Busy
}
func (m *meetingWorkspace) fingerprint() string {
	values := []any{m.dirty()}
	if a := m.result.Actions; a != nil {
		values = append(values, a.CorrectionText, a.CorrectionSpeaker)
	}
	if p := m.result.People; p != nil {
		values = append(values, p.Original, p.All, p.Name, p.MemberID, p.SaveMember)
	}
	if n := m.notes.Editor; n != nil {
		values = append(values, n.Overview, n.Topics, n.Decisions, n.ActionItems, n.Risks, n.FollowUps, n.Sources)
	}
	data, _ := json.Marshal(values)
	return string(data)
}
func (m *meetingWorkspace) close() {
	if m == nil || m.disposed {
		return
	}
	m.disposed = true
	if m.stopCapabilities != nil {
		m.stopCapabilities()
	}
	if m.result.Playback != nil {
		m.result.Playback.Close()
	}
	if m.result.Actions != nil {
		m.result.Actions.Close()
	}
	if m.result.People != nil {
		m.result.People.Close()
	}
	if m.notes.Editor != nil {
		m.notes.Editor.Close()
	}
	if m.summary != nil {
		m.summary.Client.Close()
	}
	m.result.Client.Close()
	m.grant.Close()
	m.notesGrant.Close()
	m.summaryGrant.Close()
}
func (m *meetingWorkspace) toggleNotes() {
	if m.pane == "notes" {
		m.pane = ""
	} else {
		m.pane = "notes"
		m.narrow = "notes"
		if m.summary != nil {
			m.summary.Client.Refresh()
		}
	}
}
func (m *meetingWorkspace) View(c *ui.Context) {
	r := m.result.Client.Result
	ui.Column(c).Fill().MaxWidth(shellContentMaxWidth).AlignSelf(ui.Center).Gap(12).Disabled(m.switching).Children(func() {
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			if textButton(c, m.text("返回会议", "Back to meetings")).Clicked() {
				m.back()
			}
			ui.Row(c).Grow(1)
			if r != nil {
				if ui.Button(c, m.text("处理信息", "Processing info")).Clicked() {
					if m.pane == "info" {
						m.pane = ""
					} else {
						m.pane = "info"
						m.narrow = "info"
					}
				}
				if ui.Button(c, m.text("导出", "Export")).Disabled(!m.result.canExportResult()).Clicked() {
					m.pane = "export"
					m.narrow = "export"
				}
			}
		})
		if r == nil {
			m.result.Body(c)
			return
		}
		if m.summary != nil {
			running := m.summary.Client.Running()
			if m.wasSummarizing && !running && m.summary.Client.Error == nil && latestSummary(m.summary.Client.Runs) != nil && latestSummary(m.summary.Client.Runs).Status == "completed" {
				m.notesMode = ""
			}
			m.wasSummarizing = running
		}
		if m.result.Client.ResultError != nil {
			ui.Text(c, m.text("刷新失败，显示上次读取的内容。", "Refresh failed. Showing the last loaded content.")).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
			if ui.Button(c, m.text("重试读取", "Retry loading")).Clicked() {
				m.result.Client.Refresh()
			}
		}
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, r.Job.Title).SingleLine().Tooltip(r.Job.Title).FontSize(23).Grow(1).MinWidth(0).Role(ui.RoleHeading).Level(1)
			if r.Job.OverallStatus == "completed" {
				ui.Text(c, m.text("转写完成", "Transcript ready")).TextColor(c.Theme().Success).FontSize(12)
			} else {
				statusBadge(c, m.result.Locale, r.Job.OverallStatus)
			}
		})
		ui.Text(c, fmt.Sprintf(m.text("%d 个文件 · %d 分钟", "%d files · %d minutes"), len(r.Job.SourceFiles), r.Job.DurationMinutes)).FontSize(12).TextColor(c.Theme().TextMuted)
		if r.SummarySourceChanged {
			ui.Text(c, m.text("原文已修改，已有纪要请核对后使用。", "The transcript changed. Review existing notes before using them.")).TextColor(c.Theme().Warning).Role(ui.RoleStatus)
		}
		if m.result.Actions != nil && m.result.Actions.Error != nil {
			ui.Text(c, m.text("操作失败，内容已保留，请重试。", "The action failed. Your content is retained; please retry.")).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
		}
		if m.result.Actions != nil && m.result.Actions.Exported {
			ui.Text(c, m.text("文件已导出。", "File exported.")).TextColor(c.Theme().Success).Role(ui.RoleStatus)
		}
		width := shellContentWidth(c)
		side := m.pane != ""
		narrow := width < 860
		if side && narrow {
			values := []string{"transcript", m.pane}
			label := m.paneTitle()
			segmentedControl(c, &m.narrow, values, m.text("逐字稿", "Transcript"), label).Label(m.text("会议内容", "Meeting content"))
		}
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Gap(16).Children(func() {
			if !side || !narrow || m.narrow == "transcript" {
				ui.Column(c.Key("meeting-transcript")).Grow(1).Basis(0).MinWidth(0).FillHeight().Children(func() {
					if r.Job.OverallStatus == "completed" {
						m.result.Body(c)
					} else {
						m.processing(c, r)
					}
				})
			}
			if side && (!narrow || m.narrow != "transcript") {
				pane := ui.Column(c.Key("meeting-panel")).FillHeight().MinWidth(0).Gap(12).Padding(16).Background(palette(c).Panel).Radius(8)
				if narrow {
					pane.Grow(1)
				} else {
					pane.Width(380).Shrink(0)
				}
				pane.Children(func() {
					ui.Row(c).FillWidth().Children(func() {
						ui.Text(c, m.paneTitle()).FontSize(16).Grow(1).Role(ui.RoleHeading).Level(2)
						if textButton(c, m.text("收起", "Collapse")).Clicked() {
							m.pane = ""
						}
					})
					contentScroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
						ui.Column(c).FillWidth().Gap(14).Children(func() {
							switch m.pane {
							case "notes":
								m.notesPanel(c, r)
							case "info":
								m.infoPanel(c, r)
							case "export":
								m.exportPanel(c, r)
							case "people":
								m.result.personSelector(c, true)
							}
						})
					})
				})
			}
		})
	})
}
func (m *meetingWorkspace) paneTitle() string {
	switch m.pane {
	case "info":
		return m.text("处理信息", "Processing info")
	case "people":
		return m.text("设置讲话人", "Set speaker")
	case "export":
		return m.text("导出会议内容", "Export meeting")
	default:
		return m.text("会议纪要", "Meeting notes")
	}
}
func (m *meetingWorkspace) processing(c *ui.Context, r *domain.Result) {
	ui.Column(c).FillWidth().Padding(24).Gap(16).Children(func() {
		ui.Text(c, statusText(m.result.Locale, r.Job.OverallStatus)).FontSize(20)
		if r.Job.ProgressMessage != nil {
			ui.Text(c, *r.Job.ProgressMessage).FillWidth()
		}
		if r.Job.ProgressPercent != nil {
			progressBar(c, float32(*r.Job.ProgressPercent), m.text("转写进度", "Transcription progress"))
		}
		if r.Job.OverallStatus == "failed" {
			ui.Text(c, jobFailureReason(r.Job)).FillWidth()
			if m.jobs != nil && ui.Button(c, m.text("重试转写", "Retry transcription")).Disabled(!m.jobs.CanRetry(r.Job)).Clicked() {
				m.jobs.retry(r.Job)
			}
		}
		ui.Text(c, m.text("完成后原文将在这里显示。AI 纪要由你主动发起。", "The transcript will appear here when ready. AI notes only start when you request them.")).FillWidth().TextColor(c.Theme().TextMuted)
	})
}
func (m *meetingWorkspace) infoPanel(c *ui.Context, r *domain.Result) {
	ui.Text(c, m.text("源文件", "Source files")).Role(ui.RoleHeading).Level(3)
	for _, file := range r.Job.SourceFiles {
		ui.Text(c, file.Name).FillWidth().Selectable()
	}
	ui.Text(c, m.text("语言：", "Language: ")+r.Job.Lang)
	ui.Text(c, detailDiarization(m.result.Locale, r.Job.DiarizationStatus)).FillWidth()
	ui.Text(c, m.text("热词：", "Hotwords: ")+strings.Join(r.Job.Hotwords, "、")).FillWidth()
	if ui.Button(c, m.text("诊断日志", "Diagnostic log")).Clicked() {
		m.showLog = !m.showLog
	}
	if m.showLog {
		value := m.text("暂无日志。", "No logs yet.")
		if r.ProcessLog != nil {
			value = diagnostics.Text(*r.ProcessLog, 1024*1024)
		}
		ui.Text(c, value).FillWidth().FontSize(12).Selectable().PreserveSpaces()
	}
}
func hasMeetingNotes(r *domain.Result) bool {
	return r.Draft != nil || r.Summary.Overview != "" || len(r.Summary.Topics)+len(r.Summary.Decisions)+len(r.Summary.ActionItems)+len(r.Summary.Risks)+len(r.Summary.FollowUps) > 0
}
func (m *meetingWorkspace) notesPanel(c *ui.Context, r *domain.Result) {
	editor := m.notes.Editor
	if editor != nil && editor.Editing {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if ui.PrimaryButton(c, m.text("保存纪要", "Save notes")).Disabled(editor.Busy).Clicked() {
				editor.Save()
			}
			if ui.Button(c, m.text("取消编辑", "Cancel editing")).Disabled(editor.Busy).Clicked() {
				editor.Cancel()
			}
		})
		m.notes.editNotes(c)
		return
	}
	ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
		if ui.Button(c, m.text("手动编写", "Write notes")).Disabled(editor == nil || m.busy()).Clicked() {
			editor.Begin(*r)
		}
		if ui.Button(c, m.text("AI 起草", "Draft with AI")).Disabled(m.source != "local" || len(r.PrimarySegments()) == 0).Clicked() {
			m.notesMode = "ai"
		}
		if m.summary != nil && len(m.summary.Client.Runs) > 0 && ui.Button(c, m.text("生成历史", "History")).Clicked() {
			m.showHistory = !m.showHistory
		}
	})
	if m.showHistory && m.summary != nil {
		for index, run := range m.summary.Client.Runs {
			m.summary.history(c, run, index+1)
		}
		m.summary.preview(c)
		return
	}
	if m.notesMode == "ai" || !hasMeetingNotes(r) {
		if m.summary == nil {
			ui.Text(c, m.text("AI 服务不可用，可直接手动编写纪要。", "AI is unavailable. You can write notes manually.")).FillWidth()
			return
		}
		s := m.summary
		if s.Client.Loading {
			ui.Text(c, m.text("正在读取 AI 配置…", "Loading AI settings…")).Role(ui.RoleStatus)
			return
		}
		if s.Client.Error != nil {
			ui.Text(c, summaryError(s.Locale, s.Client.Error)).FillWidth().TextColor(c.Theme().Danger).Role(ui.RoleAlert)
			if ui.Button(c, m.text("重试读取", "Retry loading")).Clicked() {
				s.Client.Refresh()
			}
		}
		if len(s.Client.Options.Models) == 0 {
			ui.Text(c, m.text("未配置 AI 服务，你仍可手动编写和导出。", "No AI service configured. You can still write and export notes.")).FillWidth()
			if m.configure != nil && ui.Button(c, m.text("配置 AI 服务", "Configure AI service")).Clicked() {
				m.configure()
			}
			return
		}
		ui.Text(c, m.text("生成时会向所选服务发送原文及勾选信息，服务可能计费。仅点击生成才调用。", "Generating sends the transcript and selected information to the chosen service, which may charge. Only Generate starts a request.")).FillWidth().FontSize(12).TextColor(c.Theme().TextMuted)
		if latest := latestSummary(s.Client.Runs); latest != nil && latest.Status == "failed" {
			ui.Text(c, m.text("上次生成失败，可重试或手动编写。", "The previous generation failed. Retry or write notes manually.")).FillWidth().TextColor(c.Theme().Danger).Role(ui.RoleAlert)
		}
		s.configuration(c, len(r.PrimarySegments()))
		if hasMeetingNotes(r) && ui.Button(c, m.text("返回已保存纪要", "Show saved notes")).Clicked() {
			m.notesMode = ""
		}
		if s.Client.Running() {
			ui.Text(c, m.text("正在生成，可继续阅读原文。", "Generating. You can continue reading the transcript.")).Role(ui.RoleStatus)
		}
		return
	}
	ui.Text(c, m.text("保存后人工稿优先用于导出，新 AI 结果不会覆盖它。", "Saved manual notes take priority in exports and are not replaced by new AI results.")).FontSize(12).FillWidth().TextColor(c.Theme().TextMuted)
	summary := r.Summary
	for _, section := range []struct {
		key   string
		items []string
	}{{"summary", []string{summary.Overview}}, {"topics", summary.Topics}, {"decisions", summary.Decisions}, {"actionItems", summary.ActionItems}, {"risks", summary.Risks}, {"followUps", summary.FollowUps}} {
		if len(section.items) == 0 {
			continue
		}
		ui.Text(c, presentation.Message(m.result.Locale, "notes."+section.key)).Role(ui.RoleHeading).Level(3)
		for _, text := range section.items {
			ui.Text(c, text).FillWidth().Selectable().PreserveSpaces()
		}
		m.notes.noteSources(c, section.key)
	}
}
func (v *ResultView) canExportResult() bool {
	return v.Client.Result != nil && v.Client.Result.Job.OverallStatus == "completed" && v.Actions != nil && !v.Actions.Busy
}
func (m *meetingWorkspace) exportPanel(c *ui.Context, r *domain.Result) {
	kinds := []string{"transcript", "bundle"}
	labels := []string{m.text("逐字稿 · TXT", "Transcript · TXT"), m.text("完整结果 · Markdown", "Full result · Markdown")}
	if hasMeetingNotes(r) {
		kinds = append(kinds, "notes")
		labels = append(labels, m.text("纪要 · Markdown", "Notes · Markdown"))
		if m.result.WordExportEnabled && m.source == "local" {
			kinds = append(kinds, "word")
			labels = append(labels, m.text("纪要 · Word", "Notes · Word"))
		}
	}
	validKind := false
	for _, kind := range kinds {
		validKind = validKind || kind == m.exportKind
	}
	if !validKind {
		m.exportKind = kinds[0]
	}
	selected := labels[0]
	for i, k := range kinds {
		if k == m.exportKind {
			selected = labels[i]
		}
	}
	ui.Text(c, m.text("内容与格式", "Content and format"))
	if selectControl(c, &selected, labels).FillWidth().Label(m.text("导出内容与格式", "Export content and format")).Changed() {
		for i, label := range labels {
			if label == selected {
				m.exportKind = kinds[i]
			}
		}
	}
	if m.dirty() {
		ui.Text(c, m.text("还有未保存的编辑。请先保存，或明确导出上次保存的版本。", "There are unsaved edits. Save them first, or explicitly export the previously saved version.")).FillWidth().TextColor(c.Theme().Warning)
	}
	if !hasMeetingNotes(r) {
		ui.Text(c, m.text("尚无纪要，完整结果目前仅包含原文与空纪要标题。", "There are no notes yet; the full result contains the transcript and empty notes headings.")).FontSize(12).FillWidth()
	}
	if m.dirty() && ui.Button(c, m.text("保存后导出", "Save and export")).Disabled(m.busy()).Clicked() {
		m.saveAndExport(r.Job.Title)
	}
	label := m.text("选择保存位置", "Choose save location")
	if m.dirty() {
		label = m.text("导出已保存版本", "Export saved version")
	}
	if ui.PrimaryButton(c, label).Disabled(!m.result.canExportResult() || m.busy()).Clicked() {
		m.result.Actions.Export(domain.TextExportKind(m.exportKind), r.Job.Title, m.result.Locale)
	}
}

func (w *Workspace) openMeeting(id, source string) { w.openMeetingRoute(id, source, true) }
func (w *Workspace) openMeetingRoute(id, source string, recordHistory bool) {
	w.openMeetingChecked(id, source, recordHistory, false)
}
func (w *Workspace) openMeetingChecked(id, source string, recordHistory, leaveChecked bool) {
	if w.closed || id == "" || w.scopes == nil || w.view.OpeningResult {
		return
	}
	if m := w.meeting; m != nil && m.id == id && m.source == source {
		w.closeDetail()
		if recordHistory {
			w.navigate("/jobs/" + id)
		} else {
			w.navigateTo("/jobs/" + id)
		}
		m.result.Client.Refresh()
		return
	}
	if m := w.meeting; m != nil && !leaveChecked && !w.closing.allow(m.guard, w.meetingLeaveConfirmation, func() { w.openMeetingRoute(id, source, recordHistory) }, func() {}) {
		return
	}
	if w.openCancel != nil {
		w.openCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.openCancel = cancel
	w.openRevision++
	revision := w.openRevision
	w.view.OpeningResult, w.view.OpenError = true, false
	if w.meeting != nil {
		w.meeting.switching = true
	}
	w.rememberMeetingPlace()
	dispatch := w.jobDispatch
	if dispatch == nil {
		dispatch = mygo.RunOnMain
	}
	go func() {
		grant, err := w.scopes.OpenFromMain(ctx, application.Workbench, source, id)
		dispatch(func() {
			if w.closed || revision != w.openRevision {
				if grant != nil {
					grant.Close()
				}
				return
			}
			w.view.OpeningResult, w.view.OpenError = false, err != nil
			if w.meeting != nil {
				w.meeting.switching = false
			}
			if w.main != nil {
				w.main.Invalidate()
			}
			if err != nil {
				return
			}
			if w.meeting != nil {
				w.closing.remove(w.meeting.guard)
				w.meeting.close()
			}
			m := &meetingWorkspace{grant: grant, source: source, id: id, narrow: "transcript", jobs: w.view, exportKind: "transcript"}
			changed := func() {
				if !w.closed && !m.disposed && w.main != nil {
					w.main.Invalidate()
				}
			}
			controller := client.NewResult(grant, dispatch, changed)
			m.result = NewResultView(controller, w.preferences.Locale)
			m.result.lastJob, m.result.lastSource = id, source
			if place, ok := w.meetingPlaces[source+"\x00"+id]; ok {
				m.result.query, m.result.speaker = place.query, place.speaker
				m.pane, m.narrow = place.pane, place.narrow
				m.result.transcript.ScrollTo(place.first, ui.Start)
			}
			m.result.Embedded = true
			m.result.Preferences = w.preferences
			m.result.EditingEnabled = w.resultEditing
			m.result.WordExportEnabled = w.wordExportEnabled
			m.result.ToggleNotes = m.toggleNotes
			m.result.OpenPeople = func() { m.pane, m.narrow = "people", "people" }
			m.back = func() {
				path := "/jobs"
				if w.view.status != "" && w.view.status != "all" {
					path += "?status=" + w.view.status
				}
				w.navigate(path)
			}
			m.result.Close = m.back
			m.result.Actions = w.resultActions(w.main, m.result, grant)
			m.result.Playback = client.NewPlayback(grant, dispatch, changed)
			if source == "local" && w.resultEditing {
				m.result.People = client.NewSpeakerPeople(grant, dispatch, changed, func() {
					m.result.Actions.CancelCorrection()
					if m.pane == "people" {
						m.pane = ""
					}
					controller.Refresh()
				})
			}
			m.notes = &NotesView{Client: controller, Preferences: w.preferences, OpenSource: func(segmentID string) {
				m.result.pendingSourceSegmentID = segmentID
				m.narrow = "transcript"
				changed()
			}}
			if source == "local" {
				m.notesGrant, _ = grant.OpenChild(application.MeetingNotes)
				if w.resultEditing && m.notesGrant != nil {
					m.notes.Editor = client.NewNotes(m.notesGrant, dispatch, changed, controller.Refresh)
				}
				if w.summaryService != nil {
					m.summaryGrant, _ = grant.OpenChild(application.AISummary)
					if m.summaryGrant != nil {
						summaryClient := client.NewSummaryController(m.summaryGrant, dispatch, func() { controller.Refresh(); changed() })
						m.summary = &SummaryView{Client: summaryClient, Locale: w.preferences.Locale, Preferences: w.preferences, useMembers: true, Compact: true}
						m.summary.Confirm = func(ctx context.Context, locale string) (bool, error) {
							answer, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: w.main, Type: mygo.MessageWarning, Title: presentation.Message(locale, "aiSummary.deleteTitle"), Message: presentation.Message(locale, "aiSummary.deleteConfirm"), Buttons: []string{presentation.Message(locale, "common.cancel"), presentation.Message(locale, "common.delete")}, CancelButton: 0, DefaultButton: 0, DestructiveButtons: []int{1}})
							return answer.Button == 1 && ctx.Err() == nil, err
						}
						summaryClient.PollActiveOnly = true
						summaryClient.Refresh()
						summaryClient.StartPolling()
					}
				}
			}
			if w.resourceService != nil {
				m.configure = func() { w.openResource(application.Models, "") }
			}
			m.guard = &closeGuard{check: func() closeCheck {
				fingerprint := m.fingerprint()
				return closeCheck{busy: m.busy(), dirty: m.dirty(), unchanged: func() bool { return !m.busy() && fingerprint == m.fingerprint() }}
			}, focus: func() {
				if w.main != nil {
					w.main.Focus()
				}
			}}
			w.closing.register(m.guard)
			w.closeDetail()
			w.meeting = m
			if source == "remote" {
				m.stopCapabilities = startResultCapabilities(grant, m.result, w.main)
			}
			if recordHistory {
				w.navigate("/jobs/" + id)
			} else {
				w.navigateTo("/jobs/" + id)
			}
			controller.Select(id)
			controller.StartPolling()
		})
	}()
}

// Save success advances the export; failed/conflicting writes keep the editor
// open and never publish a file claiming to contain the unsaved version.
func (m *meetingWorkspace) saveAndExport(title string) {
	export := func() {
		if !m.disposed {
			m.result.Actions.Export(domain.TextExportKind(m.exportKind), title, m.result.Locale)
		}
	}
	notes := func() {
		if m.disposed {
			return
		}
		if m.notes.Editor != nil && m.notes.Editor.Editing {
			m.notes.Editor.SaveThen(export)
		} else {
			export()
		}
	}
	if p := m.result.People; p != nil && p.Original != nil {
		var text *string
		if !p.All && m.result.Actions.Correction != nil {
			value := m.result.Actions.CorrectionText
			text = &value
		}
		p.SaveThen(text, notes)
		return
	}
	if a := m.result.Actions; a != nil && a.Correction != nil {
		speaker := a.CorrectionSpeaker
		a.EditSegment(domain.SegmentEdit{Original: *a.Correction, Text: a.CorrectionText, Speaker: &speaker}, func() { a.CancelCorrection(); notes() })
		return
	}
	notes()
}
