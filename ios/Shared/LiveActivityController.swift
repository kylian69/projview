import ActivityKit
import Foundation

/// Lance, met à jour et arrête les Live Activities locales. Appelé par
/// l'application (boutons, actualisation, réveil en arrière-plan) et par
/// `StartActivityIntent`, qu'iOS exécute dans le processus de l'application.
/// Chaque opération est notée dans le journal.
enum LiveActivityController {
    typealias Attributes = ProjviewActivityAttributes
    /// Au-delà, iOS marque l'activité comme périmée (`context.isStale`).
    static let staleAfter: TimeInterval = 15 * 60

    /// Activités encore affichées. `Activity.activities` garde aussi celles
    /// qu'iOS a terminées (par exemple à la réinstallation de l'application) :
    /// les mettre à jour n'a aucun effet, il faut en lancer une nouvelle.
    static var running: [Activity<Attributes>] {
        Activity<Attributes>.activities.filter { $0.activityState == .active || $0.activityState == .stale }
    }

    static var enabled: Bool { ActivityAuthorizationInfo().areActivitiesEnabled }

    /// Échéance de péremption : heure de la donnée + 15 min, mais jamais dans
    /// le passé. Essai sur l'iPhone (18/12/2026) : une activité lancée avec
    /// une `staleDate` déjà passée est acceptée par iOS (état `active`) mais
    /// n'est affichée nulle part. Une donnée déjà vieille est alors signalée
    /// par la vue (`ContentState.isOld`), et iOS prend le relais 15 min plus tard.
    static func content(_ state: Attributes.ContentState, now: Date = .now)
        -> ActivityContent<Attributes.ContentState> {
        let fromData = min(state.generatedAt, now).addingTimeInterval(staleAfter)
        let stale = fromData > now.addingTimeInterval(60) ? fromData : now.addingTimeInterval(staleAfter)
        return ActivityContent(state: state, staleDate: stale)
    }

    /// Lance une activité (vue globale si `sessionID == nil`). S'il y en a
    /// déjà une pour la même cible, elle est mise à jour au lieu d'être doublée.
    @discardableResult
    static func start(sessionID: String?, store: SummaryStore = SummaryStore(),
                      log: EventLog = EventLog()) async throws -> String {
        let state = Attributes.ContentState(summary: store.load(), sessionID: sessionID)
        let target = sessionID.map { "session \($0)" } ?? "vue globale"
        if let existing = running.first(where: { $0.attributes.sessionID == sessionID }) {
            await existing.update(content(state))
            log.append(.app, "Live Activity déjà lancée (\(target), \(existing.activityState)) : mise à jour")
            return existing.id
        }
        do {
            let activity = try Activity.request(
                attributes: Attributes(sessionID: sessionID),
                content: content(state), pushType: nil)
            ActivityCensus.recordStart(id: activity.id)
            log.append(.app, "Live Activity lancée (\(target)), \(running.count) en cours, "
                       + "état \(activity.activityState)")
            return activity.id
        } catch {
            log.append(.app, "Live Activity refusée (\(target)) : \(error.localizedDescription)")
            throw error
        }
    }

    /// Met à jour toutes les activités avec le résumé courant.
    static func updateAll(store: SummaryStore = SummaryStore(), log: EventLog = EventLog(),
                          source: LogEntry.Source = .app) async {
        let list = running
        guard !list.isEmpty else { return }
        let summary = store.load()
        for a in list {
            await a.update(content(.init(summary: summary, sessionID: a.attributes.sessionID)))
        }
        log.append(source, "Live Activity mise à jour (\(list.count))")
    }

    static func endAll(log: EventLog = EventLog()) async {
        let list = running
        for a in list { await a.end(nil, dismissalPolicy: .immediate) }
        log.append(.app, "Live Activity arrêtée (\(list.count))")
    }
}
