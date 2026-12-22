import Foundation
import Testing
@testable import ProjviewApp

struct ExternalLinkTests {
    static let thread = "019b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f23"
    static let remote = "session_01ExempleAbCdEfGhIjKlMn"

    static func link(_ id: String, remote: String? = nil) -> ExternalLink? {
        var session = SessionDisplayTests.session(id, .working)
        session.remoteId = remote
        return ExternalLink(session)
    }

    @Test func serverSummaryGivesLinks() throws {
        let s = try Summary.decoder.decode(Summary.self, from: MobileSummaryTests.serverFixture())
        let links = s.sessions.compactMap(ExternalLink.init)
        #expect(links.map(\.app) == ["Claude", "ChatGPT"])
        #expect(links.map(\.url.absoluteString) == [
            "https://claude.ai/code/\(Self.remote)",
            "https://chatgpt.com/codex/open-app?codex_thread_id=\(Self.thread)",
        ])
    }

    @Test(arguments: [nil, "", "session_", "session_court", "session_" + String(repeating: "a", count: 65),
                      "x" + remote, remote + "\n", remote + "/../x", remote + "?a=b", remote + "#x",
                      "session_01Exemple AbCdEf", "session_01ExempléAbCdEf", "SESSION_01ExempleAbCdEf"])
    func noClaudeLink(remote: String?) {
        #expect(Self.link("0b7c2f4e-6a1d-4c39-9e2a-5f8d1b3c7a90", remote: remote) == nil)
    }

    /// Un identifiant Codex piégé ne retombe pas sur un lien Claude.
    @Test(arguments: ["codex-", "codex-abc", "codex-\(thread)&x=1", "codex-\(thread)\n", "codex-codex-\(thread)",
                      "codex-019b2a7e5c4d7e108f3a2b6c9d0e1f23", "codex-g19b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f23"])
    func noCodexLink(id: String) {
        #expect(Self.link(id, remote: Self.remote) == nil)
    }

    @Test func oldCachedSummaryStaysReadable() throws {
        let text = String(decoding: try MobileSummaryTests.serverFixture(), as: UTF8.self)
        let old = text.replacing(/,\s*"remote_id": "[^"]*"/, with: "")
        #expect(old != text)
        let s = try Summary.decoder.decode(Summary.self, from: Data(old.utf8))
        #expect(s.sessions.count == 7 && s.sessions.allSatisfy { $0.remoteId == nil })
        // Aller-retour par le cache : le champ garde son nom.
        let now = try Summary.decoder.decode(Summary.self, from: Data(text.utf8))
        #expect(try Summary.decoder.decode(Summary.self, from: Summary.encoder.encode(now)) == now)
    }
}
