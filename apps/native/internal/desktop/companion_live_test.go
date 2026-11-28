package desktop

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/domain"
)

func TestCompanionLiveCaptionFitsAbovePetAndFollowsNewestWords(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, dark := range []bool{false, true} {
			live := &client.LiveController{Snapshot: domain.LiveSnapshot{Session: domain.LiveSession{ID: "current", State: "listening"}}}
			view := &PetView{Client: &client.PetController{Settings: &domain.PetSettings{Muted: true, FocusModeEnabled: true}}, Live: live, Locale: locale}
			var displayed string
			tester := ui.NewTesterWith(func(c *ui.Context) {
				displayed = companionCaptionTail(c, live.CompanionCaption().Text)
				view.companion(c, "Idle prompt", c.Now().Add(time.Minute), nil, nil)
			}, companionWidth, companionHeight, ui.TesterOptions{Dark: dark})
			if tester.HasText("Idle prompt") {
				t.Fatal("idle chatter covered a live session before speech")
			}
			for _, text := range []string{"正在说话。", "Words arriving now.", strings.Repeat("很长的实时语音内容", 45) + "最后说到这里。", strings.Repeat("Continuous speech with words. ", 40) + "The newest words.", strings.Repeat("W", 600) + "END"} {
				live.Snapshot.Partial = &domain.LiveSegment{SessionID: "current", ID: 1, Text: text}
				tester.Frame()
				bubble, ok := tester.Find(view.text("实时转写", "Live transcript"))
				if !ok || bubble.X < 0 || bubble.X+bubble.W > companionWidth || bubble.Y+bubble.H > float32(companionSprite.Y) {
					t.Fatal("live bubble exceeded the existing pet geometry", bubble)
				}
				if !utf8.ValidString(displayed) || displayed == "" || !strings.HasSuffix(text, strings.TrimPrefix(displayed, "…")) || tester.HasText("Idle prompt") {
					t.Fatal("live bubble did not keep the latest readable words")
				}
			}
			live.Snapshot.Session.State = "completed"
			tester.Frame()
			if _, ok := tester.Find(view.text("实时转写", "Live transcript")); ok || !tester.HasText("Idle prompt") {
				t.Fatal("ending live capture did not restore the ordinary pet")
			}
		}
	}
}

func TestCompanionCaptionInvalidatesAllPetsOnlyOnDisplayChanges(t *testing.T) {
	live := &client.LiveController{Snapshot: domain.LiveSnapshot{Session: domain.LiveSession{ID: "current", State: "listening"}}}
	view := &PetView{Client: &client.PetController{}, Live: live}
	companions := newCompanions(view, func(context.Context, int, int) error { return nil })
	defer companions.close()
	primary, extra := &companionLifecycleWindow{}, &companionLifecycleWindow{}
	companions.windows[0], companions.windows[1] = primary, extra
	companions.updateLiveCaption()
	before := primary.invalidations
	live.Snapshot.Level, live.Snapshot.Revision = .5, 3
	companions.updateLiveCaption()
	if primary.invalidations != before {
		t.Fatal("meter-only events repainted caption windows")
	}
	live.Snapshot.Partial = &domain.LiveSegment{SessionID: "current", ID: 1, Text: "New speech"}
	companions.updateLiveCaption()
	if primary.invalidations != before+1 || extra.invalidations != primary.invalidations {
		t.Fatal("partial speech did not reach every companion")
	}
	live.Snapshot.Session.State = "failed"
	companions.updateLiveCaption()
	if primary.invalidations != before+2 || companions.caption.Text != "" {
		t.Fatal("failed session left speech on the desktop")
	}
}
