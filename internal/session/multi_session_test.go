// SPDX-License-Identifier: MPL-2.0

package session

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maskarauder/MicDrop/internal/phonecontrol"
	"github.com/maskarauder/MicDrop/internal/rtc"
)

type multiAuthority struct {
	mu      sync.Mutex
	allowed map[string]bool
}

func (a *multiAuthority) Client(r *http.Request) (string, bool) {
	key := r.Header.Get("X-Test-Client")
	a.mu.Lock()
	defer a.mu.Unlock()
	return key, a.allowed[key]
}

func (a *multiAuthority) Allowed(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.allowed[key]
}

func (a *multiAuthority) Enrollment(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(202)
}

type hostAudioPeer struct {
	microphonePeer
	mu           sync.Mutex
	desktopMuted bool
	desktopCalls []bool
	answeredAt   bool
	deafenPreAns bool
	failDesktop  bool
}

func (p *hostAudioPeer) Answer(sdp string) error {
	p.mu.Lock()
	p.answeredAt = true
	p.deafenPreAns = p.desktopMuted
	p.mu.Unlock()
	return p.microphonePeer.Answer(sdp)
}

func (p *hostAudioPeer) SetDesktopMuted(muted bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failDesktop {
		return errors.New("desktop playback failed")
	}
	p.desktopMuted = muted
	p.status.DesktopMuted = muted
	p.desktopCalls = append(p.desktopCalls, muted)
	return nil
}

func TestPairedHostSupportsUpToMaxConcurrentSessions(t *testing.T) {
	auth := &multiAuthority{allowed: map[string]bool{
		"p1": true, "p2": true, "p3": true, "p4": true, "p5": true,
	}}
	var nextID atomic.Uint64
	var mu sync.Mutex
	peers := map[string]*hostAudioPeer{}
	h, err := NewPairedHost(auth, func(_ time.Time, opts OfferOptions) (Resources, error) {
		p := &hostAudioPeer{microphonePeer: microphonePeer{cyclePeer: cyclePeer{fakePeer: fakePeer{
			status: rtc.Status{State: "connected", Direction: "desktop_playback"},
		}}}}
		mu.Lock()
		peers[opts.ClientKey] = p
		mu.Unlock()
		return Resources{ID: nextID.Add(1), Peer: p}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close("test")

	do := func(client, path, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://192.168.1.2"+path, strings.NewReader(body))
		r.Header.Set("X-Test-Client", client)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	tokens := map[string]string{}
	for _, client := range []string{"p1", "p2", "p3", "p4"} {
		w := do(client, "/offer", "", `{"version":3}`)
		var reply struct{ Session string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || len(reply.Session) != 43 {
			t.Fatalf("%s offer: %d %s", client, w.Code, w.Body.String())
		}
		if a := do(client, "/answer", reply.Session, `{"version":3,"sdp":"answer"}`); a.Code != 200 {
			t.Fatalf("%s answer: %d %s", client, a.Code, a.Body.String())
		}
		tokens[client] = reply.Session
	}

	// Same phone and 5th phone both get 423 (never 409).
	if w := do("p1", "/offer", "", `{"version":3}`); w.Code != 423 {
		t.Fatalf("duplicate client offer = %d, want 423", w.Code)
	}
	if w := do("p5", "/offer", "", `{"version":3}`); w.Code != 423 {
		t.Fatalf("5th concurrent client offer = %d, want 423", w.Code)
	}
	// p5 cannot hijack p1's bearer token.
	if w := do("p5", "/stop", tokens["p1"], `{}`); w.Code != 403 {
		t.Fatalf("cross-client stop = %d, want 403", w.Code)
	}
	// p2 cannot stop p1's session using p1's bearer token.
	if w := do("p2", "/stop", tokens["p1"], `{}`); w.Code != 401 {
		t.Fatalf("active cross-client stop = %d, want 401", w.Code)
	}

	statuses, err := h.CheckAll()
	if err != nil || len(statuses) != MaxConcurrentSessions {
		t.Fatalf("CheckAll = %d (%v), want %d", len(statuses), err, MaxConcurrentSessions)
	}

	// QueuePhoneSettings targets only the specified (client, sessionID).
	if _, err := h.QueuePhoneSettings("p1", statuses[1].Session, phonecontrol.Edit{}); err == nil {
		t.Fatal("QueuePhoneSettings accepted another phone's session ID")
	}

	// Revoking p2 disconnects only p2 and frees a slot for p5.
	h.mu.Lock()
	p2Session := h.active["p2"]
	h.mu.Unlock()
	auth.mu.Lock()
	auth.allowed["p2"] = false
	auth.mu.Unlock()
	h.Revoke("p2")
	waitSession(t, p2Session)

	if statuses, err = h.CheckAll(); err != nil || len(statuses) != 3 {
		t.Fatalf("CheckAll after revoke = %d (%v), want 3", len(statuses), err)
	}
	if w := do("p5", "/offer", "", `{"version":3}`); w.Code != 200 {
		t.Fatalf("p5 offer after p2 revoke = %d, want 200", w.Code)
	}
	// Close stops all remaining sessions cleanly.
	h.Close("host_stopped")
	if statuses, err = h.CheckAll(); err != nil || len(statuses) != 0 {
		t.Fatalf("CheckAll after close = %d (%v)", len(statuses), err)
	}
}

func TestHostAudioMuteAndDeafenAreIndependentAndPreservePhoneConsent(t *testing.T) {
	auth := &multiAuthority{allowed: map[string]bool{"p1": true}}
	peer := &hostAudioPeer{microphonePeer: microphonePeer{cyclePeer: cyclePeer{fakePeer: fakePeer{
		status: rtc.Status{State: "connected", Direction: "duplex", MicrophoneMuted: true},
	}}}}
	h, err := NewPairedHost(auth, func(time.Time, OfferOptions) (Resources, error) {
		return Resources{ID: 1, Peer: peer}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	h.EnableDuplex(func(time.Time, OfferOptions) (Resources, error) {
		return Resources{ID: 1, Peer: peer}, nil
	})
	defer h.Close("test")

	// Seed persisted host mute + deafen before p1 connects.
	if err := h.SetHostAudioMute("p1", true, true); err != nil {
		t.Fatal(err)
	}

	do := func(path, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://192.168.1.2"+path, strings.NewReader(body))
		r.Header.Set("X-Test-Client", "p1")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	w := do("/offer", "", duplexOffer)
	var offer struct{ Session string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &offer) != nil {
		t.Fatalf("offer: %d %s", w.Code, w.Body.String())
	}
	if a := do("/answer", offer.Session, `{"version":3,"sdp":"answer"}`); a.Code != 200 {
		t.Fatalf("answer: %d %s", a.Code, a.Body.String())
	}
	peer.mu.Lock()
	deafenPreAns := peer.deafenPreAns
	peer.mu.Unlock()
	if !deafenPreAns {
		t.Fatal("persisted deafen was not applied before Answer")
	}

	// Phone unmutes itself: reply must echo muted=false for Android compatibility,
	// while native cable stays muted because hostMuted=true.
	mw := do("/microphone", offer.Session, `{"version":3,"muted":false}`)
	var ack struct {
		OK    bool `json:"ok"`
		Muted bool `json:"muted"`
	}
	if mw.Code != 200 || json.Unmarshal(mw.Body.Bytes(), &ack) != nil || !ack.OK || ack.Muted {
		t.Fatalf("microphone ack = %d %s, want muted=false", mw.Code, mw.Body.String())
	}
	if !peer.status.MicrophoneMuted {
		t.Fatal("phone unmute bypassed host mute")
	}

	// Host undeafens only: desktop unmutes, mic stays muted.
	if err := h.SetHostAudioMute("p1", true, false); err != nil {
		t.Fatal(err)
	}
	if peer.status.DesktopMuted || !peer.status.MicrophoneMuted {
		t.Fatalf("expected desktop unmuted and mic muted, got %+v", peer.status)
	}

	// Host unmutes: since phone already sent muted=false, native cable unmutes.
	if err := h.SetHostAudioMute("p1", false, false); err != nil {
		t.Fatal(err)
	}
	if peer.status.MicrophoneMuted {
		t.Fatal("host unmute did not unmute when phone had unmuted")
	}

	// Phone mutes itself; host toggling mute on and off must never bypass phone mute.
	if mw = do("/microphone", offer.Session, `{"version":3,"muted":true}`); mw.Code != 200 {
		t.Fatalf("phone mute = %d", mw.Code)
	}
	if err := h.SetHostAudioMute("p1", true, false); err != nil {
		t.Fatal(err)
	}
	if err := h.SetHostAudioMute("p1", false, false); err != nil {
		t.Fatal(err)
	}
	if !peer.status.MicrophoneMuted {
		t.Fatal("host unmute bypassed phone-side mute consent")
	}

	// Verify PhoneStatuses exposes authoritative HostMuted / HostDeafened.
	if err := h.SetHostAudioMute("p1", false, true); err != nil {
		t.Fatal(err)
	}
	list := h.PhoneStatuses()
	if len(list) != 1 || list[0].HostMuted || !list[0].HostDeafened {
		t.Fatalf("PhoneStatuses = %+v", list)
	}

	// Verify GET /status includes host_muted / host_deafened (omitted when false).
	getStatus := func() string {
		r := httptest.NewRequest("GET", "https://192.168.1.2/status", nil)
		r.Header.Set("X-Test-Client", "p1")
		r.Header.Set("Authorization", "Bearer "+offer.Session)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != 200 {
			t.Fatalf("GET /status = %d %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	if body := getStatus(); !strings.Contains(body, `"host_deafened":true`) || strings.Contains(body, `"host_muted"`) {
		t.Fatalf("unexpected /status when deafened only: %s", body)
	}
	if err := h.SetHostAudioMute("p1", true, false); err != nil {
		t.Fatal(err)
	}
	if body := getStatus(); !strings.Contains(body, `"host_muted":true`) || strings.Contains(body, `"host_deafened"`) {
		t.Fatalf("unexpected /status when muted only: %s", body)
	}
	if err := h.SetHostAudioMute("p1", false, false); err != nil {
		t.Fatal(err)
	}
	if body := getStatus(); strings.Contains(body, `"host_muted"`) || strings.Contains(body, `"host_deafened"`) {
		t.Fatalf("expected host audio flags omitted when false: %s", body)
	}

	// Desktop playback that cannot change must not keep Mute from closing the
	// phone's microphone. The error is still reported.
	if mw = do("/microphone", offer.Session, `{"version":3,"muted":false}`); mw.Code != 200 || peer.status.MicrophoneMuted {
		t.Fatalf("phone unmute = %d, microphone muted=%v", mw.Code, peer.status.MicrophoneMuted)
	}
	peer.mu.Lock()
	peer.failDesktop = true
	peer.mu.Unlock()
	if err := h.SetHostAudioMute("p1", true, false); err == nil {
		t.Fatal("the desktop playback error was not reported")
	}
	if !peer.status.MicrophoneMuted {
		t.Fatal("Mute left the microphone open because desktop playback failed")
	}
}

func TestCancelledOffersEnforcePerClientCapAndRevokePrunes(t *testing.T) {
	auth := &multiAuthority{allowed: map[string]bool{"p1": true, "p2": true}}
	h, err := NewPairedHost(auth, func(time.Time, OfferOptions) (Resources, error) {
		return Resources{Peer: &fakePeer{}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close("test")

	cancel := func(client string) int {
		nonce, err := Secret()
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "https://192.168.1.2/cancel-offer", strings.NewReader(`{"version":3}`))
		r.Header.Set("X-Test-Client", client)
		r.Header.Set(offerAttemptHeader, nonce)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for i := 0; i < maxCancelledOffersPerClient; i++ {
		if code := cancel("p1"); code != 200 {
			t.Fatalf("p1 cancel %d = %d, want 200", i, code)
		}
	}
	if code := cancel("p1"); code != 429 {
		t.Fatalf("p1 cancel over per-client cap = %d, want 429", code)
	}
	// p2 must still be allowed to cancel its own offers.
	if code := cancel("p2"); code != 200 {
		t.Fatalf("p2 cancel blocked by p1 = %d, want 200", code)
	}
	auth.allowed["p1"] = false
	h.Revoke("p1")
	h.mu.Lock()
	remaining := len(h.cancelledOffers)
	h.mu.Unlock()
	if remaining != 1 {
		t.Fatalf("expected only p2 tombstone after revoking p1, got %d", remaining)
	}
}

func TestApplyInitialDesktopMuteFailsClosedWithoutDesktopPeer(t *testing.T) {
	auth := &multiAuthority{allowed: map[string]bool{"p1": true}}
	h, err := NewPairedHost(auth, func(time.Time, OfferOptions) (Resources, error) {
		return Resources{ID: 1, Peer: &fakePeer{}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close("test")

	if err := h.SetHostAudioMute("p1", false, true); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "https://192.168.1.2/offer", strings.NewReader(`{"version":3}`))
	r.Header.Set("X-Test-Client", "p1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 {
		t.Fatalf("expected 500 when peer lacks DesktopPeer while deafened, got %d", w.Code)
	}
}
