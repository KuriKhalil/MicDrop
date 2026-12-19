import AVFoundation
import XCTest

@testable import MicDrop

final class AudioSessionInterruptionTests: XCTestCase {
    func testRouteDisconnectionUsesSDKReasonAndDoesNotBecomeFocusLoss() {
        let reason = AudioSessionEventMonitor.InterruptionReason(
            rawValue: AVAudioSession.InterruptionReason.routeDisconnected.rawValue)
        XCTAssertEqual(reason, .routeDisconnected)
        XCTAssertEqual(reason.avReason, .routeDisconnected)
        XCTAssertFalse(reason.isFocusLoss)
        XCTAssertTrue(AudioSessionEventMonitor.InterruptionReason(rawValue: nil).isFocusLoss)
        XCTAssertTrue(AudioSessionEventMonitor.InterruptionReason(rawValue: UInt.max).isFocusLoss)
    }

    func testRouteDisconnectionDoesNotLatchMonitorInterruptedFlag() {
        let monitor = AudioSessionEventMonitor(center: NotificationCenter())
        XCTAssertFalse(monitor.isInterrupted)
        monitor.deliver(.interruptionBegan(.routeDisconnected))
        XCTAssertFalse(monitor.isInterrupted, "routeDisconnected has no matching .ended and must not latch")
        monitor.deliver(.interruptionBegan(.default))
        XCTAssertTrue(monitor.isInterrupted)
        monitor.deliver(.interruptionEnded(shouldResume: true))
        XCTAssertFalse(monitor.isInterrupted)
    }
}
