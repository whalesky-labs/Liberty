package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/domain"
)

func TestVoiceOverlapSettingsKeepFormRowsAcrossModelStates(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		for _, dark := range []bool{false, true} {
			for _, width := range []int{1440, 1100, 760} {
				for _, state := range []string{"missing", "preparing", "ready"} {
					t.Run(fmt.Sprintf("%s-dark-%t-%d-%s", locale, dark, width, state), func(t *testing.T) {
						view := settingsParityView(locale, "voice")
						view.Runtime.Live.Preparing = state == "preparing"
						view.Runtime.Live.Options.OverlapReady = state == "ready"
						shell := Shell{Locale: locale, Route: "/settings", Preferences: domain.DefaultUIPreferences(), Sidebar: view.Sidebar, Content: view.View}
						tester := ui.NewTesterWith(shell.View, width, 2200, ui.TesterOptions{Dark: dark})
						translation, _ := tester.AccessByRole(ui.RoleCheckBox, view.msg("voiceTranslate"))
						group, ok := tester.AccessByRole(ui.RoleHeading, localized(locale, "重叠说话增强", "Overlapping speech"))
						if !ok || group.Level != 2 {
							t.Fatal("overlap settings lost their group heading", group)
						}
						toggleName := localized(locale, "增强两人同时讲话", "Enhance two overlapping voices")
						modelControl := localized(locale, "下载重叠增强模型", "Download overlap models")
						modelRole := ui.RoleButton
						if state == "preparing" {
							modelControl = localized(locale, "取消下载", "Cancel download")
						} else if state == "ready" {
							modelControl = localized(locale, "重叠增强模型已就绪", "Overlap models ready")
							modelRole = ui.RoleStatus
						}
						bottom := group.Bounds.Y + group.Bounds.H
						for _, row := range []struct {
							label, control string
							role           ui.Role
						}{
							{toggleName, toggleName, ui.RoleCheckBox},
							{localized(locale, "重叠增强模型", "Overlap models"), modelControl, modelRole},
						} {
							label, labelOK := tester.AccessByRole(ui.RoleText, row.label)
							control, controlOK := tester.AccessByRole(row.role, row.control)
							if !labelOK || !controlOK || label.Offscreen || control.Offscreen {
								t.Fatal("overlap setting row is missing or clipped", label, control)
							}
							if math.Abs(float64(label.Bounds.X-group.Bounds.X)) > 1 || control.Bounds.X <= label.Bounds.X+label.Bounds.W {
								t.Fatal("overlap label and control must use separate leading and trailing columns", label, control)
							}
							if math.Abs(float64(control.Bounds.X+control.Bounds.W-translation.Bounds.X-translation.Bounds.W)) > 1 {
								t.Fatal("overlap control must align with the translation control's right edge", translation, control)
							}
							if label.Bounds.Y <= bottom || control.Bounds.Y <= bottom {
								t.Fatal("overlap rows must retain their order and vertical spacing", label, control)
							}
							bottom = max(label.Bounds.Y+label.Bounds.H, control.Bounds.Y+control.Bounds.H)
						}
						if state == "preparing" {
							status, ok := tester.AccessByRole(ui.RoleStatus, localized(locale, "正在下载并校验模型…", "Downloading and verifying models…"))
							if !ok || !status.Busy || status.Offscreen {
								t.Fatal("model preparation must retain its accessible progress status", status)
							}
						}
						related, ok := tester.AccessByRole(ui.RoleHeading, view.msg("relatedSettingsGroup"))
						if !ok || related.Bounds.Y <= bottom {
							t.Fatal("related settings must follow the overlap form", related)
						}
						tester.SetSize(width, 960)
						tester.Frame()
						if width == 760 {
							tester.Scroll(float32(width)-40, 860, 0, 700)
							tester.Frame()
							control, ok := tester.AccessByRole(modelRole, modelControl)
							if !ok || control.Offscreen || control.Bounds.Y+control.Bounds.H > 930 {
								t.Fatal("overlap model control must remain reachable by scrolling in a compact window", control)
							}
						}
						captureParity(t, tester, fmt.Sprintf("settings-voice-overlap-%s-dark-%t-%d-%s", locale, dark, width, state))
					})
				}
			}
		}
	}
}

func TestVoiceSettingsSaveMicrophoneAndTranslationForFutureSessions(t *testing.T) {
	liveCallbacks := make(chan func(), 8)
	liveService := &liveModelsSettingsService{options: application.LiveOptions{
		Devices: []domain.AudioDevice{{ID: "synthetic-microphone", Name: "Synthetic Microphone"}}, ModelReady: true, TranslationReady: true,
	}}
	live := client.NewLive(liveService, nil, func(callback func()) { liveCallbacks <- callback }, func() {})
	defer live.Close()
	live.EnsureOptions()
	select {
	case callback := <-liveCallbacks:
		callback()
	case <-time.After(time.Second):
		t.Fatal("microphone options did not load")
	}
	if !live.OptionsLoaded() || live.Busy || len(live.Options.Devices) != 1 {
		t.Fatal("microphone options did not settle before rendering", live.OptionsLoaded(), live.Busy, live.Options.Devices)
	}

	settingsService := settingsParityService{saved: make(chan domain.Settings, 4)}
	settingsCallbacks := make(chan func(), 8)
	settings := client.NewSettings(settingsService, func(callback func()) { settingsCallbacks <- callback }, func() {}, func(domain.UIPreferences) {})
	settings.Loaded = true
	settings.Draft = domain.DefaultSettings()
	defer settings.Close()
	applied := make(chan domain.Settings, 4)
	settings.OnSaved(func(value domain.Settings) {
		live.Request.DeviceID = value.LiveDeviceID
		live.Request.Translate = value.LiveTranslate
		live.Request.EnhanceOverlap = value.LiveOverlap
		applied <- value
	})

	view := &SettingsView{Client: settings, Runtime: &RuntimeView{Live: live}, Locale: "en-US", section: "voice"}
	tester := ui.NewTester(view.View, 1100, 1500)
	deviceControl, ok := tester.AccessByRole(ui.RolePopUpButton, view.msg("voiceInputDevice"))
	if !ok || deviceControl.Disabled || live.Busy || !live.OptionsLoaded() {
		t.Fatal("loaded microphone selector remained disabled", deviceControl, live.Busy, live.OptionsLoaded(), live.Error)
	}
	tester.ClickAt(deviceControl.Bounds.X+deviceControl.Bounds.W/2, deviceControl.Bounds.Y+deviceControl.Bounds.H/2)
	tester.Frame()
	option := "Synthetic Microphone (1)"
	if _, ok := tester.AccessByRole(ui.RoleOption, option); !ok {
		t.Fatal("enumerated microphone was not offered", tester.AccessAll())
	}
	if err := tester.Click(option); err != nil {
		t.Fatal(err)
	}
	flushView(t, settingsCallbacks, tester)
	waitSavedSettingsVoice(t, settingsService.saved, applied)
	if settings.Draft.LiveDeviceID != "synthetic-microphone" || live.Request.DeviceID != "synthetic-microphone" {
		t.Fatal("selected microphone was not saved and applied to future sessions", settings.Draft.LiveDeviceID, live.Request.DeviceID)
	}

	translationToggle, ok := tester.AccessByRole(ui.RoleCheckBox, view.msg("voiceTranslate"))
	if !ok || !translationToggle.Checked {
		t.Fatal("translation toggle did not retain its saved state", translationToggle)
	}
	tester.ClickAt(translationToggle.Bounds.X+translationToggle.Bounds.W/2, translationToggle.Bounds.Y+translationToggle.Bounds.H/2)
	flushView(t, settingsCallbacks, tester)
	waitSavedSettingsVoice(t, settingsService.saved, applied)
	if settings.Draft.LiveTranslate || live.Request.Translate {
		t.Fatal("translation preference was not saved and applied to future sessions", settings.Draft.LiveTranslate, live.Request.Translate)
	}
	overlapToggle, ok := tester.AccessByRole(ui.RoleCheckBox, "Enhance two overlapping voices")
	if !ok || overlapToggle.Checked {
		t.Fatal("optional overlap setting missing or enabled by default")
	}
	tester.ClickAt(overlapToggle.Bounds.X+overlapToggle.Bounds.W/2, overlapToggle.Bounds.Y+overlapToggle.Bounds.H/2)
	flushView(t, settingsCallbacks, tester)
	waitSavedSettingsVoice(t, settingsService.saved, applied)
	if !settings.Draft.LiveOverlap || !live.Request.EnhanceOverlap {
		t.Fatal("overlap preference not saved and applied")
	}
}

func waitSavedSettingsVoice(t *testing.T, saved <-chan domain.Settings, applied <-chan domain.Settings) {
	t.Helper()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-saved:
	case <-timer.C:
		t.Fatal("voice setting was not persisted")
	}
	select {
	case <-applied:
	case <-timer.C:
		t.Fatal("persisted voice setting was not applied to the live controller")
	}
}
