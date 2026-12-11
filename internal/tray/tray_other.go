//go:build !windows

package tray

import "context"

// Callbacks connects system tray interactions to application actions.
type Callbacks struct {
	OnOpenPortal    func()
	OnCopyTailscale func()
	OnCheckUpdate   func()
	OnUninstall     func()
	OnQuit          func()
	ModeLabel       func() string
}

// Tray is a no-op tray runner on non-Windows hosts that blocks until ctx is canceled.
type Tray struct {
	cb Callbacks
}

// New constructs a Tray controller.
func New(cb Callbacks) *Tray {
	return &Tray{cb: cb}
}

// ShowNotification is a no-op on non-Windows hosts.
func (t *Tray) ShowNotification(title, msg string) {}

// Run blocks until ctx is canceled.
func (t *Tray) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}
