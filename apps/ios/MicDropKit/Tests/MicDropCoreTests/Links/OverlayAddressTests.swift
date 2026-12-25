import XCTest

@testable import MicDropCore

final class OverlayAddressTests: XCTestCase {
    func testOverlayRangeIsAcceptedAndMarked() throws {
        for address in ["100.64.0.0", "100.100.1.2", "100.127.255.255"] {
            let endpoint = try LANEndpoint(host: address, port: 9844)
            XCTAssertTrue(endpoint.host.isOverlay, address)
            XCTAssertEqual(endpoint.description, "\(address):9844")
        }
    }

    func testLanAddressesAreNotOverlay() throws {
        for address in ["10.0.0.1", "172.16.0.1", "192.168.137.1"] {
            XCTAssertFalse(try PrivateIPv4(validating: address).isOverlay, address)
        }
    }

    func testPublicNeighboursStayRejected() {
        for address in ["100.63.255.255", "100.128.0.0", "8.8.8.8", "127.0.0.1", "100.064.0.1"] {
            XCTAssertThrowsError(try PrivateIPv4(validating: address), address)
        }
    }
}
