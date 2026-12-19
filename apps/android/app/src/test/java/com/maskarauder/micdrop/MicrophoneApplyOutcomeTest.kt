package com.maskarauder.micdrop

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MicrophoneApplyOutcomeTest {
    @Test fun commitsSteadyMuteAndUnmuteWithoutPending() {
        val muted = resolveMicrophoneApplyOutcome(muted = true, desired = true, captureEnabled = false, previousApplied = false)
        assertEquals(true, muted.appliedMuted)
        assertFalse(muted.controlDirty)
        assertTrue(muted.desiredMuted)
        assertFalse(muted.pending)

        val unmuted = resolveMicrophoneApplyOutcome(muted = false, desired = false, captureEnabled = true, previousApplied = true)
        assertEquals(false, unmuted.appliedMuted)
        assertFalse(unmuted.controlDirty)
        assertFalse(unmuted.desiredMuted)
        assertFalse(unmuted.pending)
    }

    @Test fun midFlightFlipDuringUnmuteKeepsDirtyAndPendingInsteadOfCommittingOpen() {
        // User tapped Mute while setHostMicrophoneGate(false) was in flight, so the local gate stayed closed.
        val flippedToMute = resolveMicrophoneApplyOutcome(muted = false, desired = true, captureEnabled = false, previousApplied = true)
        assertEquals(true, flippedToMute.appliedMuted)
        assertTrue(flippedToMute.controlDirty)
        assertTrue(flippedToMute.desiredMuted)
        assertTrue(flippedToMute.pending)

        // Even if user flipped back to Unmute (or network hold blocked opening the gate), controlDirty stays true.
        val doubleFlipped = resolveMicrophoneApplyOutcome(muted = false, desired = false, captureEnabled = false, previousApplied = true)
        assertEquals(true, doubleFlipped.appliedMuted)
        assertTrue(doubleFlipped.controlDirty)
        assertFalse(doubleFlipped.desiredMuted)
        assertTrue(doubleFlipped.pending)
    }

    @Test fun midFlightUnmuteDuringMuteKeepsPendingUntilNextApply() {
        val outcome = resolveMicrophoneApplyOutcome(muted = true, desired = false, captureEnabled = false, previousApplied = false)
        assertEquals(true, outcome.appliedMuted)
        assertFalse(outcome.controlDirty)
        assertFalse(outcome.desiredMuted)
        assertTrue(outcome.pending)
    }
}
