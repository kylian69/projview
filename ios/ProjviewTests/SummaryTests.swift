import Foundation
import Testing
@testable import ProjviewApp

struct SummaryTests {
    /// Fichier d'exemple versionné dans `ios/fixtures/`.
    static func fixture() throws -> Data {
        let url = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("fixtures/summary.json")
        return try Data(contentsOf: url)
    }

    @Test func decodesFixture() throws {
        let s = try Summary.decoder.decode(Summary.self, from: Self.fixture())
        #expect(s.sessions.count == 4)
        #expect(s.waiting == 1)
        let codex = try #require(s.sessions.first { $0.agent == .codex })
        #expect(codex.costUsd == nil)
        #expect(codex.state == .working)
        let limited = try #require(s.sessions.first { $0.state == .limited })
        #expect(limited.resumeAt != nil)
        #expect(s.sessions[0].waitingKind == "permission")
    }

    @Test func unknownStateIsTolerated() throws {
        let json = #"""
        {"generated_at":"2026-12-18T10:30:00Z","waiting":0,"active":1,"sessions":[
         {"id":"x","agent":"claude","project":"p","state":"nouvel_etat",
          "started_at":"2026-12-18T10:00:00Z","last_event_at":"2026-12-18T10:00:00Z",
          "pinned":false,"champ_futur":42}]}
        """#
        let s = try Summary.decoder.decode(Summary.self, from: Data(json.utf8))
        #expect(s.sessions[0].state == .unknown)
    }

    /// Pire cas : 8 sessions, tous les champs remplis, noms de projet longs.
    /// Le JSON doit tenir dans les 4 Ko d'une Live Activity.
    @Test func worstCaseFitsInFourKilobytes() throws {
        let now = Date(timeIntervalSince1970: 1_797_000_000)
        let sessions = (0..<Summary.maxSessions).map { i in
            SessionSummary(
                id: "codex-019b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f\(10 + i)",
                agent: i.isMultiple(of: 2) ? .claude : .codex,
                project: String(repeating: "projet-au-nom-long-", count: 3) + "\(i)",
                state: .waiting, waitingKind: "permission",
                contextPct: 99.9, tokens: 1_234_567, costUsd: 123.45,
                startedAt: now, lastEventAt: now, resumeAt: now, pinned: true)
        }
        let summary = Summary(generatedAt: now, waiting: 8, active: 8, sessions: sessions)
        let data = try Summary.encoder.encode(summary)
        #expect(data.count < Summary.maxBytes, "résumé de \(data.count) octets")
        #expect(try Summary.decoder.decode(Summary.self, from: data) == summary)
    }
}

extension SummaryTests {
    @Test func fractionalDates() throws {
        let data = try Self.fixture()
        let original = try Summary.decoder.decode(Summary.self, from: data)
        let raw = String(decoding: data, as: UTF8.self).replacingOccurrences(of: "Z\"", with: ".125Z\"")
        let updated = try Summary.decoder.decode(Summary.self, from: Data(raw.utf8))
        #expect(updated.generatedAt == original.generatedAt.addingTimeInterval(0.125))
        for (a, b) in zip(original.sessions, updated.sessions) {
            #expect(b.startedAt == a.startedAt.addingTimeInterval(0.125))
            #expect(b.lastEventAt == a.lastEventAt.addingTimeInterval(0.125))
            #expect(b.resumeAt == a.resumeAt?.addingTimeInterval(0.125))
        }
    }

    @Test func invalidDate() throws {
        let raw = String(decoding: try Self.fixture(), as: UTF8.self)
            .replacingOccurrences(of: "2026-12-18T12:00:00Z", with: "invalide")
        #expect(throws: DecodingError.self) {
            try Summary.decoder.decode(Summary.self, from: Data(raw.utf8))
        }
    }
}
