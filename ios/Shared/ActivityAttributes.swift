import ActivityKit
import Foundation

/// Live Activity locale (pas d'APNs avec un compte gratuit) : lancée et mise
/// à jour par l'application seulement, quand elle tourne.
struct ProjviewActivityAttributes: ActivityAttributes {
    /// Session suivie ; `nil` = vue globale des sessions.
    var sessionID: String?

    /// État affiché. Doit rester sous 4 Ko (limite d'ActivityKit) : on n'y
    /// met que la session suivie, ou les 3 plus utiles en vue globale.
    struct ContentState: Codable, Hashable {
        var generatedAt: Date
        var waiting: Int
        var active: Int
        var sessions: [SessionSummary]

        static let maxSessions = 3
    }
}

extension ProjviewActivityAttributes.ContentState {
    /// Construit l'état à partir du résumé. Une session suivie qui a disparu
    /// du résumé donne une liste vide (l'activité affiche « absente »).
    init(summary: Summary?, sessionID: String?) {
        let s = summary ?? Summary(generatedAt: .now, waiting: 0, active: 0, sessions: [])
        generatedAt = s.generatedAt
        waiting = s.waiting
        active = s.active
        if let sessionID {
            sessions = s.sessions.filter { $0.id == sessionID }
        } else {
            sessions = s.displayed(limit: Self.maxSessions)
        }
    }

    /// Donnée de plus de 15 min à l'instant du rendu (en plus de `isStale`
    /// d'iOS, qui ne peut pas partir d'une date passée).
    func isOld(at now: Date = .now) -> Bool {
        now.timeIntervalSince(generatedAt) > LiveActivityController.staleAfter
    }

    /// Session mise en avant (Dynamic Island compacte et minimale).
    var top: SessionSummary? { sessions.first }
}
