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

    /// Réglages d'essai (11.1), rangés dans l'App Group.
    static var staleFromData: Bool {
        get { AppGroup.defaults.object(forKey: "staleFromData") as? Bool ?? true }
        set { AppGroup.defaults.set(newValue, forKey: "staleFromData") }
    }
    static var compactText: Bool {
        get { AppGroup.defaults.bool(forKey: "compactText") }
        set { AppGroup.defaults.set(newValue, forKey: "compactText") }
    }

    static var enabled: Bool { ActivityAuthorizationInfo().areActivitiesEnabled }

    /// L'échéance part de l'heure de la donnée (`generatedAt`), pas de la mise
    /// à jour : un résumé déjà vieux est signalé tout de suite. Une donnée
    /// datée du futur (horloges décalées) est bornée à `now`.
    static func content(_ state: Attributes.ContentState, now: Date = .now,
                        fromData: Bool = true) -> ActivityContent<Attributes.ContentState> {
        let base = fromData ? min(state.generatedAt, now) : now
        return ActivityContent(state: state, staleDate: base.addingTimeInterval(staleAfter))
    }

    private static func liveContent(_ state: Attributes.ContentState) -> ActivityContent<Attributes.ContentState> {
        content(state, now: .now, fromData: staleFromData)
    }

    /// Lance une activité (vue globale si `sessionID == nil`). S'il y en a
    /// déjà une pour la même cible, elle est mise à jour au lieu d'être doublée.
    @discardableResult
    static func start(sessionID: String?, store: SummaryStore = SummaryStore(),
                      log: EventLog = EventLog()) async throws -> String {
        let state = Attributes.ContentState(summary: store.load(), sessionID: sessionID)
        let target = sessionID.map { "session \($0)" } ?? "vue globale"
        if let existing = running.first(where: { $0.attributes.sessionID == sessionID }) {
            await existing.update(liveContent(state))
            log.append(.app, "Live Activity déjà lancée (\(target), \(existing.activityState)) : mise à jour")
            return existing.id
        }
        do {
            let activity = try Activity.request(
                attributes: Attributes(sessionID: sessionID, compactText: compactText),
                content: liveContent(state), pushType: nil)
            log.append(.app, "Live Activity lancée (\(target)), \(running.count) en cours, "
                       + "péremption depuis \(staleFromData ? "la donnée" : "maintenant"), "
                       + "îlot \(compactText ? "texte" : "jauge"), "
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
            await a.update(liveContent(.init(summary: summary, sessionID: a.attributes.sessionID)))
        }
        log.append(source, "Live Activity mise à jour (\(list.count))")
    }

    static func endAll(log: EventLog = EventLog()) async {
        let list = running
        for a in list { await a.end(nil, dismissalPolicy: .immediate) }
        log.append(.app, "Live Activity arrêtée (\(list.count))")
    }
}
