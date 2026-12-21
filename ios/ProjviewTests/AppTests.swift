import Foundation
import Security
import Testing
@testable import ProjviewApp

struct DeepLinkTests {
    @Test func parsesSessionAndHome() {
        #expect(DeepLink(url: URL(string: "projview://session/codex-019b2a7e_x.1")!)
                == .session(id: "codex-019b2a7e_x.1"))
        #expect(DeepLink(url: URL(string: "projview://session/3F2A-11")!) == .session(id: "3F2A-11"))
        #expect(DeepLink(url: URL(string: "projview://")!) == .home)
        #expect(DeepLink(url: URL(string: "projview://home")!) == .home)
        #expect(DeepLink(url: DeepLink.session(id: "abc").url) == .session(id: "abc"))
    }

    @Test(arguments: [
        "https://session/abc", "projview://session/", "projview://session/a/b",
        "projview://session/..", "projview://session/%3Cscript%3E", "projview://autre/abc",
        "projview://session/" + String(repeating: "a", count: 129),
    ])
    func rejectsOthers(_ s: String) {
        #expect(DeepLink(url: URL(string: s)!) == nil)
    }

    @Test func webURLPointsToPWASessionPage() {
        let base = URL(string: "https://projview.lumero.fr/quelque/chose?x=1#y")!
        #expect(DeepLink.webURL(base: base, sessionID: "abc-1")?.absoluteString
                == "https://projview.lumero.fr/#/session/abc-1")
        #expect(DeepLink.webURL(base: base, sessionID: "a/b") == nil)
    }
}

struct EventLogTests {
    static func tempLog() -> EventLog {
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("journal-\(UUID().uuidString).jsonl")
        return EventLog(url: url, maxLines: 10, keep: 6)
    }

    @Test func appendsInOrderAndExports() {
        let log = Self.tempLog()
        defer { log.clear() }
        let t0 = Date(timeIntervalSince1970: 1_797_000_000)
        log.append(.app, "un", at: t0)
        log.append(.background, "deux\ttab", at: t0.addingTimeInterval(60))
        let e = log.entries()
        #expect(e.map(\.message) == ["un", "deux\ttab"])
        #expect(e[1].source == .background)
        let lines = log.exportText().split(separator: "\n")
        #expect(lines.count == 2)
        #expect(lines[1].contains("\tbackground\t"))
    }

    @Test func trimsToKeepAndSkipsBrokenLines() throws {
        let log = Self.tempLog()
        defer { log.clear() }
        for i in 0..<11 { log.append(.widget, "\(i)") }
        #expect(log.entries().map(\.message) == ["5", "6", "7", "8", "9", "10"])
        let h = try FileHandle(forWritingTo: log.url)
        try h.seekToEnd()
        try h.write(contentsOf: Data("{pas du json\n".utf8))
        try h.close()
        log.append(.app, "après")
        #expect(log.entries().last?.message == "après")
        #expect(log.entries().count == 7)
    }
}

struct SummaryStoreTests {
    @Test func acceptsOnlyHTTPURLs() {
        #expect(SummaryStore.validURL(" http://192.168.1.10:8000/summary.json ") != nil)
        #expect(SummaryStore.validURL("https://projview.lumero.fr") != nil)
        #expect(SummaryStore.validURL("file:///etc/passwd") == nil)
        #expect(SummaryStore.validURL("javascript:alert(1)") == nil)
        #expect(SummaryStore.validURL("pas une url") == nil)
    }

    @Test func roundTripsSettingsAndSummary() throws {
        let suite = "projview-tests-\(UUID().uuidString)"
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let file = FileManager.default.temporaryDirectory.appendingPathComponent("\(suite).json")
        defer { try? FileManager.default.removeItem(at: file) }
        let store = SummaryStore(defaults: defaults, fileURL: file)
        #expect(store.summaryURL == nil)
        #expect(store.webURL.host == "projview.lumero.fr")
        store.summaryURL = URL(string: "http://10.0.0.2:8000/summary.json")
        #expect(store.summaryURL?.port == 8000)
        try store.save(SummaryTests.fixture())
        #expect(store.load()?.sessions.count == 4)
    }
}

struct SecretStoreTests {
    /// Sur le simulateur non signé, le groupe partagé n'est pas résolu :
    /// on vérifie le cycle de vie avec le groupe par défaut.
    @Test func savesReadsAndDeletes() {
        let store = SecretStore(account: "test-\(UUID().uuidString)", accessGroup: nil)
        defer { store.delete() }
        #expect(store.read() == nil)
        #expect(store.save("s3cret") == errSecSuccess)
        #expect(store.read() == "s3cret")
        #expect(store.save("autre") == errSecSuccess)
        #expect(store.read() == "autre")
        store.delete()
        #expect(store.read() == nil)
    }
}

extension SummaryStoreTests {
    @Test func onlyReuseSuccessfulRecentReads() throws {
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        let file = FileManager.default.temporaryDirectory.appendingPathComponent(suite)
        defer {
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: file)
        }
        let store = SummaryStore(defaults: defaults, fileURL: file)
        let now = Date()
        store.lastFetch = now
        #expect(!store.recentRead(now: now))
        try store.save(SummaryTests.fixture())
        #expect(store.recentRead(now: now + 1))
        #expect(!store.recentRead(now: now + 6))
        store.lastError = "échec"
        #expect(!store.recentRead(now: now + 1))
    }
}
