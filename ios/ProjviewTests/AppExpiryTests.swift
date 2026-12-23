import Foundation
import Testing
@testable import ProjviewApp

struct AppExpiryTests {
    static let expiry = Date(timeIntervalSince1970: 1_798_196_236)

    /// Profil fictif : une plist entourée d'octets, comme dans la signature.
    static func profile(_ plist: [String: Any]) throws -> Data {
        let xml = try PropertyListSerialization.data(fromPropertyList: plist, format: .xml, options: 0)
        return Data([0x30, 0x82, 0xFF, 0x00]) + xml + Data([0x00, 0xA0, 0xFE])
    }

    @Test func readsDateInsideSignedProfile() throws {
        let data = try Self.profile(["Name": "essai", "ExpirationDate": Self.expiry])
        #expect(AppExpiry.date(profile: data) == Self.expiry)
    }

    @Test func unreadableProfileGivesNothing() throws {
        #expect(AppExpiry.date(profile: Data()) == nil)
        #expect(AppExpiry.date(profile: Data("<?xml tronqué".utf8)) == nil)
        #expect(AppExpiry.date(profile: try Self.profile(["Name": "essai"])) == nil)
    }

    @Test func remindsOneDayBefore() {
        let day: TimeInterval = 24 * 3600
        #expect(ExpiryReminder.fireDate(expiry: Self.expiry, now: Self.expiry - 7 * day) == Self.expiry - day)
        #expect(ExpiryReminder.fireDate(expiry: Self.expiry, now: Self.expiry - day) == nil)
        #expect(ExpiryReminder.fireDate(expiry: Self.expiry, now: Self.expiry + day) == nil)
    }

    @Test func messageGivesTheDate() {
        let body = ExpiryReminder.content(expiry: Self.expiry).body
        #expect(body.contains("décembre"))
        #expect(body.contains("MacBook"))
    }
}
