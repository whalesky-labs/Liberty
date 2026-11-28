package desktop

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
)

func liveFeedFixture() *client.LiveController {
	c := &client.LiveController{
		Request:  domain.LiveRequest{DeviceID: "synthetic", Translate: true, AutoDetect: true},
		Options:  application.LiveOptions{ModelReady: true, TranslationReady: true, Devices: []domain.AudioDevice{{ID: "synthetic", Name: "测试麦克风 / Test microphone"}}},
		Snapshot: domain.LiveSnapshot{Session: domain.LiveSession{ID: "feed-test", State: "listening", Translate: true}, Level: .04},
	}
	for i := int64(1); i <= 18; i++ {
		c.Snapshot.Segments = append(c.Snapshot.Segments, domain.LiveSegment{SessionID: "feed-test", ID: i, Revision: 1,
			StartMS: i * 5000, EndMS: i*5000 + 4000, Text: fmt.Sprintf("第 %d 句：今天先确认项目进度，再讨论下一步安排。", i),
			Translation: fmt.Sprintf("Phrase %d: Let's review our progress and discuss the next steps.", i), TranslationState: "completed"})
	}
	c.Snapshot.Session.SegmentCount = int64(len(c.Snapshot.Segments))
	return c
}

func TestLiveCaptionFeedFollowsAndPreservesReadingPosition(t *testing.T) {
	controller := liveFeedFixture()
	view := &LiveView{Client: controller, Locale: "zh-CN"}
	tester := ui.NewTesterWith(view.View, 980, 760, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if !view.feed.AtEnd() {
		t.Fatal("feed did not start at the latest caption")
	}
	last := controller.Snapshot.Segments[len(controller.Snapshot.Segments)-1]
	if _, ok := tester.Find(last.Translation); !ok {
		t.Fatal("latest translation is not visible")
	}
	control, _ := tester.Find("暂停")
	area, ok := tester.AccessByRole(ui.RoleList, "滚动字幕")
	if !ok || area.Bounds.Y <= control.Y+control.H || area.Bounds.H < 200 {
		t.Fatalf("feed does not have its own usable viewport below controls: %+v", area.Bounds)
	}
	x, y := area.Bounds.X+100, area.Bounds.Y+area.Bounds.H/2
	tester.Move(x, y)
	tester.Scroll(x, y, 0, -520)
	tester.Advance(time.Second)
	if view.feed.AtEnd() {
		t.Fatal("scrolling up did not leave follow mode")
	}
	first, _ := view.feed.Visible()
	anchor := controller.Snapshot.Segments[first+1]
	before, ok := tester.Find(anchor.Text)
	if !ok {
		t.Fatal("reading anchor is missing")
	}
	controller.Snapshot.Partial = &domain.LiveSegment{ID: 19, StartMS: 95000, Text: "新的字幕正在持续出现"}
	tester.Frame()
	controller.Snapshot.Segments = controller.Snapshot.Segments[2:]
	tester.Frame()
	after, ok := tester.Find(anchor.Text)
	if !ok || math.Abs(float64(after.Y-before.Y)) > 1 || view.feed.AtEnd() {
		t.Fatalf("new partial or bounded snapshot trimming moved the reader: before=%+v after=%+v", before, after)
	}
	if current, _ := tester.Find("暂停"); current != control {
		t.Fatal("scrolling captions moved the listening controls")
	}
	if err := tester.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	if !view.feed.AtEnd() {
		t.Fatal("back to latest did not restore following")
	}
	final := *controller.Snapshot.Partial
	final.Translation = "New captions keep appearing."
	final.TranslationState = "completed"
	controller.Snapshot.Partial = nil
	controller.Snapshot.Segments = append(controller.Snapshot.Segments, final)
	tester.Frame()
	if _, ok := tester.Find(final.Translation); !ok || !view.feed.AtEnd() {
		t.Fatal("finalizing the partial or adding its translation lost follow mode")
	}
	controller.Snapshot.Session.ID = "new-session"
	controller.Snapshot.Segments = []domain.LiveSegment{{ID: 1, Text: "新会话第一句", TranslationState: "pending"}}
	tester.Frame()
	if _, ok := tester.Find("新会话第一句"); !ok || !view.feed.AtEnd() {
		t.Fatal("a new session did not reset its feed")
	}
}

func TestLiveCaptionsHaveOneViewportAndFixedReviewActions(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, width := range []int{560, 980} {
			t.Run(fmt.Sprintf("%s/%d", locale, width), func(t *testing.T) {
				controller := liveFeedFixture()
				controller.Snapshot.Session.State = "completed"
				controller.Selected = &controller.Snapshot.Session
				controller.Segments = controller.Snapshot.Segments
				view := &LiveView{Client: controller, Locale: locale, mode: "review"}
				tester := ui.NewTester(view.View, width, 650)
				toolbar, _ := tester.Find("VTT")
				area, ok := tester.AccessByRole(ui.RoleList, view.text("字幕列表", "Captions"))
				if !ok || area.Bounds.Y <= toolbar.Y || area.Bounds.Y+area.Bounds.H > 650 || area.Bounds.H < 240 {
					t.Fatalf("review list is not constrained to the available height: %+v", area.Bounds)
				}
				footer, ok := tester.Find(view.text("补译失败片段", "Retry translations"))
				if !ok || footer.Y+footer.H > 650 {
					t.Fatal("review actions are outside the viewport")
				}
				tester.Scroll(area.Bounds.X+100, area.Bounds.Y+100, 0, 500)
				tester.Advance(time.Second)
				if current, _ := tester.Find("VTT"); current != toolbar {
					t.Fatal("scrolling the review moved export actions")
				}
				if current, _ := tester.Find(view.text("补译失败片段", "Retry translations")); current != footer {
					t.Fatal("scrolling the review moved footer actions")
				}
			})
		}
	}
}

func TestEmptyEndedLiveSessionDoesNotClaimSavedCaptions(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		controller := liveFeedFixture()
		controller.Snapshot = domain.LiveSnapshot{Session: domain.LiveSession{State: "completed"}}
		view := &LiveView{Client: controller, Locale: locale}
		tester := ui.NewTester(view.View, 780, 650)
		if _, ok := tester.Find(view.text("本次没有字幕", "No captions in this session")); ok {
			t.Fatal("empty caption feed still displays placeholder copy")
		}
		if _, ok := tester.Find(view.text("字幕已保留，可查看、编辑与导出。", "Your captions are saved for review and export.")); ok {
			t.Fatal("empty session claims saved captions")
		}
	}
}

func TestLiveStateExpressionsAndFeedVisuals(t *testing.T) {
	directory := os.Getenv("LIBERTY_NATIVE_LIVE_SCREENSHOT_DIR")
	write := func(name string, img image.Image) {
		t.Helper()
		if !filepath.IsAbs(directory) {
			return
		}
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		states := []string{"", "preparing", "listening", "paused", "stopping", "completed", "failed", "interrupted"}
		board := image.NewRGBA(image.Rect(0, 0, 1000, 540))
		seen := map[string][]byte{}
		for i, phase := range states {
			controller := &client.LiveController{Snapshot: domain.LiveSnapshot{Session: domain.LiveSession{State: phase}, Level: .06}}
			view := &LiveView{Client: controller, Locale: "zh-CN"}
			tester := ui.NewTesterWith(func(c *ui.Context) {
				ui.Column(c).Fill().Background(palette(c).Content).AlignItems(ui.Center).Children(func() {
					view.pickup(c, 220)
					ui.Text(c, liveStatus(view.Locale, phase)).FontSize(16)
				})
			}, 250, 270, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
			avatar := image.NewRGBA(image.Rect(0, 0, 250, 220))
			draw.Draw(avatar, avatar.Bounds(), tester.Image(), image.Point{}, draw.Src)
			for other, pixels := range seen {
				if sameLiveAvatarImage(pixels, avatar.Pix) {
					t.Fatalf("states %q and %q are visually identical", other, phase)
				}
			}
			seen[phase] = append([]byte(nil), avatar.Pix...)
			draw.Draw(board, image.Rect(i%4*250, i/4*270, (i%4+1)*250, (i/4+1)*270), tester.Image(), image.Point{}, draw.Src)
		}
		write(fmt.Sprintf("live-state-board-dark-%t.png", dark), board)
		for _, size := range [][2]int{{1440, 960}, {860, 690}} {
			controller := liveFeedFixture()
			view := &LiveView{Client: controller, Locale: "zh-CN"}
			shell := &Shell{Locale: view.Locale, Route: "/live", Version: "2.0.0-alpha.4", Preferences: domain.DefaultUIPreferences(), Content: view.View, TitlebarActions: view.titlebarActions}
			tester := ui.NewTesterWith(shell.View, size[0], size[1], ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
			area, ok := tester.AccessByRole(ui.RoleList, "滚动字幕")
			if !ok || area.Bounds.H < 160 || area.Bounds.Y+area.Bounds.H > float32(size[1]-presentation.StatusbarHeight) {
				t.Fatalf("caption viewport does not fit shell %v: %+v", size, area.Bounds)
			}
			write(fmt.Sprintf("live-feed-%d-dark-%t.png", size[0], dark), tester.Image())
			controller.Snapshot.Session.State = "completed"
			controller.Selected = &controller.Snapshot.Session
			controller.Segments = controller.Snapshot.Segments
			view.mode = "review"
			tester.Frame()
			write(fmt.Sprintf("live-review-%d-dark-%t.png", size[0], dark), tester.Image())
		}
	}
}
