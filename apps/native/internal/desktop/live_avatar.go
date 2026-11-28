package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/desktop/presentation"
)

// Only playback policy lives here. Geometry and poses come from the pinned
// bloub engine through scripts/generate-native-bloub.mjs.
type liveAvatar struct {
	phase   string
	started time.Time
	player  presentation.BloubPlayer
}

type liveAvatarPalette struct{ ink, paper, accent, muted, success, warning, danger ui.Color }

func liveAvatarColors(c *ui.Context) liveAvatarPalette {
	ink := c.Theme().Text
	if !c.Theme().Dark {
		ink = ui.Hex("#0a0a0c")
	}
	return liveAvatarPalette{ink: ink, paper: palette(c).Content, accent: c.Theme().Accent,
		muted: c.Theme().TextMuted, success: c.Theme().Success, warning: c.Theme().Warning, danger: c.Theme().Danger}
}

func (a *liveAvatar) observe(phase string, now time.Time) {
	if a.started.IsZero() || a.phase != phase {
		a.phase, a.started = phase, now
	}
}

func (a *liveAvatar) draw(p *ui.Painter, r ui.Rect, amplitude float32, motion bool, colors liveAvatarPalette) {
	elapsed := max(time.Duration(0), p.Now().Sub(a.started))
	clip, animated := "idle", true
	switch a.phase {
	case "listening":
		clip = "listening"
	case "preparing":
		clip = "comet"
	case "stopping":
		clip = "thinking"
	case "paused":
		clip, animated = "paused", false
	case "completed":
		clip, animated = "completed", false
	case "failed":
		clip, animated = "failed", false
	case "interrupted":
		clip, animated = "interrupted", false
	}
	if motion && animated {
		// Retain upstream gaze drift with repaint-only frames, suspended when
		// hidden/inactive and when the system requests reduced motion.
		// A timed repaint also caps displays whose refresh rate the platform
		// cannot report; AnimationFrameRate would run at every refresh there.
		p.After(time.Second / 30)
	} else {
		elapsed = time.Second
	}
	gain := min(float32(1), amplitude*2.5)
	if gain > 0 {
		size := min(r.W, r.H)
		p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: .5, Y: .5}, Stops: []ui.GradientStop{
			{Color: colors.accent.Alpha(.16 * gain)}, {Color: colors.accent.Alpha(0), At: 1},
		}}, size/2)
	}
	a.player.Draw(p, r, clip, elapsed, colors.ink, colors.paper, gain)
	a.drawStatus(p, r, elapsed, gain, motion, colors)
}

// The small symbol reinforces the expression even when motion or color is
// unavailable. Bars react only to measured audio, never to an idle animation.
func (a *liveAvatar) drawStatus(p *ui.Painter, r ui.Rect, elapsed time.Duration, gain float32, motion bool, colors liveAvatarPalette) {
	size := min(r.W, r.H)
	cx, cy := r.X+r.W/2+size*.27, r.Y+r.H/2+size*.25
	diameter := size * .23
	tone := colors.muted
	switch a.phase {
	case "listening", "preparing", "stopping":
		tone = colors.accent
	case "completed":
		tone = colors.success
	case "failed":
		tone = colors.danger
	case "interrupted":
		tone = colors.warning
	}
	p.Fill(ui.Rect{X: cx - diameter/2 - 3, Y: cy - diameter/2 - 3, W: diameter + 6, H: diameter + 6}, colors.paper, diameter)
	p.Fill(ui.Rect{X: cx - diameter/2, Y: cy - diameter/2, W: diameter, H: diameter}, tone, diameter/2)
	unit := diameter * .2
	stroke := max(float32(1.5), diameter*.065)
	line := func(x1, y1, x2, y2 float32) {
		p.StrokePolyline([][2]float32{{cx + x1*unit, cy + y1*unit}, {cx + x2*unit, cy + y2*unit}}, stroke, colors.paper)
	}
	switch a.phase {
	case "listening":
		for i := -1; i <= 1; i++ {
			h := float32(.25) + gain*(.65-float32(math.Abs(float64(i)))*.2)
			line(float32(i)*.7, -h, float32(i)*.7, h)
		}
	case "paused":
		line(-.4, -.8, -.4, .8)
		line(.4, -.8, .4, .8)
	case "completed":
		line(-.9, 0, -.2, .65)
		line(-.2, .65, 1, -.7)
	case "failed", "interrupted":
		line(0, -.9, 0, .25)
		line(0, .8, 0, .85)
	case "preparing", "stopping":
		for i := -1; i <= 1; i++ {
			alpha := float32(.8)
			if motion {
				alpha = .5 + .5*float32(math.Sin(elapsed.Seconds()*4-float64(i)))
			}
			d := diameter * .1
			p.Fill(ui.Rect{X: cx + float32(i)*unit - d/2, Y: cy - d/2, W: d, H: d}, colors.paper.Alpha(alpha), d/2)
		}
	default:
		line(-.4, -.8, .65, 0)
		line(.65, 0, -.4, .8)
	}
}
