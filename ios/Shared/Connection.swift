import Foundation

struct Connection {
    /// Résumé sur le réseau local, en HTTPS avec un certificat auto-signé dont
    /// la clé publique est épinglée (D46).
    static let server = "https://192.168.1.21:8443/api/mobile/summary"
    /// Ancienne adresse en clair, remplacée à la lecture des réglages.
    static let legacyServer = "http://192.168.1.21:8090/api/mobile/summary"
    /// SHA-256, en base64, de la clé publique du serveur local au format DER
    /// SubjectPublicKeyInfo (comme `curl --pinnedpubkey`). Donnée publique.
    static let localPin = "XhxT7vM86BQYjB49mba4+xA4b722EFtKrk+h/NYV7tc="
    static let tunnel = "https://projview.lumero.fr/api/mobile/summary"
    static var local: String {
        #if DEBUG
        let ats = Bundle.main.infoDictionary?["NSAppTransportSecurity"] as? [String: Any]
        let domains = ats?["NSExceptionDomains"] as? [String: Any]
        if let ip = domains?.keys.first, ip != "192.168.1.21", ip.hasPrefix("192.168.1.") {
            return "http://\(ip):8000/summary.json"
        }
        #endif
        return server
    }

    var localURL = local
    var tunnelURL = tunnel
    var bearer = ""
    var clientID = ""
    var clientSecret = ""

    var fixture: Bool { localURL != Self.server }
    var hasAccess: Bool { !clientID.isEmpty && !clientSecret.isEmpty }

    static func saved(_ store: SummaryStore, _ secrets: SecretStore) -> Self {
        var result = Self()
        guard !result.fixture else { return result }
        result.localURL = migrateLocal(store) ?? local
        result.tunnelURL = store.defaults.string(forKey: "tunnelURL") ?? tunnel
        result.bearer = secrets.read() ?? ""
        result.clientID = secrets.accessID.read() ?? ""
        result.clientSecret = secrets.accessSecret.read() ?? ""
        return result
    }

    /// Adresse locale enregistrée ; l'ancienne adresse en clair est remplacée
    /// par l'adresse HTTPS, sans toucher aux secrets du trousseau.
    static func migrateLocal(_ store: SummaryStore) -> String? {
        guard let saved = store.summaryURL?.absoluteString else { return nil }
        guard saved == legacyServer else { return saved }
        store.summaryURL = URL(string: server)
        return server
    }

    /// Hôte et port soumis à l'épinglage (adresse locale réelle seulement).
    static var pinnedEndpoint: (host: String, port: Int)? {
        guard let url = URL(string: server), let host = url.host(), let port = url.port else { return nil }
        return (host, port)
    }

    func validate() throws {
        guard localURL == Self.local, tunnelURL == Self.tunnel else { throw FetchError.address }
        guard !fixture else { return }
        // Hors résumé d'essai (DEBUG), aucune requête en clair.
        guard [localURL, tunnelURL].allSatisfy({ URL(string: $0)?.scheme == "https" }) else {
            throw FetchError.address
        }
        guard !bearer.isEmpty else { throw FetchError.token }
        for field in [bearer, clientID, clientSecret] {
            guard field.utf8.allSatisfy({ (33...126).contains($0) }) else { throw FetchError.credentials }
        }
    }
}

extension SecretStore {
    var accessID: Self { var copy = self; copy.account += "-access-id"; return copy }
    var accessSecret: Self { var copy = self; copy.account += "-access-secret"; return copy }
}
