import Foundation

/// Réglages et dernier résumé, rangés dans l'App Group pour que les widgets
/// et la Live Activity lisent ce que l'application a reçu.
struct SummaryStore {
    var defaults: UserDefaults = AppGroup.defaults
    var fileURL: URL = AppGroup.containerURL.appendingPathComponent("summary.json")

    private enum Key {
        static let summaryURL = "summaryURL"
        static let webURL = "webURL"
        static let lastFetch = "lastFetch"
        static let lastError = "lastError"
    }

    /// Adresse du résumé en lecture seule (pour l'étude : fichier d'exemple
    /// servi depuis le MacBook, puis `GET /api/mobile/summary`).
    var summaryURL: URL? {
        get { defaults.string(forKey: Key.summaryURL).flatMap(Self.validURL) }
        nonmutating set { defaults.set(newValue?.absoluteString, forKey: Key.summaryURL) }
    }

    /// Adresse de la PWA, pour « Ouvrir dans projview ».
    var webURL: URL {
        get {
            defaults.string(forKey: Key.webURL).flatMap(Self.validURL)
                ?? URL(string: "https://projview.lumero.fr")!
        }
        nonmutating set { defaults.set(newValue.absoluteString, forKey: Key.webURL) }
    }

    var lastFetch: Date? {
        get { defaults.object(forKey: Key.lastFetch) as? Date }
        nonmutating set { defaults.set(newValue, forKey: Key.lastFetch) }
    }

    var lastError: String? {
        get { defaults.string(forKey: Key.lastError) }
        nonmutating set { defaults.set(newValue, forKey: Key.lastError) }
    }

    func load() -> Summary? {
        guard let data = try? Data(contentsOf: fileURL) else { return nil }
        return try? Summary.decoder.decode(Summary.self, from: data)
    }

    func save(_ data: Data) throws {
        try data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    /// N'accepte que http(s) avec un hôte : rien d'autre ne doit recevoir
    /// le secret.
    static func validURL(_ s: String) -> URL? {
        guard let u = URL(string: s.trimmingCharacters(in: .whitespacesAndNewlines)),
              let scheme = u.scheme?.lowercased(), scheme == "http" || scheme == "https",
              let host = u.host, !host.isEmpty else { return nil }
        return u
    }
}

extension SummaryStore {
    func recentRead(now: Date = .now) -> Bool {
        guard let lastFetch, lastError == nil, (0..<5).contains(now.timeIntervalSince(lastFetch))
        else { return false }
        return load() != nil
    }
}
