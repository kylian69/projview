import Foundation

struct Connection {
    static let server = "http://192.168.1.21:8090/api/mobile/summary"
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
        result.localURL = store.summaryURL?.absoluteString ?? local
        result.tunnelURL = store.defaults.string(forKey: "tunnelURL") ?? tunnel
        result.bearer = secrets.read() ?? ""
        result.clientID = secrets.accessID.read() ?? ""
        result.clientSecret = secrets.accessSecret.read() ?? ""
        return result
    }

    func validate() throws {
        guard localURL == Self.local, tunnelURL == Self.tunnel else { throw FetchError.address }
        guard !fixture else { return }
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
