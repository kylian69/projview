import Foundation
import Testing
@testable import ProjviewApp

struct ActivityStateTests {
    typealias State = ProjviewActivityAttributes.ContentState
    static let now = SessionDisplayTests.now

    @Test func globalViewKeepsThreeMostUsefulSessions() {
        let summary = SessionDisplayTests.summary([
            SessionDisplayTests.session("a", .working),
            SessionDisplayTests.session("b", .working),
            SessionDisplayTests.session("c", .waiting),
            SessionDisplayTests.session("d", .idle, pinned: true),
        ])
        let st = State(summary: summary, sessionID: nil)
        #expect(st.sessions.map(\.id) == ["c", "d", "a"])
        #expect(st.top?.id == "c")
        #expect(st.active == 4)
    }

    @Test func followedSessionAloneOrEmptyWhenGone() {
        let summary = SessionDisplayTests.summary([
            SessionDisplayTests.session("a", .working),
            SessionDisplayTests.session("b", .limited),
        ])
        #expect(State(summary: summary, sessionID: "b").sessions.map(\.id) == ["b"])
        #expect(State(summary: summary, sessionID: "zz").sessions.isEmpty)
        #expect(State(summary: nil, sessionID: nil).sessions.isEmpty)
    }

    /// ActivityKit refuse un état de plus de 4 Ko : pire cas, 3 sessions
    /// pleines, encodé comme le fait ActivityKit (JSON).
    @Test func worstCaseStateFitsInFourKilobytes() throws {
        let sessions = (0..<8).map { i in
            SessionSummary(
                id: "codex-019b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f\(10 + i)", agent: .codex,
                project: String(repeating: "projet-au-nom-long-", count: 3) + "\(i)",
                branch: "claude/" + String(repeating: "branche-longue-", count: 4),
                state: .waiting, waitingKind: "permission", contextPct: 99.9,
                tokens: 1_234_567, costUsd: 123.45, startedAt: Self.now,
                lastEventAt: Self.now, resumeAt: Self.now,
                limitedUntil: Self.now, pinned: true,
                remoteId: "session_" + String(repeating: "A", count: 64))
        }
        let summary = Summary(generatedAt: Self.now, waiting: 8, active: 8, sessions: sessions)
        var st = State(summary: summary, sessionID: nil)
        st.gone = true
        #expect(st.sessions.count == State.maxSessions)
        let data = try JSONEncoder().encode(st)
        #expect(data.count < Summary.maxBytes, "état de \(data.count) octets")
    }

    @Test func staleDateFollowsDataTime() {
        let old = Self.now.addingTimeInterval(-38 * 60)
        let st = State(summary: SessionDisplayTests.summary([], at: old), sessionID: nil)
        // Donnée déjà vieille : jamais de date passée (iOS n'afficherait rien).
        #expect(LiveActivityController.content(st, now: Self.now).staleDate
                == Self.now.addingTimeInterval(15 * 60))
        #expect(st.isOld(at: Self.now))
        let recent = State(summary: SessionDisplayTests.summary([], at: Self.now - 300),
                           sessionID: nil)
        #expect(LiveActivityController.content(recent, now: Self.now).staleDate
                == Self.now.addingTimeInterval(10 * 60))
        #expect(!recent.isOld(at: Self.now))
        let future = State(summary: SessionDisplayTests.summary([], at: Self.now + 600),
                           sessionID: nil)
        #expect(LiveActivityController.content(future, now: Self.now).staleDate
                == Self.now.addingTimeInterval(15 * 60))
    }

    @Test func censusAgeIsReadable() {
        #expect(ActivityCensus.age(-5) == "0 min")
        #expect(ActivityCensus.age(12 * 60 + 30) == "12 min")
        #expect(ActivityCensus.age(8 * 3600 + 5 * 60) == "8 h 05")
    }
}
