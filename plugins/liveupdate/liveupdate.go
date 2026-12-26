// Package liveupdate shows work in progress as an Android Live Update: a chip
// in the status bar and a notification with progress, held by a foreground
// service, which keeps the app running once it leaves the screen. Before
// Android 16, and where the user or the system refuses the chip, it is an
// ordinary ongoing notification. Elsewhere it does nothing.
package liveupdate

import (
	"context"

	"github.com/egoist/mygo"
)

const pluginID = "liveupdate"

// Progress is what the notification says.
type Progress struct {
	Card
	StartedAt int64 `json:"startedAt"`
	// Chip is the status bar's text: a chip is 96 dp wide at most, and
	// shows no text rather than part of it.
	Chip string `json:"chip"`
}

// Card supplies the same text hierarchy to ongoing and final notifications.
type Card struct {
	Title   string `json:"title"`
	Text    string `json:"text"`
	Detail  string `json:"detail"`
	Subtext string `json:"subtext"`
	Status  string `json:"status"`
	// NotificationID is what App.OnNotificationClick gets as the user taps.
	NotificationID string `json:"notificationId"`
}

// Status is what the system lets the app show.
type Status struct {
	// Notifications: the app may post notifications.
	Notifications bool `json:"notifications"`
	// Supported: the system has Live Updates (Android 16).
	Supported bool `json:"supported"`
	// Promoted: it may post Live Updates. It does not tell that the
	// system shows the chip.
	Promoted bool `json:"promoted"`
	// Promotable: the notification showing now qualifies for one.
	Promotable bool `json:"promotable"`
}

// Available reports whether the platform has it.
func Available() bool { return mygo.Native(pluginID).Available() }

// Show starts the notification, or changes the one showing. Android starts
// one only while the app is in front.
func Show(ctx context.Context, p Progress) error {
	return mygo.Native(pluginID).Call(ctx, "show", p, nil)
}

// Notify posts an ordinary, tappable result after the live update ends.
func Notify(ctx context.Context, card Card) error {
	return mygo.Native(pluginID).Call(ctx, "notify", card, nil)
}

// Stop takes the notification away.
func Stop(ctx context.Context) error {
	return mygo.Native(pluginID).Call(ctx, "stop", nil, nil)
}

// Check asks for the permission to post notifications, once, and tells what
// the app may show.
func Check(ctx context.Context) (Status, error) {
	var s Status
	err := mygo.Native(pluginID).Call(ctx, "check", nil, &s)
	return s, err
}

// Ready reports whether the app may show all that the system has.
func (s Status) Ready() bool { return s.Notifications && (s.Promoted || !s.Supported) }

// OpenSettings opens the system's settings of what is off: the app's
// notifications, else its Live Updates.
func OpenSettings(ctx context.Context) error {
	return mygo.Native(pluginID).Call(ctx, "openSettings", nil, nil)
}

// OnTimeout runs fn as Android ends the service: it may run 6 hours a day
// while the app is out of sight.
func OnTimeout(fn func()) { mygo.Native(pluginID).On("timeout", func([]byte) { fn() }) }
