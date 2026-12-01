package client

import (
	"errors"
	"testing"

	"liberty.local/liberty/internal/domain"
)

func TestRuntimeSetupWaitsForSuccessfulReadAndDoesNotReopen(t *testing.T) {
	s := &runtimeRecoveryService{panels: make(chan runtimeRecoveryPanelCall, 8), actions: make(chan runtimeRecoveryActionCall, 4)}
	callbacks := make(chan func(), 8)
	c := NewRuntime(s, func(f func()) { callbacks <- f }, func() {})
	defer c.Close()
	c.Refresh()
	receive(t, s.panels).reply <- runtimeRecoveryResult{err: errors.New("read failed")}
	receive(t, callbacks)()
	if c.SetupOpen {
		t.Fatal("read failure opened setup")
	}
	c.Refresh()
	panel := domain.RuntimePanel{SetupRequired: true}
	receive(t, s.panels).reply <- runtimeRecoveryResult{panel: panel}
	receive(t, callbacks)()
	if !c.SetupOpen {
		t.Fatal("first successful read did not open setup")
	}
	c.DismissSetup()
	call := receive(t, s.actions)
	if call.name != "dismiss" || c.SetupOpen {
		t.Fatal("dismiss did not close guide")
	}
	call.reply <- errors.New("write failed")
	receive(t, callbacks)()
	if !c.SetupOpen || c.SetupError == nil {
		t.Fatal("failed persistence was hidden")
	}
	c.DismissSetup()
	receive(t, s.actions).reply <- nil
	receive(t, callbacks)()
	c.Refresh()
	receive(t, s.panels).reply <- runtimeRecoveryResult{panel: panel}
	receive(t, callbacks)()
	if c.SetupOpen {
		t.Fatal("background refresh reopened dismissed guide")
	}
	c.OpenSetup()
	if !c.SetupOpen {
		t.Fatal("previously dismissed guide cannot be opened from Settings")
	}
	c.DismissSetup()
	if c.SetupOpen || c.SetupSaving {
		t.Fatal("closing a manual visit should not change first-use preferences")
	}
}

func TestRuntimeSetupSkipsReadyUnsupportedAndExistingProfiles(t *testing.T) {
	for _, panel := range []domain.RuntimePanel{
		{SetupRequired: false},
		{SetupRequired: true, Overview: domain.RuntimeOverview{ShellReady: true}},
		{SetupRequired: true, Overview: domain.RuntimeOverview{Status: "unsupported"}},
	} {
		s := runtimeService{calls: make(chan runtimeCall, 2)}
		callbacks := make(chan func(), 2)
		c := NewRuntime(s, func(f func()) { callbacks <- f }, func() {})
		c.Refresh()
		receive(t, s.calls).reply <- panel
		receive(t, callbacks)()
		if c.SetupOpen {
			t.Fatal("existing or unsupported profile was interrupted")
		}
		c.Close()
	}
}

func TestRuntimeSetupCloseFencesLateDismissalFailure(t *testing.T) {
	s := &runtimeRecoveryService{actions: make(chan runtimeRecoveryActionCall, 2)}
	callbacks := make(chan func(), 2)
	c := NewRuntime(s, func(f func()) { callbacks <- f }, func() {})
	c.SetupOpen = true
	c.DismissSetup()
	action := receive(t, s.actions)
	c.Close()
	action.reply <- errors.New("late failure")
	receive(t, callbacks)()
	if c.SetupOpen || c.SetupError != nil {
		t.Fatal("closed controller changed")
	}
}
