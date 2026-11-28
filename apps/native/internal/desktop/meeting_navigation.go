package desktop

import (
	"github.com/egoist/mygo"
	"liberty.local/liberty/internal/desktop/presentation"
)

type meetingReadingPlace struct {
	query, speaker, pane, narrow string
	first                        int
}

func (w *Workspace) rememberMeetingPlace() {
	m := w.meeting
	if m == nil {
		return
	}
	if w.meetingPlaces == nil {
		w.meetingPlaces = map[string]meetingReadingPlace{}
	}
	if len(w.meetingPlaces) >= 32 {
		clear(w.meetingPlaces)
	}
	first, _ := m.result.transcript.Visible()
	w.meetingPlaces[m.source+"\x00"+m.id] = meetingReadingPlace{m.result.query, m.result.speaker, m.pane, m.narrow, first}
}
func (w *Workspace) meetingLeaveConfirmation(done func(bool)) {
	options := mygo.MessageOptions{Parent: w.main, Type: mygo.MessageWarning, Title: localized(w.preferences.Locale, "尚未保存", "Unsaved changes"), Message: localized(w.preferences.Locale, "当前会议还有未保存的编辑。放弃这些修改并打开另一场会议？", "This meeting has unsaved edits. Discard them and open another meeting?"), Buttons: []string{presentation.Message(w.preferences.Locale, "common.cancel"), localized(w.preferences.Locale, "放弃修改并继续", "Discard and continue")}, CancelButton: 0, DefaultButton: 0, DestructiveButtons: []int{1}}
	go func() {
		result, err := mygo.Dialog.Message(options)
		mygo.RunOnMain(func() { done(err == nil && result.Button == 1) })
	}()
}
