package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestModalTitlebarKeepsDialogAndInputFocus(t *testing.T) {
	open, behind, draft := true, false, ""
	tester := ui.NewTester(func(c *ui.Context) {
		if ui.Button(c, "Behind").Absolute().Top(0).Left(220).Size(120, 42).Clicked() {
			behind = true
		}
		windowModal(c, &open, func() { ui.TextInput(c, &draft).Label("Name").AutoFocus() })
	}, 640, 540)
	tester.ClickAt(280, 20)
	tester.Frame()
	if !open || behind || !tester.Focused("Name") {
		t.Fatal("using the modal title bar dismissed the dialog, reached the background or lost input focus")
	}
	tester.ClickAt(30, 200)
	tester.Frame()
	if open {
		t.Fatal("ordinary backdrop click did not dismiss the dialog")
	}
}
