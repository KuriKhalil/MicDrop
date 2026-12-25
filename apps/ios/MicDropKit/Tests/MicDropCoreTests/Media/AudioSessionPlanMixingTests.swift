// SPDX-License-Identifier: MPL-2.0
import XCTest

@testable import MicDropCore

/// Desktop audio must keep playing while another iPhone app plays, and the other way round.
final class AudioSessionPlanMixingTests: XCTestCase {
    private let processing = [
        MicrophoneProcessing(echoCancellation: false, noiseReduction: false),
        MicrophoneProcessing(echoCancellation: true, noiseReduction: false),
    ]

    func testPlaybackMixesWithOtherApps() {
        XCTAssertTrue(AudioSessionPlan.playback().mixable)
        XCTAssertTrue(AudioSessionPlan.playback(playAndRecordFallback: true).mixable)
    }

    func testBuiltInMicrophoneRowsMixAndStayOnA2DP() {
        for mode in [StreamMode.microphone, .duplex] {
            for value in processing {
                let plan = AudioSessionPlan.make(mode: mode, input: .builtIn, processing: value)
                XCTAssertTrue(plan.mixable, "\(mode)")
                XCTAssertTrue(plan.options.contains(.allowBluetoothA2DP), "\(mode)")
                XCTAssertFalse(plan.usesBluetoothHFP, "\(mode)")
            }
        }
    }

    func testReadBackRequiresMixing() {
        let plan = AudioSessionPlan.playback()
        XCTAssertTrue(plan.acceptsReadBack(category: .playback, mode: .default, optionsRawValue: 0x1))
        XCTAssertFalse(plan.acceptsReadBack(category: .playback, mode: .default, optionsRawValue: 0))
    }
}
