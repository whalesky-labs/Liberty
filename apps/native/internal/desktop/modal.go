package desktop

import "github.com/egoist/mygo/ui"

// The modal blocks hits on the shell, including its custom title bar. Give
// that strip its own native drag target inside the modal's input scope.
func modalTitlebar(c *ui.Context) {
	height, left, right := titlebarLayout(c)
	ui.Box(c.Key("modal-titlebar")).Absolute().Top(0).Left(left).Right(right).Height(height).KeepFocus().DragWindow()
}

func windowModal(c *ui.Context, open *bool, content func()) ui.Element {
	return ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		theme := c.Theme()
		width, height := c.Size()
		backdrop.Background(ui.RGBA(0, 0, 0, .4)).Children(func() { modalTitlebar(c) })
		// In a short window the panel can overlap the title bar; its controls win.
		panel.ZIndex(1).Padding(theme.Space(5)).Gap(theme.Space(3)).Radius(theme.Space(2.5)).Background(theme.Background).
			MaxWidth(width-theme.Space(10)).MaxHeight(height-theme.Space(10)).Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, .3))
		content()
	})
}
