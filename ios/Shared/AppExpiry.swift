import Foundation

/// Date après laquelle iOS refuse d'ouvrir l'app : celle du profil de
/// signature, valable 7 jours avec un compte Apple gratuit.
enum AppExpiry {
    /// Le profil est un message signé qui contient une plist en clair.
    /// Absent sur le simulateur.
    static func date(profile: Data) -> Date? {
        guard let start = profile.range(of: Data("<?xml".utf8)),
              let end = profile.range(of: Data("</plist>".utf8),
                                      in: start.lowerBound..<profile.endIndex),
              let plist = try? PropertyListSerialization.propertyList(
                from: profile[start.lowerBound..<end.upperBound], format: nil) as? [String: Any]
        else { return nil }
        return plist["ExpirationDate"] as? Date
    }

    static var current: Date? {
        guard let url = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
              let data = try? Data(contentsOf: url) else { return nil }
        return date(profile: data)
    }
}
