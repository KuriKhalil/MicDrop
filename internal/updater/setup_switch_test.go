// SPDX-License-Identifier: MPL-2.0

package updater

import (
	"slices"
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
