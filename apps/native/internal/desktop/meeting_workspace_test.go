package desktop

import (
	"context"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
)

type meetingPeopleFixture struct{}

func (meetingPeopleFixture) SpeakerMembers(context.Context) ([]domain.MeetingMember, error) {
	return []domain.MeetingMember{{ID: "one", Name: "Namesake", Department: "Research"}, {ID: "two", Name: "Namesake", Department: "Operations"}}, nil
}
func (meetingPeopleFixture) AssignSpeaker(context.Context, domain.SpeakerAssignment) error {
	return nil
}

func embeddedMeetingFixture(t *testing.T, locale string) *meetingWorkspace {
	t.Helper()
	view := resultParityView(locale, 20)
	view.Embedded = true
	view.Client.Result.Job.Title = localized(locale, "产品例会", "Product meeting")
	view.Client.Result.Job.OverallStatus = "completed"
	view.Client.Result.Job.Source = "local"
	view.Client.Result.Summary = domain.Summary{}
	view.Actions = client.NewResultActions(correctionViewPort{}, nil, nil, func(f func()) { f() }, func() {}, nil)
	preferences := domain.DefaultUIPreferences()
	preferences.Locale = locale
	view.Preferences = preferences
	m := &meetingWorkspace{result: view, source: "local", id: view.Client.Result.Job.ID, back: func() {}, narrow: "transcript", exportKind: "transcript"}
	m.notes = &NotesView{Client: view.Client, Preferences: preferences}
	m.notes.Editor = client.NewNotes(nil, func(f func()) { f() }, func() {}, func() {})
	view.ToggleNotes = m.toggleNotes
	view.People = &client.SpeakerPeopleController{}
	m.summary = &SummaryView{Client: &client.SummaryController{Options: application.SummaryOptions{}}, Locale: locale, Compact: true}
	t.Cleanup(func() { view.Actions.Close(); m.notes.Editor.Close() })
	return m
}
func TestEmbeddedMeetingTranscriptNotesAndExportShareOneView(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, width := range []int{960, 1280} {
			t.Run(fmt.Sprintf("%s/%d", locale, width), func(t *testing.T) {
				m := embeddedMeetingFixture(t, locale)
				// Test the production shell's actual content width, not only a full-window pane.
				shell := Shell{Locale: locale, Route: "/jobs/" + m.id, Preferences: m.result.Preferences, Content: m.View}
				tester := ui.NewTester(shell.View, width, 800)
				if !tester.HasText(m.result.displaySegments[0].Text) {
					t.Fatal("opening meeting did not show transcript")
				}
				if tester.HasText(m.result.msg("exportBundle")) {
					t.Fatal("legacy export row still shown")
				}
				if err := tester.Click(m.text("整理纪要", "Meeting notes")); err != nil {
					t.Fatal(err)
				}
				if width == 960 && !tester.HasText(m.text("逐字稿", "Transcript")) {
					t.Fatal("narrow content switch missing")
				}
				if !tester.HasText(m.text("未配置 AI 服务，你仍可手动编写和导出。", "No AI service configured. You can still write and export notes.")) {
					t.Fatal("no-AI path missing")
				}
				if err := tester.Click(m.text("手动编写", "Write notes")); err != nil {
					t.Fatal(err)
				}
				m.notes.Editor.Overview = "Synthetic unsaved notes"
				tester.Frame()
				if err := tester.Click(m.text("收起", "Collapse")); err != nil {
					t.Fatal(err)
				}
				if !m.notes.Editor.Editing || m.notes.Editor.Overview != "Synthetic unsaved notes" {
					t.Fatal("collapse discarded notes")
				}
				if err := tester.Click(m.text("导出", "Export")); err != nil {
					t.Fatal(err)
				}
				if !tester.HasText(m.text("导出已保存版本", "Export saved version")) {
					t.Fatal("export did not distinguish unsaved version")
				}
			})
		}
	}
}

func TestMeetingWorkspaceUsesSharedContentWidth(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, width := range []int{960, 1280, 1640, 2560} {
			for _, pane := range []string{"", "notes"} {
				t.Run(fmt.Sprintf("%s/%d/%s", locale, width, pane), func(t *testing.T) {
					m := embeddedMeetingFixture(t, locale)
					m.pane, m.narrow = pane, pane
					shell := Shell{Locale: locale, Route: "/jobs/" + m.id, Preferences: m.result.Preferences, Content: m.View}
					tester := ui.NewTester(shell.View, width, 900)
					for _, collapsed := range []bool{false, true} {
						if collapsed {
							if err := tester.Click(shell.msg("shell.collapseMenu")); err != nil {
								t.Fatal(err)
							}
						}
						navigationWidth := float32(presentation.SidebarWidth)
						if collapsed {
							navigationWidth = presentation.ActivityBarWidth
						}
						available := float32(width) - navigationWidth - shellContentPaddingX
						contentWidth := min(float32(shellContentMaxWidth), available)
						left := navigationWidth + shellContentPaddingX + (available-contentWidth)/2
						right := left + contentWidth
						heading, found := tester.AccessByRole(ui.RoleHeading, m.result.Client.Result.Job.Title)
						export, hasExport := tester.AccessByRole(ui.RoleButton, m.text("导出", "Export"))
						if !found || !hasExport || heading.Offscreen || export.Offscreen ||
							math.Abs(float64(heading.Bounds.X-left)) > 1 || math.Abs(float64(export.Bounds.X+export.Bounds.W-right)) > 1 {
							t.Fatalf("meeting content must be centered within the shared maximum width (collapsed=%v): heading=%+v export=%+v want=[%.1f, %.1f]", collapsed, heading.Bounds, export.Bounds, left, right)
						}
						transcriptVisible := pane == "" || contentWidth >= 860
						if transcriptVisible {
							list, ok := tester.AccessByRole(ui.RoleList, m.result.msg("transcript"))
							if !ok || list.Offscreen || list.Bounds.X < left-1 || list.Bounds.X+list.Bounds.W > right+1 {
								t.Fatal("transcript escaped the meeting content bounds", list)
							}
						}
						if pane != "" {
							close, ok := tester.AccessByRole(ui.RoleButton, m.text("收起", "Collapse"))
							if !ok || close.Offscreen || close.Bounds.X < left || close.Bounds.X+close.Bounds.W > right+1 {
								t.Fatal("notes pane escaped the meeting content bounds", close)
							}
						}
					}
				})
			}
		}
	}
}

func TestMeetingWorkspaceVisualReview(t *testing.T) {
	directory := os.Getenv("LIBERTY_MEETING_UI_REVIEW")
	if !filepath.IsAbs(directory) {
		t.Skip("synthetic review directory required")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, dark := range []bool{false, true} {
			for _, width := range []int{960, 1280, 1440, 2560} {
				m := embeddedMeetingFixture(t, locale)
				m.result.Client.Result.Summary = domain.Summary{Overview: localized(locale, "本次会议确定逐字稿优先，在同一工作区完成回听、校对、纪要整理与导出。", "The meeting agreed to show the transcript first and keep correction, notes and export together."), Decisions: []string{localized(locale, "统一会议入口", "Unify the meeting entry")}}
				m.pane, m.narrow = "notes", "notes"
				shell := Shell{Locale: locale, Route: "/jobs/" + m.id, Preferences: m.result.Preferences, Content: m.View}
				tester := ui.NewTesterWith(shell.View, width, 800, ui.TesterOptions{Dark: dark})
				name := fmt.Sprintf("workspace-%s-%d-%v.png", locale, width, dark)
				f, err := os.Create(filepath.Join(directory, name))
				if err != nil {
					t.Fatal(err)
				}
				if err = png.Encode(f, tester.Image()); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}

func TestNativePeopleSelectorKeepsGroupAndSingleSegmentScopes(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		m := embeddedMeetingFixture(t, locale)
		callbacks := make(chan func(), 8)
		m.result.People = client.NewSpeakerPeople(meetingPeopleFixture{}, func(fn func()) { callbacks <- fn }, func() {}, func() {})
		defer m.result.People.Close()
		m.result.OpenPeople = func() { m.pane, m.narrow = "people", "people" }
		shell := Shell{Locale: locale, Route: "/jobs/" + m.id, Preferences: m.result.Preferences, Content: m.View}
		tester := ui.NewTester(shell.View, 1280, 800)
		label := m.result.text("设置讲话人：", "Set speaker: ") + "Speaker 0"
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		(<-callbacks)()
		tester.Frame()
		if !m.result.People.All || m.pane != "people" {
			t.Fatal("group selector did not open in current meeting")
		}
		selector := m.result.text("讲话人", "Speaker")
		if err := tester.Click(selector); err != nil {
			t.Fatal(err)
		}
		tester.Key(0, ui.KeyDown)
		tester.Key(0, ui.KeyEnter)
		if m.result.People.MemberID != "one" {
			t.Fatal("directory selection lost identity", m.result.People.MemberID)
		}
		if err := tester.Click(m.text("取消", "Cancel")); err != nil {
			t.Fatal(err)
		}
		m.pane = ""
		tester.Frame()
		if err := tester.Click(m.text("校对此句", "Correct segment")); err != nil {
			t.Fatal(err)
		}
		(<-callbacks)()
		tester.Frame()
		if m.result.People.All || m.result.Actions.Correction == nil {
			t.Fatal("single correction used group scope")
		}
		if _, ok := tester.AccessByRole(ui.RoleTextField, m.text("自定义姓名", "Custom name")); !ok {
			t.Fatal("custom name input missing")
		}
	}
}

func TestHistoryCancelDoesNotAdvanceMeetingEntry(t *testing.T) {
	view := NewMeetings(&client.Controller{}, "en-US")
	m := embeddedMeetingFixture(t, "en-US")
	m.id = "job-1700000000000-1"
	m.source = "local"
	w := &Workspace{view: view, meeting: m, meetings: &workspaceJobsService{}, tab: "/jobs/" + m.id}
	w.navigation.Visit(client.NavigationEntry{Path: "/jobs/job-1700000000000-2", DetailSource: "local", Meeting: true})
	w.navigation.Visit(w.navigationEntry())
	entry, ok := w.navigation.Peek(-1, w.canRevisit)
	if !ok || entry.Path != "/jobs/job-1700000000000-2" {
		t.Fatal("history peek lost destination")
	}
	if !w.navigation.CanTravel(-1, w.canRevisit) || w.navigation.CanTravel(1, w.canRevisit) {
		t.Fatal("peek advanced history")
	}
}
