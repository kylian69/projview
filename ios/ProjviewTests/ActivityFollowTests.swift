import Foundation
import Testing
@testable import ProjviewApp

struct ActivityFollowTests {
    typealias State = ProjviewActivityAttributes.ContentState
    static let now = SessionDisplayTests.now

    static func action(_ phase: ActivityFollow.Phase, hours: Double, auto: Bool = true, present: Bool = true,
                       install: String = "A", pause: ActivityFollow.Pause? = nil) -> ActivityFollow.Action {
        ActivityFollow(sessionID: "s", activityID: "a", startedAt: now - hours * 3600, install: "A", pause: pause)
            .action(phase: phase, install: install, auto: auto, present: present, now: now)
    }

    @Test(arguments: [ActivityFollow.Phase.active, .stale], [true, false])
    func runningIsUpdatedThenRenewed(phase: ActivityFollow.Phase, auto: Bool) {
        #expect(Self.action(phase, hours: 3.9, auto: auto) == .update)
        #expect(Self.action(phase, hours: 4, auto: auto) == .replace)
        #expect(Self.action(phase, hours: 9, auto: auto) == .replace)
        // Rien à montrer de neuf : on garde la carte et son dernier état.
        #expect(Self.action(phase, hours: 5, auto: auto, present: false) == .update)
    }

    @Test(arguments: [1.0, 5, 9])
    func endedBySystemIsRelaunched(hours: Double) {
        #expect(Self.action(.ended, hours: hours) == .relaunch)
        #expect(Self.action(.ended, hours: hours, auto: false) == .pause(.stopped))
        #expect(Self.action(.ended, hours: hours, present: false) == .pause(.gone))
    }

    @Test(arguments: [ActivityFollow.Phase.dismissed, .unknown])
    func vanishedDependsOnAge(phase: ActivityFollow.Phase) {
        #expect(Self.action(phase, hours: 2) == .pause(.removed))
        #expect(Self.action(phase, hours: 7.9) == .pause(.removed))
        #expect(Self.action(phase, hours: 8) == .relaunch)
        #expect(Self.action(phase, hours: 8, auto: false) == .pause(.stopped))
        // Réinstallation : l'arrêt n'est pas volontaire.
        #expect(Self.action(phase, hours: 2, install: "B") == .relaunch)
    }

    @Test func removedByHandNeverComesBackAlone() {
        for phase in [ActivityFollow.Phase.ended, .dismissed, .unknown] {
            #expect(Self.action(phase, hours: 30, install: "B", pause: .removed) == .pause(.removed))
            #expect(Self.action(phase, hours: 2, pause: .stopped) == .relaunch)
            #expect(Self.action(phase, hours: 2, pause: .gone) == .relaunch)
        }
    }

    @Test func storeKeepsOneFollowPerTargetAndForgetsOnStop() throws {
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = FollowStore(defaults: defaults)
        #expect(store.all.isEmpty && store.autoResume)
        store.save(ActivityFollow(sessionID: nil, activityID: "1", startedAt: Self.now, install: "A"))
        store.save(ActivityFollow(sessionID: "s", activityID: "2", startedAt: Self.now, install: "A"))
        store.save(ActivityFollow(sessionID: nil, activityID: "3", startedAt: Self.now, install: "A"))
        #expect(Set(store.all.map(\.activityID)) == ["2", "3"])
        #expect(ActivityFollow.message(for: store.all) == nil)
        store.pause("s", .stopped)
        #expect(ActivityFollow.message(for: store.all)?.contains("8 h") == true)
        store.autoResume = false
        #expect(!FollowStore(defaults: defaults).autoResume)
        store.clear()
        #expect(store.all.isEmpty)
    }

    @Test func goneSessionKeepsLastKnownState() {
        let before = State(summary: SessionDisplayTests.summary([SessionDisplayTests.session("a", .working)]),
                           sessionID: "a")
        #expect(before.gone == nil)
        let later = SessionDisplayTests.summary([SessionDisplayTests.session("b", .idle)], at: Self.now + 60)
        let after = State(summary: later, sessionID: "a", previous: before)
        #expect(after.sessions == before.sessions && after.gone == true)
        #expect(after.generatedAt == Self.now + 60)
        #expect(State(summary: nil, sessionID: "a", previous: before) == before)
        let back = State(summary: SessionDisplayTests.summary([SessionDisplayTests.session("a", .idle)]),
                         sessionID: "a", previous: after)
        #expect(back.gone == nil && back.top?.state == .idle)
    }

    @Test func activityLinksOpenTheSession() {
        let url = DeepLink.session(id: "codex-1").activityURL
        #expect(DeepLink(url: url) == .session(id: "codex-1"))
        #expect(DeepLink.isFromActivity(url))
        #expect(!DeepLink.isFromActivity(DeepLink.session(id: "codex-1").url))
        #expect(DeepLink(url: DeepLink.home.activityURL) == .home)
    }
}
