import Foundation
import Testing
@testable import ProjviewApp

struct SessionDisplayTests {
    static let now = Date(timeIntervalSince1970: 1_797_000_000)

    static func session(_ id: String, _ state: SessionState, pinned: Bool = false,
                        resume: Date? = nil) -> SessionSummary {
        SessionSummary(id: id, agent: .claude, project: "p-\(id)", state: state,
                       waitingKind: nil, contextPct: nil, tokens: nil, costUsd: nil,
                       startedAt: now, lastEventAt: now, resumeAt: resume, pinned: pinned)
    }

    static func summary(_ sessions: [SessionSummary], at date: Date = now) -> Summary {
        Summary(generatedAt: date, waiting: 0, active: sessions.count, sessions: sessions)
    }

    @Test func actionFirstThenPinnedThenServerOrder() {
        let s = Self.summary([
            Self.session("a", .working),
            Self.session("b", .idle, pinned: true),
            Self.session("c", .waiting),
            Self.session("d", .working),
            Self.session("e", .error),
        ])
        #expect(s.displayed(limit: 10).map(\.id) == ["c", "e", "b", "a", "d"])
        #expect(s.displayed(limit: 2).map(\.id) == ["c", "e"])
        #expect(s.displayed(limit: 0).isEmpty)
        #expect(s.displayed(limit: -1).isEmpty)
    }

    @Test func nextResumeIgnoresPastDates() {
        let s = Self.summary([
            Self.session("a", .limited, resume: Self.now.addingTimeInterval(-60)),
            Self.session("b", .limited, resume: Self.now.addingTimeInterval(900)),
            Self.session("c", .limited, resume: Self.now.addingTimeInterval(300)),
            Self.session("d", .working),
        ])
        #expect(s.nextResume(after: Self.now) == Self.now.addingTimeInterval(300))
        #expect(Self.summary([Self.session("x", .working)]).nextResume(after: Self.now) == nil)
    }

    @Test func staleAfterFifteenMinutes() {
        let s = Self.summary([], at: Self.now)
        #expect(!s.isStale(at: Self.now.addingTimeInterval(14 * 60)))
        #expect(s.isStale(at: Self.now.addingTimeInterval(16 * 60)))
    }

    @Test func everyStateHasLabelAndSymbol() {
        let all: [SessionState] = [.working, .waiting, .idle, .error, .limited,
                                   .silent, .closed, .unknown]
        #expect(Set(all.map(\.label)).count == all.count)
        #expect(all.allSatisfy { !$0.symbol.isEmpty })
        #expect(all.filter(\.needsAction) == [.waiting, .error])
    }
}
