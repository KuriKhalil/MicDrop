package com.maskarauder.micdrop

internal data class MicrophoneApplyOutcome(
    val appliedMuted: Boolean?,
    val controlDirty: Boolean,
    val desiredMuted: Boolean,
    val pending: Boolean,
)

// Commit an unmute only when the local sample gate actually opened. If the user
// flipped back to muted (or network hold intervened) while the host gate request
// was in flight, keep controlDirty = true so a subsequent flip back to unmuted
// cannot skip opening the local sample gate.
internal fun resolveMicrophoneApplyOutcome(
    muted: Boolean,
    desired: Boolean,
    captureEnabled: Boolean,
    previousApplied: Boolean?,
): MicrophoneApplyOutcome {
    if (!muted && !captureEnabled) {
        return MicrophoneApplyOutcome(
            appliedMuted = previousApplied,
            controlDirty = true,
            desiredMuted = desired,
            pending = true,
        )
    }
    return MicrophoneApplyOutcome(
        appliedMuted = muted,
        controlDirty = false,
        desiredMuted = desired,
        pending = desired != muted,
    )
}
