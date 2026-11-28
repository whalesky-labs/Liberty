package desktop

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
)

type ResultView struct {
	Embedded                                      bool
	ToggleNotes                                   func()
	OpenPeople                                    func()
	People                                        *client.SpeakerPeopleController
	sourceReturnQuery, sourceReturnSpeaker        string
	sourceReturnRow                               int
	sourceReturning                               bool
	Preferences                                   domain.UIPreferences
	Client                                        *client.ResultController
	Locale                                        string
	transcript                                    ui.ListState
	lastJob                                       string
	lastSource                                    string
	query, speaker                                string
	sourceSegmentID                               string
	pendingSourceSegmentID                        string
	Close                                         func()
	OpenNotes                                     func(string)
	OpenSummary                                   func(string)
	Actions                                       *client.ResultActionController
	Playback                                      *client.PlaybackController
	EditingEnabled                                bool
	WordExportEnabled                             bool
	RemoteCapabilities                            *domain.RemoteCapabilities
	editingSegment, originalSpeaker, draftSpeaker string
	focusSpeakerSegment                           string
	transcriptCache                               transcriptCache
	displayResult                                 *domain.Result
	displaySegments                               []domain.Segment
	canRenameSpeaker                              bool
}

type transcriptFilterOption struct {
	label string
	count int
}

type transcriptCache struct {
	locale       string
	segmentData  *domain.Segment
	segmentCount int
	options      []transcriptFilterOption
	searchable   []string
	query        string
	speaker      string
	visible      []domain.Segment
	valid        bool
}

func NewResultView(c *client.ResultController, locale string) *ResultView {
	return &ResultView{Client: c, Locale: locale}
}
func (v *ResultView) text(zh, en string) string { return localized(v.Locale, zh, en) }
func (v *ResultView) msg(key string) string     { return presentation.Message(v.Locale, "workbench."+key) }
func (v *ResultView) format(key string, values map[string]any) string {
	return presentation.Format(v.Locale, "workbench."+key, values)
}
func (v *ResultView) View(c *ui.Context) {
	p := presentation.PreferenceColors(c.Theme().Dark, v.Preferences)
	ui.Themed(c, &p.Theme).Fill().Children(func() { ui.Column(c).Fill().Padding(12).Gap(14).Background(p.Content).Children(func() { v.Body(c) }) })
}
func (v *ResultView) Body(c *ui.Context) {
	if v.Client.ResultError != nil && (!v.Embedded || v.Client.Result == nil) {
		ui.Text(c, v.msg("loadFailed")).Role(ui.RoleAlert).TextColor(c.Theme().Danger).Selectable()
		if textButton(c, presentation.Message(v.Locale, "common.retry")).Clicked() {
			v.Client.Select(v.Client.SelectedID)
		}
		v.closeAction(c)
		return
	}
	if v.Client.LoadingResult && v.Client.Result == nil {
		ui.Text(c, v.msg("loading")).Role(ui.RoleStatus).Busy(true)
		v.closeAction(c)
		return
	}
	r := v.Client.Result
	if r == nil {
		ui.Text(c, v.msg("notFound")).Role(ui.RoleStatus)
		v.closeAction(c)
		return
	}
	if v.lastJob != r.Job.ID || v.lastSource != r.Job.Source {
		v.lastJob, v.lastSource = r.Job.ID, r.Job.Source
		v.transcript = ui.ListState{}
		v.query = ""
		v.speaker = ""
		v.sourceSegmentID = ""
		v.editingSegment, v.originalSpeaker, v.draftSpeaker = "", "", ""
		v.focusSpeakerSegment = ""
		v.transcriptCache = transcriptCache{}
		if v.Actions != nil {
			v.Actions.CancelCorrection()
		}
	}
	job := r.Job
	if v.pendingSourceSegmentID != "" {
		if v.Embedded && !v.sourceReturning {
			v.sourceReturnRow, _ = v.transcript.Visible()
			v.sourceReturning = true
			v.sourceReturnQuery, v.sourceReturnSpeaker = v.query, v.speaker
		}
		v.sourceSegmentID = v.pendingSourceSegmentID
		v.pendingSourceSegmentID = ""
		v.query = ""
		v.speaker = ""
		v.transcript = ui.ListState{}
	}
	if job.Source == "remote" && (!meetingOperationAvailable(job.Source, v.RemoteCapabilities, "jobs.read") || !meetingOperationAvailable(job.Source, v.RemoteCapabilities, "jobs.result.read")) {
		if v.Close != nil && textButton(c, presentation.Message(v.Locale, "common.closeWindow")).Clicked() {
			v.Close()
		}
		ui.Text(c, v.msg("remoteOperationUnavailable")).TextColor(c.Theme().Warning).Role(ui.RoleStatus)
		return
	}
	// Controllers publish immutable result snapshots. Legacy speaker matching
	// belongs to a changed snapshot, not every repaint of the same transcript.
	if v.displayResult != r {
		v.displayResult, v.displaySegments = r, r.DisplaySegments()
		v.canRenameSpeaker = r.CanRenameSpeaker()
	}
	segments := v.displaySegments
	if !v.Embedded {
		panel(c, func() {
			ui.Row(c).Children(func() {
				if v.Close != nil && textButton(c, presentation.Message(v.Locale, "common.closeWindow")).Clicked() {
					v.Close()
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, job.Title).FontSize(23).Grow(1).MinWidth(0).Role(ui.RoleHeading).Level(1)
				statusBadge(c, v.Locale, job.OverallStatus)
			})
			if v.Playback != nil && job.Source == "local" {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					label := fmt.Sprintf("%g×", v.Playback.Speed)
					selector := selectControl(c, &label, []string{"0.75×", "1×", "1.25×", "1.5×", "2×"}).Width(110).Label(v.text("回放速度", "Playback speed"))
					if selector.Changed() {
						for _, speed := range []float64{.75, 1, 1.25, 1.5, 2} {
							if label == fmt.Sprintf("%g×", speed) {
								v.Playback.Speed = speed
							}
						}
					}
					if ui.Button(c, v.text("停止回放", "Stop playback")).Disabled(v.Playback.SegmentID == "").Clicked() {
						v.Playback.Stop()
					}
					if v.Playback.Error != nil {
						ui.Text(c, v.text("无法回放，请检查原文件是否仍存在。", "Playback failed. Check that the original file is still available.")).FillWidth().Role(ui.RoleAlert).TextColor(c.Theme().Danger)
					}
				})
			}
			ui.Text(c, v.msg("heroCopy")).FontSize(12).TextColor(c.Theme().TextMuted)
			ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
				for _, key := range []string{"aiSummary", "viewNotes", "exportBundle", "exportTranscript", "exportNotes", "exportWord"} {
					kind := map[string]domain.TextExportKind{"exportBundle": domain.ExportBundle, "exportTranscript": domain.ExportTranscript, "exportNotes": domain.ExportNotes, "exportWord": domain.ExportWord}[key]
					disabled := kind == "" || v.Actions == nil || (v.Actions != nil && v.Actions.Busy)
					if key == "viewNotes" {
						disabled = v.OpenNotes == nil || job.Source != "local"
					}
					if key == "aiSummary" {
						disabled = v.OpenSummary == nil || job.Source != "local" || len(segments) == 0
					}
					if key == "exportWord" {
						disabled = disabled || !v.WordExportEnabled || job.Source != "local"
					}
					caption := v.msg(key)
					if key == "exportBundle" && v.Actions != nil && v.Actions.Exporting {
						caption = v.msg("exporting")
					}
					button := ui.Button(c, caption).Disabled(disabled).FontSize(12)
					if key == "aiSummary" || key == "exportBundle" {
						button.Background(c.Theme().Accent).TextColor(c.Theme().AccentText)
					}
					if button.Clicked() {
						if key == "viewNotes" {
							v.OpenNotes(job.Title)
						} else if key == "aiSummary" {
							v.OpenSummary(job.Title)
						} else {
							v.Actions.Export(kind, job.Title, v.Locale)
						}
					}
				}
			})
			if v.Actions != nil {
				if v.Actions.Error != nil {
					ui.Text(c.Key("operation-error"), v.text("操作失败，请重试。", "The operation failed. Please retry.")).TextColor(c.Theme().Danger).Role(ui.RoleAlert).Selectable()
				}
				if v.Actions.Exported {
					ui.Text(c.Key("exported"), v.text("文件已导出。", "File exported.")).TextColor(c.Theme().Success).Role(ui.RoleStatus)
				}
			}
			if r.SummarySourceChanged {
				ui.Text(c, v.text("逐字稿已修改，当前纪要基于旧内容；请核对或主动重新整理。", "The transcript has changed. These notes use earlier content; review them or generate a new summary.")).FillWidth().TextColor(c.Theme().Warning).Role(ui.RoleStatus)
			}
			ui.Row(c).FillWidth().Gap(12).Wrap().Children(func() {
				for _, item := range []struct {
					key   string
					value int
				}{{"transcriptCount", len(segments)}, {"summaryCount", len(r.SummaryRuns)}, {"fileCount", len(job.SourceFiles)}, {"durationMinutes", int(job.DurationMinutes)}} {
					ui.Text(c, v.format(item.key, map[string]any{"count": item.value})).FontSize(11).TextColor(c.Theme().TextMuted)
				}
				hotwords := strings.Join(job.Hotwords, "、")
				if hotwords == "" {
					hotwords = v.msg("notConfigured")
				}
				ui.Text(c, v.format("hotwords", map[string]any{"value": hotwords})).FontSize(11).TextColor(c.Theme().TextMuted)
				note := "notesEmpty"
				if r.Summary.Overview != "" {
					note = "notesReady"
				}
				ui.Text(c, v.msg(note)).FontSize(11).TextColor(c.Theme().TextMuted)
				activeSummary := false
				if activeID := r.Job.ActiveSummaryRunID; activeID != nil {
					for _, run := range r.SummaryRuns {
						if run.ID == *activeID {
							activeSummary = true
							break
						}
					}
				}
				activeSummaryStatus := "summaryEmpty"
				if activeSummary {
					activeSummaryStatus = "activeResultReady"
				}
				ui.Text(c, v.msg(activeSummaryStatus)).FontSize(11).TextColor(c.Theme().TextMuted)
			})
		})
	}
	body := ui.Column(c).FillWidth().Grow(1).MinHeight(0).Gap(12)
	if !v.Embedded {
		body.Padding(12).Border(1, palette(c).Separator).Radius(10).Background(palette(c).Panel)
	}
	body.Children(func() {
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, v.msg("transcript")).FontSize(16).Grow(1).Role(ui.RoleHeading).Level(2)
			if ui.TextInput(c, &v.query).Width(200).Placeholder(v.msg("searchPlaceholder")).Label(v.msg("searchPlaceholder")).Changed() {
				v.sourceSegmentID = ""
				v.transcript = ui.ListState{}
			}
			if v.Embedded && v.ToggleNotes != nil {
				if ui.Button(c, v.text("整理纪要", "Meeting notes")).Disabled(job.Source != "local").Clicked() {
					v.ToggleNotes()
				}
			}
		})

		if v.Embedded && v.Playback != nil && job.Source == "local" && (v.Playback.SegmentID != "" || v.Playback.Error != nil) {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				label := fmt.Sprintf("%g×", v.Playback.Speed)
				if selectControl(c, &label, []string{"0.75×", "1×", "1.25×", "1.5×", "2×"}).Width(90).Label(v.text("回放速度", "Playback speed")).Changed() {
					for _, speed := range []float64{.75, 1, 1.25, 1.5, 2} {
						if label == fmt.Sprintf("%g×", speed) {
							v.Playback.Speed = speed
						}
					}
				}
				if v.Playback.SegmentID != "" && ui.Button(c, v.text("停止回放", "Stop playback")).Clicked() {
					v.Playback.Stop()
				}
				if v.Playback.Error != nil {
					ui.Text(c, v.text("无法回听，请检查原文件。", "Playback failed. Check the original file.")).FillWidth().TextColor(c.Theme().Danger).Role(ui.RoleAlert)
				}
			})
		}
		if v.OpenPeople == nil && v.People != nil && v.People.Original != nil && v.People.All {
			v.personSelector(c, true)
		}
		if job.DiarizationStatus == "legacy_unverified" && len(segments) > 0 && segments[0].Speaker != nil {
			ui.Text(c, v.msg("legacySpeakerNotice")).FontSize(12).TextColor(c.Theme().Warning)
		}
		options, _ := v.transcriptData(segments)
		values := []string{""}
		labels := []string{fmt.Sprintf("%s %d", v.msg("allSpeakers"), len(segments))}
		for _, option := range options {
			values = append(values, option.label)
			labels = append(labels, fmt.Sprintf("%s %d", option.label, option.count))
		}
		ui.ScrollHorizontal(c).FillWidth().MinWidth(0).Label(v.text("讲话人筛选", "Speaker filter")).Children(func() {
			previous := v.speaker
			segmentedControl(c, &v.speaker, values, labels...).Label(v.msg("allSpeakers"))
			if v.speaker != previous {
				v.transcript = ui.ListState{}
			}
		})
		_, visible := v.transcriptData(segments)
		if v.sourceSegmentID != "" {
			visible = nil
			for _, segment := range segments {
				if segment.ID == v.sourceSegmentID {
					visible = []domain.Segment{segment}
					break
				}
			}
			if ui.Button(c, v.text("返回全部原文", "Show all transcript")).AlignSelf(ui.Start).Clicked() {
				v.sourceSegmentID = ""
				v.query = ""
				if v.sourceReturning {
					v.sourceReturning = false
					v.query, v.speaker = v.sourceReturnQuery, v.sourceReturnSpeaker
					v.transcript.ScrollTo(v.sourceReturnRow, ui.Start)
				}
			}
		}
		if len(visible) == 0 {
			ui.Text(c, v.msg("emptyFilteredTranscript")).TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
			return
		}
		ui.List(c, &v.transcript, len(visible), func(i int) {
			segment := visible[i]
			ui.Column(c.Key(segment.ID)).FillWidth().Padding(8).Gap(6).Children(func() {
				tools := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10)
				tools.Children(func() {
					if v.Embedded && (v.People != nil || job.Source == "local") {
						v.segmentTools(c, r, segment)
						return
					}

					busy := !v.EditingEnabled || v.Actions == nil || !v.canRenameSpeaker || !meetingOperationAvailable(job.Source, v.RemoteCapabilities, "transcript.speakers.rename") || (v.Actions != nil && v.Actions.Busy)
					if v.editingSegment == segment.ID {
						input := ui.TextInput(c, &v.draftSpeaker).Width(190).Placeholder(v.msg("speakerInputPlaceholder")).Label(v.msg("speakerInputPlaceholder")).Disabled(busy).AutoFocus()
						if input.Shortcut(0, ui.KeyEscape) {
							v.clearSpeakerEdit()
						}
						save := textButton(c, presentation.Message(v.Locale, "common.save")).Disabled(busy || strings.TrimSpace(v.draftSpeaker) == "")
						if (save.Clicked() || input.Submitted()) && !busy && strings.TrimSpace(v.draftSpeaker) != "" {
							v.Actions.Rename(v.originalSpeaker, v.draftSpeaker, v.Locale)
							v.clearSpeakerEdit()
						}
						if textButton(c, presentation.Message(v.Locale, "common.cancel")).Disabled(busy).Clicked() {
							v.clearSpeakerEdit()
						}
					} else {
						ui.Text(c, v.speakerLabel(segment)).MinWidth(0).FontSize(12).Padding(3, 8).Radius(5).Background(palette(c).Selected).TextColor(palette(c).NavAccent)
						edit := textButton(c.Key("edit-speaker"), presentation.Message(v.Locale, "common.edit")).Shrink(0).Disabled(busy)
						if v.focusSpeakerSegment == segment.ID {
							edit.Focus()
							v.focusSpeakerSegment = ""
						}
						if edit.Clicked() {
							v.editingSegment = segment.ID
							v.originalSpeaker = ""
							if segment.Speaker != nil {
								v.originalSpeaker = strings.TrimSpace(*segment.Speaker)
							}
							v.draftSpeaker = v.originalSpeaker
						}
					}
					ui.Row(c).Grow(1)
					// Preserve the original timeline's mm:ss clock (wraps after 60 minutes).
					ui.Text(c, fmt.Sprintf("%02d:%02d - %02d:%02d", segment.StartMS/60000%60, segment.StartMS/1000%60, segment.EndMS/60000%60, segment.EndMS/1000%60)).Shrink(0).FontSize(12).TextColor(c.Theme().TextMuted)
				})
				if v.editingSegment == segment.ID && tools.Shortcut(0, ui.KeyEscape) {
					v.clearSpeakerEdit()
				}
				v.segmentCorrection(c, r, segment)
				separator(c)
			})
		}).Grow(1).MinHeight(0).Focusable().Label(v.msg("transcript"))
	})
}
func (v *ResultView) clearSpeakerEdit() {
	v.focusSpeakerSegment = v.editingSegment
	v.editingSegment, v.originalSpeaker, v.draftSpeaker = "", "", ""
}
func (v *ResultView) closeAction(c *ui.Context) {
	if v.Close != nil && textButton(c, presentation.Message(v.Locale, "common.closeWindow")).Clicked() {
		v.Close()
	}
}
func (v *ResultView) speakerLabel(segment domain.Segment) string {
	if segment.Speaker != nil && strings.TrimSpace(*segment.Speaker) != "" {
		label := strings.TrimSpace(*segment.Speaker)
		if v.Embedded && segment.Person == nil {
			if number, err := strconv.Atoi(label); err == nil && number >= 0 && number < 1000 {
				return fmt.Sprintf(v.text("讲话人 %d", "Speaker %d"), number+1)
			}
		}
		return label
	}
	return presentation.Message(v.Locale, "common.unknownSpeaker")
}

func (v *ResultView) transcriptData(segments []domain.Segment) ([]transcriptFilterOption, []domain.Segment) {
	query := strings.ToLower(strings.TrimSpace(v.query))
	var segmentData *domain.Segment
	if len(segments) > 0 {
		segmentData = &segments[0]
	}
	cache := &v.transcriptCache
	if cache.locale != v.Locale || cache.segmentData != segmentData || cache.segmentCount != len(segments) {
		options := make([]transcriptFilterOption, 0, 4)
		optionIndexes := make(map[string]int, 4)
		for _, segment := range segments {
			label := v.speakerLabel(segment)
			if optionIndex, ok := optionIndexes[label]; ok {
				options[optionIndex].count++
			} else {
				optionIndexes[label] = len(options)
				options = append(options, transcriptFilterOption{label: label, count: 1})
			}
		}
		*cache = transcriptCache{locale: v.Locale, segmentData: segmentData, segmentCount: len(segments), options: options}
	}
	if cache.valid && cache.query == query && cache.speaker == v.speaker {
		return cache.options, cache.visible
	}
	if query == "" && v.speaker == "" {
		cache.query, cache.speaker, cache.visible, cache.valid = query, v.speaker, segments, true
		return cache.options, cache.visible
	}
	if query != "" && cache.searchable == nil {
		cache.searchable = make([]string, len(segments))
		for index, segment := range segments {
			speaker := ""
			if segment.Speaker != nil {
				speaker = *segment.Speaker
			}
			cache.searchable[index] = strings.ToLower(speaker + " " + segment.Text)
		}
	}
	visible := make([]domain.Segment, 0, len(segments))
	for index, segment := range segments {
		if v.speaker != "" && v.speakerLabel(segment) != v.speaker {
			continue
		}
		if query != "" && !strings.Contains(cache.searchable[index], query) {
			continue
		}
		visible = append(visible, segment)
	}
	cache.query, cache.speaker, cache.visible, cache.valid = query, v.speaker, visible, true
	return cache.options, cache.visible
}
