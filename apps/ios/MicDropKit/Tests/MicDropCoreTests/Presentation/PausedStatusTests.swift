import Foundation
import MicDropCore
import XCTest

/// A paused playback session tells its owner how to get the audio back. Play is a media control (lock screen,
/// Control Center); in the app the action is the button in the action bar. The status card names Reconnect only
/// while that button is offered, and the lifecycle text that the media controls rely on stays as it is.
final class PausedStatusTests: XCTestCase {
    private let paused = SessionLifecycle.Messages.paused
    private let acknowledged = "\nWindows acknowledged Stop."
    private let hint = "Paused. Tap Reconnect here or Play in the media controls."

    private func render(
        _ phase: SessionPhase = .paused, message: String, _ configure: (inout ControlsInput) -> Void = { _ in }
    ) -> ControlsRender {
        PresentationFixtures.derive { input in
            input.saved = PresentationFixtures.pairedSaved
            input.session = PresentationFixtures.session(phase, message: message)
            configure(&input)
        }
    }

    func testASavedConnectionNamesReconnectAndKeepsTheAcknowledgement() {
        XCTAssertEqual(Strings.statusPausedReconnect, hint)
        XCTAssertEqual(paused, "Paused. Play reconnects to live audio.")

        let acknowledgedPause = render(message: paused + acknowledged)
        XCTAssertTrue(acknowledgedPause.connectEnabled)
        XCTAssertEqual(acknowledgedPause.connectLabel, Strings.reconnect)
        XCTAssertEqual(acknowledgedPause.statusTitle, "Paused")
        XCTAssertEqual(acknowledgedPause.statusText, PresentationFixtures.destination + "\n" + hint + acknowledged)

        let plainPause = render(message: paused)
        XCTAssertEqual(plainPause.statusText, PresentationFixtures.destination + "\n" + hint)
    }

    func testAnotherActionOrADisabledOneKeepsTheLifecycleText() {
        let unchanged = PresentationFixtures.destination + "\n" + paused + acknowledged

        // A pasted invitation makes the button Connect, and it may be for another computer.
        let pasted = render(message: paused + acknowledged) { $0.entered = "micdrop://pair/v1/example" }
        XCTAssertTrue(pasted.connectEnabled)
        XCTAssertEqual(pasted.connectLabel, Strings.connect)
        XCTAssertEqual(pasted.statusText, unchanged)

        // Without a saved connection there is nothing to reconnect to from the app.
        let unsaved = render(message: paused + acknowledged) { $0.saved = PresentationFixtures.emptySaved }
        XCTAssertFalse(unsaved.connectEnabled)
        XCTAssertEqual(unsaved.statusText, unchanged)

        // A connection attempt that is already under way.
        let pending = render(message: paused + acknowledged) { $0.pendingConnect = true }
        XCTAssertFalse(pending.connectEnabled)
        XCTAssertEqual(pending.connectLabel, Strings.connecting)
        XCTAssertEqual(pending.statusText, unchanged)

        // The saved connection is still being read or written.
        let working = render(message: paused + acknowledged) { $0.saved.working = true }
        XCTAssertFalse(working.connectEnabled)
        XCTAssertEqual(working.statusText, unchanged)

        // Still pausing: the button is not offered until the stream has ended.
        let pausing = render(.pausing, message: paused)
        XCTAssertFalse(pausing.connectEnabled)
        XCTAssertEqual(pausing.statusText, PresentationFixtures.destination + "\n" + paused)
    }

    func testOtherPausesKeepTheirOwnText() {
        let interrupted = render(.interrupted, message: SessionLifecycle.Messages.automaticPause)
        XCTAssertEqual(
            interrupted.statusText, PresentationFixtures.destination + "\n" + SessionLifecycle.Messages.automaticPause)

        // Listen and talk resumes from its own button.
        let duplex = render(message: paused) { $0.mic = PresentationFixtures.mic(.paused, mode: .duplex) }
        XCTAssertEqual(duplex.connectLabel, Strings.resumeDuplex)
        XCTAssertFalse(duplex.statusText.contains(hint))
    }
}
