//go:build !live

// This code is available on the terms of the project LICENSE.md file,
// also available online at https://blueoakcouncil.org/license/1.0.0.

package appserver

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bisoncraft/caribou/util/encode"
)

// gateTestPost posts body to h, with the session's cookies if pwKey is set, and
// returns the response.
func gateTestPost(t *testing.T, h http.HandlerFunc, body, authToken string, pwKey []byte) *standardResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if pwKey != nil {
		req.AddCookie(&http.Cookie{Name: authCK, Value: authToken})
		req.AddCookie(&http.Cookie{Name: pwKeyCK, Value: hex.EncodeToString(pwKey)})
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	resp := &standardResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), resp); err != nil {
		t.Fatalf("decode response: %v (%s)", err, rec.Body.String())
	}
	return resp
}

func newGateSession(t *testing.T, s *AppServer) (string, []byte) {
	t.Helper()
	authToken, err := s.authorize()
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	pwKey, err := s.cacheAppPassword(encode.PassBytes("apppass"), authToken)
	if err != nil {
		t.Fatalf("cacheAppPassword: %v", err)
	}
	return authToken, pwKey
}

// TestAPISettingsGates checks that the routes that choose who the wallet
// trusts, and the one that signs replacement transactions, are gated like
// '/send': a caller with neither a password nor a session is refused, a session
// is enough unless send-requires-password is on, and then only a typed
// password will do.
func TestAPISettingsGates(t *testing.T) {
	s, tCore, shutdown := newTServer(t, false)
	defer shutdown()
	authToken, pwKey := newGateSession(t, s)

	for _, rt := range []struct {
		name string
		h    http.HandlerFunc
		body string
	}{
		{"addwalletpeer", s.apiAddWalletPeer, `"assetID":0,"addr":"1.2.3.4:8333"`},
		{"removewalletpeer", s.apiRemoveWalletPeer, `"assetID":0,"addr":"1.2.3.4:8333"`},
		{"toggleratesource", s.apiToggleRateSource, `"source":"dcrdata","disable":true`},
		{"setvsp", s.apiSetVSP, `"assetID":42,"url":"https://vsp.example"`},
		{"takeaction", s.apiTakeAction, `"assetID":60,"actionID":"tooCheap","action":{}`},
	} {
		t.Run(rt.name, func(t *testing.T) {
			tCore.sendRequiresPW = false
			if resp := gateTestPost(t, rt.h, "{"+rt.body+"}", "", nil); resp.OK {
				t.Error("accepted with no session and no password")
			}
			if resp := gateTestPost(t, rt.h, "{"+rt.body+"}", authToken, pwKey); !resp.OK {
				t.Errorf("refused with a session and the setting off: %s", resp.Msg)
			}

			tCore.sendRequiresPW = true
			defer func() { tCore.sendRequiresPW = false }()
			if resp := gateTestPost(t, rt.h, "{"+rt.body+"}", authToken, pwKey); resp.OK || !strings.Contains(resp.Msg, "password required") {
				t.Errorf("got %+v with a session and the setting on, want a password required error", resp)
			}
			if resp := gateTestPost(t, rt.h, "{"+rt.body+`,"pass":"apppass"}`, authToken, pwKey); !resp.OK {
				t.Errorf("refused with a typed password: %s", resp.Msg)
			}
		})
	}
}

// TestAPITurnOffSendRequirePassword checks that turning send-requires-password off
// needs the password typed in, even with a session and with the setting
// already off, while turning it on needs only a session.
func TestAPITurnOffSendRequirePassword(t *testing.T) {
	s, tCore, shutdown := newTServer(t, false)
	defer shutdown()
	authToken, pwKey := newGateSession(t, s)
	h := s.apiSetSendRequirePassword

	for _, on := range []bool{true, false} {
		tCore.sendRequiresPW = on
		if resp := gateTestPost(t, h, `{"require":true}`, authToken, pwKey); !resp.OK {
			t.Errorf("setting on=%v: refused to turn it on with a session: %s", on, resp.Msg)
		}
		if resp := gateTestPost(t, h, `{"require":false}`, authToken, pwKey); resp.OK || !strings.Contains(resp.Msg, "password required") {
			t.Errorf("setting on=%v: got %+v turning it off with only a session, want a password required error", on, resp)
		}
		if resp := gateTestPost(t, h, `{"require":false,"pass":"apppass"}`, authToken, pwKey); !resp.OK {
			t.Errorf("setting on=%v: refused to turn it off with the password: %s", on, resp.Msg)
		}
	}

	tCore.verifyPasswordErr = errors.New("wrong password")
	defer func() { tCore.verifyPasswordErr = nil }()
	if resp := gateTestPost(t, h, `{"require":false,"pass":"nope1234"}`, authToken, pwKey); resp.OK {
		t.Error("turned off with a wrong password")
	}
}
