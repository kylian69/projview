import Foundation
import Testing
@testable import ProjviewApp

struct NetworkTests {
    @Test(arguments: [200, 302, 503, 401, 403, 404, -1, -2, -3])
    func routing(_ status: Int) async throws {
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        let file = FileManager.default.temporaryDirectory.appendingPathComponent(suite)
        let store = SummaryStore(defaults: defaults, fileURL: file)
        let log = EventLogTests.tempLog()
        let secrets = SecretStore(account: suite, accessGroup: nil)
        let keys = [secrets, secrets.accessID, secrets.accessSecret]
        let values = keys.map { _ in UUID().uuidString }
        defer {
            keys.forEach { $0.delete() }
            log.clear()
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: file)
        }
        for (key, value) in zip(keys, values) { #expect(key.save(value) == 0) }
        let data = try SummaryTests.fixture()
        try store.save(data)
        let failure = NSError(domain: "test", code: 1,
                              userInfo: [NSLocalizedDescriptionKey: values.joined()])
        var calls = 0
        // Sans profil de signature lisible, la date n'est pas envoyée.
        let expiry = status == 302 ? nil : AppExpiryTests.expiry
        let client = SummaryClient(store: store, secrets: secrets, log: log, expiry: expiry) { request in
            calls += 1
            let local = calls == 1
            #expect(request.value(forHTTPHeaderField: "X-Projview-App-Expires")
                    == expiry.map { _ in "2026-12-25T10:57:16Z" })
            #expect(request.url?.absoluteString == (local ? Connection.server : Connection.tunnel))
            #expect(request.timeoutInterval == (local ? 2.5 : 8))
            let header = request.value(forHTTPHeaderField:)
            #expect(header("Authorization") == "Bearer " + values[0])
            #expect(header("CF-Access-Client-Id") == (local ? nil : values[1]))
            #expect(header("CF-Access-Client-Secret") == (local ? nil : values[2]))
            if status == -3 { throw failure }
            if local && status == -1 { throw URLError(.timedOut) }
            if local && status == -2 { return (Data("{}".utf8), 200) }
            return (data, local ? status : 200)
        }
        if [401, 403, 404, -3].contains(status) {
            await #expect(throws: FetchError.self) { try await client.fetch(from: .widget) }
            #expect(store.lastFetch == nil)
            #expect(store.lastError != nil)
        } else {
            let receipt = try await client.fetch(from: .widget)
            #expect(receipt.bytes == data.count)
            #expect(receipt.route == (status == 200 ? "Réseau local" : "Tunnel"))
            #expect(store.lastFetch != nil)
        }
        #expect(calls == ([200, 401, 403, 404].contains(status) ? 1 : 2))
        #expect(try Data(contentsOf: file) == data)
        let persisted = log.exportText() + String(describing: defaults.persistentDomain(forName: suite))
        for value in values { #expect(!persisted.contains(value)) }
    }

    @Test func rejectsOtherDestinations() {
        var config = Connection()
        config.tunnelURL += "?extra"
        #expect(throws: FetchError.address) { try config.validate() }
        config = Connection()
        config.localURL += "/other"
        #expect(throws: FetchError.address) { try config.validate() }
    }

    /// Aucune exception ATS, sauf l'IP du MacBook pour le résumé d'essai.
    @Test func targetedATS() {
        let ats = Bundle.main.infoDictionary?["NSAppTransportSecurity"] as? [String: Any]
        if Connection.local == Connection.server {
            #expect(ats == nil)
        } else {
            #expect((ats?["NSExceptionDomains"] as? [String: Any])?.count == 1)
            #expect(ats?["NSAllowsLocalNetworking"] == nil)
        }
    }
}

struct FixtureTests {
    @Test(.enabled(if: Connection.local != Connection.server))
    func readsMacBook() async throws {
        let log = EventLogTests.tempLog()
        defer { log.clear() }
        var config = Connection()
        config.bearer = UUID().uuidString
        config.clientID = UUID().uuidString
        config.clientSecret = UUID().uuidString
        let client = SummaryClient(log: log)
        let result = try await client.fetch(from: .widget, trial: config)
        #expect(result.route == "Réseau local")
        #expect(result.summary == (try Summary.decoder.decode(Summary.self, from: SummaryTests.fixture())))
    }
}
