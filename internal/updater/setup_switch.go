// SPDX-License-Identifier: MPL-2.0

package updater

// resumeHostSwitch tells setup that this update stopped a running host.
// deploy/windows/MicDrop.iss reads it as {param:RESUMEHOST|0}; its last page
// then offers to start MicDrop and that host again, instead of only opening
// the window. Silent runs start nothing, with or without it.
const resumeHostSwitch = "/RESUMEHOST=1"

// setupArguments returns the command line that the downloaded setup gets.
func setupArguments(resumeHost bool) []string {
	if resumeHost {
		return []string{resumeHostSwitch}
	}
	return nil
}
