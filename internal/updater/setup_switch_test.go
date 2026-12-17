// SPDX-License-Identifier: MPL-2.0

package updater

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestSetupArguments(t *testing.T) {
	if got := setupArguments(false); len(got) != 0 {
		t.Fatalf("setup without a host to resume got %q", got)
	}
	if got := setupArguments(true); !slices.Equal(got, []string{resumeHostSwitch}) {
		t.Fatalf("setup with a host to resume got %q", got)
	}
}

// The switch only works if setup reads the same name and value, and only the
// entry that starts the host may depend on it. Silent runs start nothing.
func TestSetupSwitchMatchesTheInstaller(t *testing.T) {
	data, err := os.ReadFile("../../deploy/windows/MicDrop.iss")
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	name, value, ok := strings.Cut(strings.TrimPrefix(resumeHostSwitch, "/"), "=")
	if !ok {
		t.Fatalf("%q is not a /NAME=value switch", resumeHostSwitch)
	}
	if reads := "ExpandConstant('{param:" + name + "|0}') = '" + value + "'"; !strings.Contains(script, reads) {
		t.Fatalf("MicDrop.iss does not test %s", reads)
	}
	var entries []string
	for line := range strings.Lines(script) {
		if strings.HasPrefix(line, `Filename: "{app}\MicDrop.exe"`) {
			entries = append(entries, strings.TrimSpace(line))
		}
	}
	if len(entries) != 2 {
		t.Fatalf("MicDrop.iss starts MicDrop.exe from %d entries, want the plain one and the one that resumes the host: %q", len(entries), entries)
	}
	for _, entry := range entries {
		resumes := strings.Contains(entry, `Parameters: "desktop --background"`)
		check := "Check: not IsRemoving and not ResumingHost;"
		if resumes {
			check = "Check: not IsRemoving and ResumingHost;"
		}
		for _, want := range []string{check, "Flags: nowait postinstall skipifsilent;", "BeforeInstall: ReleaseGuards"} {
			if !strings.Contains(entry, want) {
				t.Errorf("entry %q lacks %q", entry, want)
			}
		}
	}
}
