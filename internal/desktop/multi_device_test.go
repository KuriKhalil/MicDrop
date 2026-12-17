// SPDX-License-Identifier: MPL-2.0

package desktop

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maskarauder/MicDrop/internal/phonecontrol"
)

func TestSettingsDeviceAudioPersistenceAndValidation(t *testing.T) {
	dir := t.TempDir()
	k1 := strings.Repeat("a", 64)
	k2 := strings.Repeat("1", 64)

	s := Defaults()
	s.SetDeviceAudio(k1, DeviceAudioState{Muted: true})
	s.SetDeviceAudio(k2, DeviceAudioState{Deafened: true})
	if err := SaveSettings(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSettings(dir)
	if err != nil || !got.Equal(s) {
		t.Fatalf("got=%+v err=%v want=%+v", got, err, s)
	}

	// Clearing both flags omits the entry and keeps Equal/Clone consistent.
	s.SetDeviceAudio(k1, DeviceAudioState{})
	s.SetDeviceAudio(k2, DeviceAudioState{})
	if s.DeviceAudio != nil || !s.Equal(Defaults()) {
		t.Fatalf("expected cleared DeviceAudio, got %+v", s.DeviceAudio)
	}
	if err := SaveSettings(dir, s); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "desktop-v1.json"))
	if strings.Contains(string(raw), "device_audio") {
		t.Fatalf("empty device_audio was serialized: %s", raw)
	}

	// Invalid keys are rejected without overwriting the file.
	for _, bad := range []string{"", "short", strings.Repeat("A", 64), strings.Repeat("g", 64)} {
		invalid := Defaults()
		invalid.DeviceAudio = map[string]DeviceAudioState{bad: {Muted: true}}
		if invalid.Validate() == nil {
			t.Fatalf("accepted invalid device audio key %q", bad)
		}
	}

	// Clone isolates DeviceAudio maps.
	orig := Defaults()
	orig.SetDeviceAudio(k1, DeviceAudioState{Muted: true})
	cloned := orig.Clone()
	cloned.SetDeviceAudio(k1, DeviceAudioState{Deafened: true})
	if !orig.DeviceAudio[k1].Muted || orig.DeviceAudio[k1].Deafened {
		t.Fatalf("Clone aliased DeviceAudio: %+v", orig.DeviceAudio)
	}
}

func TestControllerTracksMultipleConcurrentPhonesAndDeviceAudio(t *testing.T) {
	k1 := strings.Repeat("a", 64)
	k2 := strings.Repeat("b", 64)

	var emit func(Event)
	commands := make(chan Command, 16)
	var receivedSettings Settings
	ready := make(chan struct{})
	c := NewController(Backend{
		Run: func(ctx context.Context, settings Settings, in <-chan Command, send func(Event)) error {
			receivedSettings = settings.Clone()
			emit = send
			send(Event{Kind: "ready", Message: "ready"})
			close(ready)
			for {
				select {
				case cmd := <-in:
					commands <- cmd
				case <-ctx.Done():
					return nil
				}
			}
		},
	})
	startSettings := Defaults()
	startSettings.SetDeviceAudio(k1, DeviceAudioState{Muted: true})
	if err := c.Start(startSettings); err != nil {
		t.Fatal(err)
	}
	defer func() { <-c.Stop() }()
	<-ready

	if !receivedSettings.DeviceAudio[k1].Muted {
		t.Fatalf("backend did not receive initial device audio: %+v", receivedSettings.DeviceAudio)
	}

	emit(Event{Kind: "phones", Phones: []Phone{{Name: "Alpha", Key: k1}, {Name: "Beta", Key: k2}}})
	emit(Event{Kind: "session_begin", Session: 1, PhoneKey: k1})
	emit(Event{Kind: "session_status", Session: 1, State: "connected"})
	emit(Event{Kind: "session_begin", Session: 2, PhoneKey: k2})
	emit(Event{Kind: "session_status", Session: 2, State: "connected"})
	c.Notices()

	snap := c.Snapshot()
	if snap.Status != "2 phones connected" || !snap.HasActiveSession() {
		t.Fatalf("status=%q active=%v", snap.Status, snap.HasActiveSession())
	}
	byKey := map[string]DeviceConnection{}
	for _, row := range snap.Connections {
		byKey[row.Key] = row
	}
	if byKey[k1].State != "connected" || byKey[k1].Session != 1 || !byKey[k1].HostMuted || byKey[k1].HostDeafened {
		t.Fatalf("k1=%+v", byKey[k1])
	}
	if byKey[k2].State != "connected" || byKey[k2].Session != 2 || byKey[k2].HostMuted || byKey[k2].HostDeafened {
		t.Fatalf("k2=%+v", byKey[k2])
	}

	// Phone settings commands target each phone's own session independently.
	now := time.Now()
	emit(Event{Kind: "phone_state", Session: 1, Connection: &DeviceConnection{Key: k1, UpdatedAt: now, Settings: controlSnapshot()}})
	emit(Event{Kind: "phone_state", Session: 2, Connection: &DeviceConnection{Key: k2, UpdatedAt: now, Settings: controlSnapshot()}})
	edit := phonecontrol.Edit{BaseRevision: strings.Repeat("a", 64), Changes: map[string]json.RawMessage{"audio.fast_recovery": json.RawMessage("false")}}
	if err := c.Command(Command{Action: "phone_settings", Value: k1, Session: 1, Settings: &edit}); err != nil {
		t.Fatalf("k1 settings failed: %v", err)
	}
	if err := c.Command(Command{Action: "phone_settings", Value: k2, Session: 2, Settings: &edit}); err != nil {
		t.Fatalf("k2 settings failed: %v", err)
	}
	c1, c2 := <-commands, <-commands
	if c1.Value != k1 || c1.Session != 1 || c2.Value != k2 || c2.Session != 2 {
		t.Fatalf("unexpected settings commands: %+v %+v", c1, c2)
	}

	// Toggle deafen on k2 independently of k1; stale phone_state does not overwrite it.
	if err := c.Command(Command{Action: "device_audio", Value: k2, Audio: &DeviceAudioState{Deafened: true}}); err != nil {
		t.Fatalf("device_audio failed: %v", err)
	}
	acmd := <-commands
	if acmd.Action != "device_audio" || acmd.Value != k2 || acmd.Audio.Muted || !acmd.Audio.Deafened {
		t.Fatalf("unexpected device_audio command: %+v", acmd)
	}
	emit(Event{Kind: "phone_state", Session: 2, Connection: &DeviceConnection{Key: k2, UpdatedAt: now, HostDeafened: false}})
	snap = c.Snapshot()
	for _, row := range snap.Connections {
		if row.Key == k2 && !row.HostDeafened {
			t.Fatal("stale phone_state cleared HostDeafened")
		}
	}

	// Pausing k1 while k2 stays connected keeps Status at "Phone connected",
	// and k1's later resume stays quiet without a second "Phone connected" notice.
	emit(Event{Kind: "session_end", Session: 1, Message: "receiver_pause"})
	snap = c.Snapshot()
	if snap.Status != "Phone connected" || !snap.HasActiveSession() {
		t.Fatalf("after k1 pause: status=%q active=%v", snap.Status, snap.HasActiveSession())
	}
	c.Notices()
	emit(Event{Kind: "session_begin", Session: 3, PhoneKey: k1, Resuming: true, ResumeReason: "manual"})
	emit(Event{Kind: "session_status", Session: 3, State: "connected"})
	if notices := c.Notices(); len(notices) != 0 {
		t.Fatalf("expected quiet resume for k1, got %+v", notices)
	}

	// Stopping both clears HasActiveSession.
	emit(Event{Kind: "session_end", Session: 2, Message: "receiver_stop"})
	emit(Event{Kind: "session_end", Session: 3, Message: "receiver_stop"})
	snap = c.Snapshot()
	if snap.HasActiveSession() || snap.Status != "Ready for a paired phone" {
		t.Fatalf("after both stopped: status=%q active=%v", snap.Status, snap.HasActiveSession())
	}
}
