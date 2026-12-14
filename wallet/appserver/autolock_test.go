//go:build !live

// This code is available on the terms of the project LICENSE.md file,
// also available online at https://blueoakcouncil.org/license/1.0.0.

package appserver

import (
	"net/http/httptest"
	"testing"
	"time"
)

// TestAutoLock checks that the app locks only with auto-lock on, a session
// open and no activity for the chosen time, and that reported activity and a
// new session put it off.
func TestAutoLock(t *testing.T) {
	s, tCore, shutdown := newTServer(t, false)
	defer shutdown()

	locked := func(now time.Time) bool {
		t.Helper()
		before := tCore.logoutCalls
		s.checkAutoLock(now)
		return tCore.logoutCalls > before
	}
	in := func(d time.Duration) time.Time { return time.Now().Add(d) }

	// No session: nothing to lock.
	tCore.autoLockMinutes = 15
	if locked(in(time.Hour)) {
		t.Fatal("locked with no session")
	}

	// Never, the default.
	authToken, pwKey := newGateSession(t, s)
	tCore.autoLockMinutes = 0
	if locked(in(1000 * time.Hour)) {
		t.Fatal("locked with auto-lock off")
	}

	// A new session counts as activity.
	tCore.autoLockMinutes = 15
	if locked(in(14 * time.Minute)) {
		t.Fatal("locked before the time passed")
	}

	// Reported activity puts it off.
	activity := func() { s.apiActivity(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil)) }
	s.lastActivity.Store(time.Now().Add(-10 * time.Minute).Unix())
	activity()
	if tCore.logoutCalls != 0 || locked(in(14*time.Minute)) {
		t.Fatal("locked despite activity")
	}

	// So does changing the setting, however long ago the last report was.
	s.lastActivity.Store(time.Now().Add(-time.Hour).Unix())
	if resp := gateTestPost(t, s.apiSetAutoLock, `{"minutes":30}`, authToken, pwKey); !resp.OK {
		t.Fatalf("setautolock refused: %s", resp.Msg)
	}
	if tCore.autoLockMinutes != 30 {
		t.Fatalf("auto-lock set to %d, want 30", tCore.autoLockMinutes)
	}
	if locked(in(29 * time.Minute)) {
		t.Fatal("locked before the new time passed")
	}

	// Inactive for long enough: the session is gone, and it locks once.
	if !locked(in(31 * time.Minute)) {
		t.Fatal("not locked after the time passed")
	}
	s.authMtx.RLock()
	tokens, passwords := len(s.authTokens), len(s.cachedPasswords)
	s.authMtx.RUnlock()
	if tokens != 0 || passwords != 0 {
		t.Fatalf("%d tokens and %d cached passwords left after locking", tokens, passwords)
	}
	if locked(in(time.Hour)) {
		t.Fatal("locked again with no session")
	}

	// Activity reported after the time passed, as when the machine wakes from
	// sleep, locks rather than keeping the session.
	newGateSession(t, s)
	s.lastActivity.Store(time.Now().Add(-time.Hour).Unix())
	before := tCore.logoutCalls
	activity()
	if tCore.logoutCalls != before+1 {
		t.Fatal("late activity kept the session open")
	}

	if resp := gateTestPost(t, s.apiSetAutoLock, `{"minutes":100000}`, authToken, pwKey); resp.OK {
		t.Fatal("accepted an auto-lock time above the maximum")
	}
}
