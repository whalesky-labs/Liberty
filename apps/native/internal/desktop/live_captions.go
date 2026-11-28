package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/desktop/presentation"
	"liberty.local/liberty/internal/domain"
)

var liveCaptionFollow = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}

func stateHasLiveCaptions(snapshot domain.LiveSnapshot) bool {
	return snapshot.Session.SegmentCount > 0 || len(snapshot.Segments) > 0
}

// The live feed follows new and growing rows only while the reader is at the
// bottom. Stable segment keys preserve their place when the bounded snapshot
// drops old rows or a partial becomes final.
func (v *LiveView) captionFeed(c *ui.Context) {
	s := v.Client
	snapshot := s.Snapshot
	segments, partial := snapshot.Segments, snapshot.Partial
	if v.feedSession != snapshot.Session.ID {
		v.feed = ui.ListState{}
		v.feedSession = snapshot.Session.ID
	}
	v.feed.FollowEnd = true
	v.feed.FollowAnimation = &liveCaptionFollow
	count := len(segments)
	if partial != nil {
		count++
	}
	v.feed.Key = func(index int) any {
		if index < len(segments) {
			return segments[index].ID
		}
		return partial.ID
	}
	ui.Column(c.Key("live-caption-feed")).Fill().MinHeight(0).Clip().Children(func() {
		ui.List(c.Key("live-caption-list"), &v.feed, count, func(index int) {
			if index < len(segments) {
				v.captionFeedRow(c, segments[index], false, snapshot.Session.Translate)
			} else {
				v.captionFeedRow(c, *partial, true, snapshot.Session.Translate)
			}
		}).Fill().MinHeight(0).Label(v.text("滚动字幕", "Caption feed"))
		if count > 0 && !v.feed.AtEnd() {
			label := v.text("回到最新", "Back to latest")
			button := ui.ButtonBase(c.Key("live-caption-latest")).Absolute().Right(8).Bottom(8).
				Size(36, 36).Radius(18).Background(palette(c).Content).Label(label).Tooltip(label).Center().Children(func() {
				ui.Icon(c, presentation.Icon("chevronDown")).Size(16, 16).TextColor(c.Theme().TextMuted)
			})
			if button.Clicked() {
				v.feed.ScrollToEnd()
			}
		}
	})
}

func (v *LiveView) captionFeedRow(c *ui.Context, segment domain.LiveSegment, partial, translate bool) {
	ui.Column(c).FillWidth().Padding(14, 20).Gap(7).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, liveStamp(segment.StartMS)).FontSize(12).TextColor(c.Theme().TextMuted)
			if partial {
				ui.Text(c, v.text("识别中…", "Recognizing…")).FontSize(12).TextColor(palette(c).NavAccent)
			}
		})
		textColor := c.Theme().Text
		if partial {
			textColor = c.Theme().TextMuted
		}
		ui.Text(c, segment.Text).FillWidth().FontSize(17).TextColor(textColor).Selectable()
		if !partial && translate {
			if segment.Translation != "" {
				ui.Text(c, segment.Translation).FillWidth().FontSize(16).TextColor(palette(c).NavAccent).Selectable()
			} else {
				label := v.text("正在翻译…", "Translating…")
				if segment.TranslationState == "failed" {
					label = v.text("译文待补充，可在完整字幕中重试。", "Translation pending. Retry from full captions.")
				}
				ui.Text(c, label).FillWidth().FontSize(13).TextColor(c.Theme().TextMuted)
			}
		}
	})
}
