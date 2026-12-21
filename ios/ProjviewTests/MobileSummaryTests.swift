import Foundation
import Testing
@testable import ProjviewApp

/// Résumé réel produit par les tests Go du serveur (`GET /api/mobile/summary`).
/// Le fichier n'est jamais modifié ici.
struct MobileSummaryTests {
    static func serverFixture() throws -> Data {
        let url = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("tests/fixtures/mobile-summary.json")
        return try Data(contentsOf: url)
    }

    @Test func decodesServerSummary() throws {
        let data = try Self.serverFixture()
        #expect(data.count < Summary.maxBytes)
        let s = try Summary.decoder.decode(Summary.self, from: data)
        #expect(s.sessions.count == 7)
        #expect(s.sessions.count <= Summary.maxSessions)
        #expect(s.waiting == 2 && s.active == 7)

        let codex = try #require(s.sessions.first { $0.agent == .codex })
        #expect(codex.costUsd == nil)
        #expect(codex.tokens == 41200)

        let resuming = try #require(s.sessions.first { $0.project == "outils-maison" })
        #expect(resuming.state == .limited)
        #expect(resuming.countdown?.isResume == true)
        #expect(resuming.countdown?.date == resuming.resumeAt)
        #expect(resuming.limitedUntil != nil)

        let cancelled = try #require(s.sessions.first { $0.project == "archives" })
        #expect(cancelled.resumeAt == nil)
        #expect(cancelled.countdown == .init(date: try #require(cancelled.limitedUntil), isResume: false))
        #expect(cancelled.countdown?.label == "Fin de la limite dans")

        let worktree = try #require(s.sessions.first { $0.branch != nil })
        #expect(worktree.title == "projview · worktree-essai")
        #expect(s.sessions.filter { $0.branch == nil }.allSatisfy { $0.title == $0.project })
        #expect(s.sessions.contains { $0.pinned })
    }

    @Test func waitingLabels() {
        #expect(SessionSummary.waitingLabel("permission") == "permission")
        #expect(SessionSummary.waitingLabel("input") == "question")
        #expect(SessionSummary.waitingLabel("elicitation") == "précision demandée")
        #expect(SessionSummary.waitingLabel("idle") == "attend une réponse")
        #expect(SessionSummary.waitingLabel("nouveau-motif") == "en attente")
        #expect(SessionSummary.waitingLabel(nil) == "en attente")
    }

    @Test func tokenErrorsNameTheMobileToken() {
        #expect(FetchError.token.localizedDescription.contains("Jeton mobile"))
        #expect(FetchError.status(401).localizedDescription.contains("jeton mobile"))
        #expect(FetchError.status(404).localizedDescription.contains("pas encore configuré"))
    }
}

struct WidgetDisplayTests {
    @Test func elapsedOnlyForRecentActiveSessions() throws {
        let s = try Summary.decoder.decode(Summary.self, from: MobileSummaryTests.serverFixture())
        let now = s.generatedAt
        let working = try #require(s.sessions.first { $0.state == .working })
        #expect(working.showsElapsed(at: now))
        #expect(!working.showsElapsed(at: now.addingTimeInterval(2 * 86400)))
        let idle = try #require(s.sessions.first { $0.state == .idle })
        #expect(!idle.showsElapsed(at: now))
        #expect("tour fini".sentenceCased == "Tour fini")
        #expect(1.counted("active", "actives") == "1 active")
        #expect(2.counted("active", "actives") == "2 actives")
        #expect(0.counted("session", "sessions") == "0 session")
    }
}
