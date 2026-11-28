package desktop

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/domain"
)

func compactQueueFixture(locale string, count int) *Meetings {
	jobs := queueParityJobs("local", count)
	for i := range jobs {
		jobs[i].Title = fmt.Sprintf("%s %02d", localized(locale, "合成会议", "Synthetic meeting"), i+1)
	}
	page := domain.QueryJobs(jobs, domain.QueueQuery{Source: "local"})
	view := NewMeetings(&client.Controller{State: client.State{Jobs: page.Items, Page: page}, ResultController: &client.ResultController{}}, locale)
	view.Compact = true
	view.OpenDetail, view.OpenResult, view.NewJob = func(string) {}, func(string, string) {}, func() {}
	return view
}

func TestCompactQueueFitsContentAndKeepsTitlesAligned(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, size := range []struct{ width, height, count int }{{960, 760, 1}, {1440, 960, 1}, {2560, 1520, 1}, {1440, 960, 3}} {
			t.Run(fmt.Sprintf("%s/%dx%d/%d", locale, size.width, size.height, size.count), func(t *testing.T) {
				view := compactQueueFixture(locale, size.count)
				shell := Shell{Locale: locale, Route: "/jobs", Preferences: domain.DefaultUIPreferences(), Content: view.View}
				tester := ui.NewTesterWith(shell.View, size.width, size.height, ui.TesterOptions{Dark: locale == "zh-CN"})
				for _, job := range view.Client.Jobs {
					title, titleOK := tester.Find(job.Title)
					meta, metaOK := tester.Find(fmt.Sprintf("%s · %d %s", createdText(locale, job.CreatedAt), job.DurationMinutes, view.text("分钟", "min")))
					if !titleOK || !metaOK || title.W <= 0 || meta.W <= 0 || math.Abs(float64(title.X-meta.X)) > 1 || meta.Y <= title.Y {
						t.Errorf("title and metadata must share a left edge: title=%+v meta=%+v", title, meta)
					}
				}
				last := view.Client.Jobs[len(view.Client.Jobs)-1]
				meta, _ := tester.Find(fmt.Sprintf("%s · %d %s", createdText(locale, last.CreatedAt), last.DurationMinutes, view.text("分钟", "min")))
				previous, ok := tester.AccessByRole(ui.RoleButton, view.msg("previousPage"))
				if !ok || previous.Offscreen || previous.Bounds.Y < meta.Y+meta.H || previous.Bounds.Y > meta.Y+meta.H+40 {
					t.Errorf("pagination must follow the last row without a blank filler: last=%+v pagination=%+v", meta, previous.Bounds)
				}
				captureParity(t, tester, fmt.Sprintf("compact-queue-%s-%d-%d", locale, size.width, size.count))
			})
		}
	}
}

func TestCompactQueueScrollsWithoutLosingFooterOrActions(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		t.Run(locale, func(t *testing.T) {
			view := compactQueueFixture(locale, 12)
			last := &view.Client.Jobs[len(view.Client.Jobs)-1]
			last.Title = strings.Repeat(localized(locale, "合成会议的完整长标题 ", "Full synthetic meeting title "), 12)
			last.OverallStatus = "completed"
			opened := ""
			view.OpenResult = func(id, _ string) { opened = id }
			shell := Shell{Locale: locale, Route: "/jobs", Preferences: domain.DefaultUIPreferences(), Content: view.View}
			tester := ui.NewTesterWith(shell.View, 960, 600, ui.TesterOptions{Dark: locale == "zh-CN"})
			first, ok := tester.AccessByRole(ui.RoleButton, view.text("打开会议：", "Open meeting: ")+view.Client.Jobs[0].Title)
			if !ok || first.Offscreen {
				t.Fatal("first row is not visible", first)
			}
			tester.Scroll(first.Bounds.X+30, first.Bounds.Y+10, 0, 2000)
			tester.Frame()
			label := view.text("打开会议：", "Open meeting: ") + last.Title
			action, actionOK := tester.AccessByRole(ui.RoleButton, label)
			more, moreOK := tester.Access(view.text("更多操作：", "More actions: ") + last.Title)
			footer, footerOK := tester.AccessByRole(ui.RoleButton, view.msg("nextPage"))
			if !actionOK || !moreOK || !footerOK || action.Offscreen || more.Offscreen || footer.Offscreen || action.Bounds.W < 100 || action.Bounds.X+action.Bounds.W > more.Bounds.X || more.Bounds.X+more.Bounds.W > 952 || action.Bounds.Y+action.Bounds.H > footer.Bounds.Y || footer.Bounds.Y+footer.Bounds.H > 576 {
				t.Fatalf("scrolled row or footer escaped the viewport: action=%+v more=%+v footer=%+v", action.Bounds, more.Bounds, footer.Bounds)
			}
			captureParity(t, tester, "compact-queue-scrolled-"+locale)
			if err := tester.Click(label); err != nil || opened != last.ID {
				t.Fatalf("row did not open its result: err=%v opened=%q", err, opened)
			}
			opened = ""
			tester.Key(0, ui.KeyEnter)
			if opened != last.ID {
				t.Fatal("focused row did not open from the keyboard", opened)
			}
			page := domain.QueryJobs(queueParityJobs("local", 1), domain.QueueQuery{Source: "local"})
			view.Client.Jobs, view.Client.Page = page.Items, page
			tester.Frame()
			remaining, ok := tester.AccessByRole(ui.RoleButton, view.text("打开会议：", "Open meeting: ")+page.Items[0].Title)
			footer, _ = tester.AccessByRole(ui.RoleButton, view.msg("nextPage"))
			if !ok || remaining.Offscreen || footer.Offscreen || footer.Bounds.Y > remaining.Bounds.Y+remaining.Bounds.H+20 {
				t.Fatal("filtering a scrolled queue to one row kept the old height or offset", remaining.Bounds, footer.Bounds)
			}
		})
	}
}
