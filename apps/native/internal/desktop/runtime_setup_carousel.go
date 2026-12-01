package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/desktop/presentation"
)

const setupSlideInterval = 6 * time.Second

var setupSlides = [...]struct{ titleZh, titleEn string }{
	{"从录音到逐字稿", "From audio to transcript"},
	{"按说话人回看讨论", "Follow the conversation"},
	{"把逐字稿导出为字幕", "From transcript to subtitles"},
}

type setupCarousel struct {
	index     int
	paused    bool
	next      time.Time
	changedAt time.Time
	direction float32
}

func (s *setupCarousel) selectSlide(index int, now time.Time) {
	if index != s.index {
		s.direction = 1
		if index < s.index && !(s.index == len(setupSlides)-1 && index == 0) {
			s.direction = -1
		}
		s.index, s.changedAt = index, now
	}
	s.next = now.Add(setupSlideInterval)
}

func (v *RuntimeView) setupSlides(c *ui.Context, title string, height float32) {
	state := &v.carousel
	now := c.Now()
	reduced := c.Preferences().ReduceMotion
	if state.paused || reduced || !c.WindowActive() {
		state.next = time.Time{}
	} else {
		if state.next.IsZero() {
			state.next = now.Add(setupSlideInterval)
		} else if !now.Before(state.next) {
			state.selectSlide((state.index+1)%len(setupSlides), now)
		}
		c.After(state.next.Sub(now))
	}
	p := palette(c)
	spacious := height >= 270
	titleSize, sampleGap := float32(22), float32(12)
	if spacious {
		titleSize, sampleGap = 28, 24
	}
	ui.Column(c.Key("setup-slides")).FillWidth().Height(height).Shrink(0).Radius(15, 15, 0, 0).
		Role(ui.RoleGroup).Label(localized(v.Locale, "会议功能介绍", "Meeting features")).
		Background(p.Panel).Clip().Padding(10, 24, 14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(3).DragWindow().Children(func() {
			ui.Image(c, presentation.Mascot.Still()).Size(26, 26)
			ui.Text(c, title).FontSize(13).FontWeight(600).Role(ui.RoleHeading).Level(1).Grow(1)
			for i, slide := range setupSlides {
				label := localized(v.Locale, slide.titleZh, slide.titleEn)
				button := ui.ButtonBase(c.Key(i)).Size(22, 28).Center().Radius(4).Label(label).Tooltip(label).AccessSelected(i == state.index)
				button.Children(func() {
					width, color := float32(5), c.Theme().TextMuted
					if i == state.index {
						width, color = 16, p.NavAccent
					}
					ui.Box(c).Width(width).Height(4).Radius(2).Background(color)
				})
				if button.Clicked() {
					state.selectSlide(i, now)
					c.After(0)
				}
			}
			if !reduced {
				label := localized(v.Locale, "暂停轮播", "Pause slideshow")
				if state.paused {
					label = localized(v.Locale, "继续轮播", "Resume slideshow")
				}
				control := ui.ButtonBase(c.Key("autoplay")).Size(28, 28).Center().Radius(5).Label(label).Tooltip(label)
				if control.Hovered() {
					control.Background(p.NavHover)
				}
				control.Children(func() {
					if state.paused {
						ui.Icon(c, presentation.Icon("forward")).Size(13, 13).TextColor(c.Theme().TextMuted)
					} else {
						ui.Row(c).Gap(3).Children(func() {
							for range 2 {
								ui.Box(c).Width(2).Height(10).Radius(1).Background(c.Theme().TextMuted)
							}
						})
					}
				})
				if control.Clicked() {
					state.paused = !state.paused
					state.next = time.Time{}
					c.After(0)
				}
			}
		})
		slide := setupSlides[state.index]
		body := ui.Column(c).FillWidth().Grow(1).Justify(ui.Center).Gap(sampleGap)
		const transition = 220 * time.Millisecond
		if elapsed := now.Sub(state.changedAt); !reduced && !state.changedAt.IsZero() && elapsed < transition {
			remaining := 1 - float32(elapsed)/float32(transition)
			body.Translate(state.direction*30*remaining*remaining, 0).Opacity(1 - remaining*.8)
			c.After(time.Second / 60)
		}
		body.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, localized(v.Locale, slide.titleZh, slide.titleEn)).FontSize(titleSize).FontWeight(600).Grow(1).Role(ui.RoleHeading).Level(2)
				ui.Text(c, localized(v.Locale, "会议示例", "Meeting sample")).FontSize(12).TextColor(c.Theme().TextMuted)
			})
			v.setupSlideSample(c, state.index, spacious)
		})
	})
}

func (v *RuntimeView) setupSlideSample(c *ui.Context, index int, spacious bool) {
	t := c.Theme()
	accent := palette(c).NavAccent
	quote := localized(v.Locale, "我们周五确认交付日期。", "Let’s confirm the delivery date on Friday.")
	row := func(label, text string, color ui.Color) {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, label).Width(80).FontSize(12).FontWeight(600).TextColor(color)
			ui.Text(c, text).Grow(1).Basis(0).FontSize(14)
		})
	}
	rowGap, waveformHeight := float32(10), float32(32)
	if spacious {
		rowGap, waveformHeight = 20, 56
	}
	ui.Column(c).FillWidth().Gap(rowGap).Justify(ui.Center).Children(func() {
		switch index {
		case 0:
			ui.Box(c).FillWidth().Height(waveformHeight).Draw(func(p *ui.Painter, r ui.Rect) {
				// A short, fixed sample envelope. The last phrase is past the playhead.
				levels := [...]float32{2, 4, 8, 15, 20, 12, 7, 3, 8, 16, 11, 5, 2, 2, 5, 13, 18, 22, 13, 5, 3, 8, 14, 7, 3, 2, 5, 11, 19, 13, 8, 3}
				for i := 0; float32(i*6+3) <= r.W; i++ {
					h := levels[i%len(levels)] * r.H / 22
					color := accent
					if float32(i*6) > r.W*.66 {
						color = t.TextMuted.Alpha(.42)
					}
					p.Fill(ui.Rect{X: r.X + float32(i*6), Y: r.Y + (r.H-h)/2, W: 3, H: h}, color, 1.5)
				}
			})
			row("00:12", quote, accent)
		case 1:
			row(localized(v.Locale, "说话人 A", "Speaker A"), quote, accent)
			row(localized(v.Locale, "说话人 B", "Speaker B"), localized(v.Locale, "好，我会提前发出排期。", "I’ll send the schedule beforehand."), t.TextMuted)
		case 2:
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, presentation.Icon("doc")).Size(16, 16).TextColor(accent)
				ui.Text(c, localized(v.Locale, "会议字幕.srt", "Meeting.srt")).FontSize(13).FontWeight(600)
			})
			row("00:12–00:15", quote, accent)
		}
	})
}
