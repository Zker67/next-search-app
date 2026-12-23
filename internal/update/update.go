// Package update keeps the app up to date, as AppShelf and Vibe Atlas do: it
// checks in the background, and a newer version the user accepts is
// downloaded in place and the app starts again in it.
package update

import (
	"context"
	"log"
	"slices"
	"sync"
	"time"
)

// Schedule is when the app checks by itself: Off, Launch, or at launch and
// then every so often.
type Schedule string

const (
	Off      Schedule = "off"
	Launch   Schedule = "launch"
	Hourly   Schedule = "1h"
	SixHours Schedule = "6h"
	Daily    Schedule = "24h"
)

// Schedules are those the user can choose.
var Schedules = []Schedule{Off, Launch, Hourly, SixHours, Daily}

// Valid returns s, or Daily when it is none of Schedules.
func (s Schedule) Valid() Schedule {
	if slices.Contains(Schedules, s) {
		return s
	}
	return Daily
}

func (s Schedule) every() time.Duration {
	d, _ := time.ParseDuration(string(s)) // 0 for Off and Launch
	return d
}

type Phase int

const (
	Idle        Phase = iota // up to date, or not checked yet
	Available                // a newer version is out
	Downloading              // downloading and installing it
	Restarting               // installed; the app starts again
	Failed                   // installing it failed
)

// State is what there is to show.
type State struct {
	Phase    Phase
	Checking bool
	Version  string  // the newer one
	Progress float64 // how much of it downloaded, 0 to 1
	Problem  string  // why installing it failed
}

// Release is a newer version, and how to put it in place of this one.
type Release struct {
	Version string
	Install func(ctx context.Context, progress func(downloaded, total int64)) error
}

const (
	launchDelay  = 3 * time.Second // clear of the start of the app
	checkTimeout = time.Minute
	restartDelay = 400 * time.Millisecond // to show that the app starts again
)

// Updater is the state of updating the app. Its methods may be called from
// any goroutine.
type Updater struct {
	check   func(context.Context) (*Release, error)
	restart func()
	changed func(State)

	checking sync.Mutex // one check at a time
	wake     chan struct{}

	mu       sync.Mutex // guards the fields below; never held across calls out
	state    State
	found    *Release
	schedule Schedule
}

// New returns an updater that finds releases with check, starts the app again
// with restart and tells changed of its state.
func New(check func(context.Context) (*Release, error), restart func(), changed func(State)) *Updater {
	return &Updater{check: check, restart: restart, changed: changed, wake: make(chan struct{}, 1), schedule: Daily}
}

func (u *Updater) State() State {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

// set changes the state, unless change returns false, and tells of it.
func (u *Updater) set(change func(*State) bool) bool {
	u.mu.Lock()
	ok := change(&u.state)
	s := u.state
	u.mu.Unlock()
	if ok {
		u.changed(s)
	}
	return ok
}

// SetSchedule takes effect at once.
func (u *Updater) SetSchedule(s Schedule) {
	u.mu.Lock()
	u.schedule = s
	u.mu.Unlock()
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

// Watch checks on schedule until ctx ends.
func (u *Updater) Watch(ctx context.Context) {
	var last time.Time // of a check; zero before launch's
	next := time.After(launchDelay)
	launched := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-next:
			launched = true
		case <-u.wake:
			if !launched {
				continue // the check at launch reads the schedule
			}
		}
		u.mu.Lock()
		s := u.schedule
		u.mu.Unlock()
		every := s.every()
		if s != Off && last.IsZero() || every > 0 && time.Since(last) >= every {
			last = time.Now()
			if err := u.Check(ctx); err != nil {
				log.Println("update:", err)
			}
		}
		next = nil
		if every > 0 {
			next = time.After(time.Until(last.Add(every)))
		}
	}
}

// Check looks for a newer version now. It leaves one being installed be.
func (u *Updater) Check(ctx context.Context) error {
	u.checking.Lock()
	defer u.checking.Unlock()
	if !u.set(func(s *State) bool {
		if s.Phase == Downloading || s.Phase == Restarting {
			return false
		}
		s.Checking = true
		return true
	}) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	found, err := u.check(ctx)
	u.set(func(s *State) bool {
		s.Checking = false
		if err != nil || s.Phase == Downloading || s.Phase == Restarting {
			return true // the user went ahead with the one found before
		}
		u.found = found
		*s = State{}
		if found != nil {
			*s = State{Phase: Available, Version: found.Version}
		}
		return true
	})
	return err
}

// Install puts the version found in place of this one and starts the app
// again.
func (u *Updater) Install(ctx context.Context) {
	var found *Release
	if !u.set(func(s *State) bool {
		if s.Phase != Available && s.Phase != Failed {
			return false
		}
		found = u.found
		s.Phase, s.Progress, s.Problem = Downloading, 0, ""
		return true
	}) {
		return
	}
	var last time.Time
	err := found.Install(ctx, func(downloaded, total int64) {
		if total <= 0 || downloaded < total && time.Since(last) < 100*time.Millisecond {
			return
		}
		last = time.Now()
		u.set(func(s *State) bool { s.Progress = float64(downloaded) / float64(total); return true })
	})
	if err != nil {
		log.Println("update:", err)
		u.set(func(s *State) bool { s.Phase, s.Problem = Failed, Problem(err); return true })
		return
	}
	u.set(func(s *State) bool { s.Phase, s.Progress = Restarting, 1; return true })
	time.Sleep(restartDelay)
	u.restart()
}
