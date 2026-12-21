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

struct WidgetScopeTests {
    @Test func filtersAndCounts() throws {
        var summary = try Summary.decoder.decode(Summary.self, from: SummaryTests.fixture())
        summary.active = 20
        #expect(WidgetScope.all.apply(to: summary).active == 20)
        let project = WidgetScope.project("projview").apply(to: summary)
        #expect(project.active == 2 && project.waiting == 1)
        let id = summary.sessions[0].id
        #expect(WidgetScope.session(id).apply(to: summary).sessions == [summary.sessions[0]])
        #expect(WidgetScope.session("missing").apply(to: summary).sessions.isEmpty)
        summary.sessions[0].state = .closed
        let pins = WidgetScope.pinned.apply(to: summary)
        #expect(pins.sessions.count == 1 && pins.active == 0 && pins.waiting == 0)
        for option in [WidgetScope.all, .pinned, .project("a/b"), .session(id)] {
            #expect(WidgetScope(id: option.id) == option)
        }
    }
}

extension SessionDisplayTests {
    @Test func hidesCodexCostsAndBoundsGauge() throws {
        var row = try Summary.decoder.decode(Summary.self, from: SummaryTests.fixture()).sessions[0]
        #expect(row.statusLabel == "permission")
        row.agent = .codex
        let label = row.usageLabel
        row.costUsd = nil
        #expect(!label.isEmpty && row.usageLabel == label)
        row.contextPct = -1
        #expect(row.percent == 0)
        row.contextPct = 101
        #expect(row.percent == 100)
    }
}
