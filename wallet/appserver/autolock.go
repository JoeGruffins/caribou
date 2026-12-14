// This code is available on the terms of the project LICENSE.md file,
// also available online at https://blueoakcouncil.org/license/1.0.0.

package appserver

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const (
	// maxAutoLockMinutes is the longest auto-lock time that can be set.
	maxAutoLockMinutes = 24 * 60
	// autoLockCheckInterval is how often the server checks for inactivity.
	autoLockCheckInterval = 15 * time.Second
)

// noteActivity records that the user is active now. The front end reports
// mouse and keyboard use, and a new session counts too. Ordinary requests do
// not, because an open window polls whether or not anyone is there.
func (s *AppServer) noteActivity() {
	s.lastActivity.Store(time.Now().Unix())
}

// autoLockLoop locks the app when it has been inactive for the time the user
// chose, until ctx is done. It runs in the server rather than in the window so
// that activity in any window counts, and the app locks with none open.
func (s *AppServer) autoLockLoop(ctx context.Context) {
	ticker := time.NewTicker(autoLockCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.checkAutoLock(time.Now())
		case <-ctx.Done():
			return
		}
	}
}

// checkAutoLock locks the app if a session is open and the last activity was
// at least the auto-lock time before now. The times compared are wall clock
// times, so time the machine spent asleep counts as inactivity.
func (s *AppServer) checkAutoLock(now time.Time) {
	s.authMtx.RLock()
	sessions := len(s.cachedPasswords)
	s.authMtx.RUnlock()
	if sessions == 0 {
		return
	}
	minutes, err := s.core.AutoLockMinutes()
	if err != nil {
		log.Meter("auto-lock", time.Hour).Errorf("Error reading the auto-lock setting: %v", err)
		return
	}
	if minutes == 0 || now.Unix()-s.lastActivity.Load() < int64(minutes)*60 {
		return
	}
	log.Infof("Locking after %d minutes without activity", minutes)
	if err := s.Lock(); err != nil {
		log.Errorf("Error locking after inactivity: %v", err)
	}
}

// apiActivity handles the '/activity' API request, which the front end sends
// while the user is using the mouse or keyboard. If the time had already passed
// the app locks instead. Otherwise the first mouse movement after the machine
// wakes from sleep could come before the next check and keep it unlocked.
func (s *AppServer) apiActivity(w http.ResponseWriter, r *http.Request) {
	s.checkAutoLock(time.Now())
	s.noteActivity()
	writeJSON(w, simpleAck())
}

// apiSetAutoLock handles the '/setautolock' API request, which sets how many
// minutes without activity lock the app. 0 turns auto-lock off.
func (s *AppServer) apiSetAutoLock(w http.ResponseWriter, r *http.Request) {
	form := &struct {
		Minutes uint32 `json:"minutes"`
	}{}
	if !readPost(w, r, form) {
		return
	}
	if form.Minutes > maxAutoLockMinutes {
		s.writeAPIError(w, fmt.Errorf("auto-lock time cannot be more than %d minutes", maxAutoLockMinutes))
		return
	}
	// The request is activity. Without this, a short time could already have
	// passed since the last report and lock the app at once.
	s.noteActivity()
	if err := s.core.SetAutoLockMinutes(form.Minutes); err != nil {
		s.writeAPIError(w, fmt.Errorf("error setting auto-lock: %w", err))
		return
	}
	writeJSON(w, simpleAck())
}
