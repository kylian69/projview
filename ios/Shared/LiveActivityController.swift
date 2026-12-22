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

    /// Lance une activité (vue globale si `sessionID == nil`) et mémorise ce
    /// suivi. S'il y en a déjà une pour la même cible, elle est mise à jour.
    @discardableResult
    static func start(sessionID: String?, store: SummaryStore = SummaryStore(),
                      follows: FollowStore = FollowStore(), log: EventLog = EventLog()) async throws -> String {
        if let existing = running.first(where: { $0.attributes.sessionID == sessionID }) {
            await update(existing, store.load())
            log.append(.app, "Live Activity déjà lancée (\(name(sessionID)), \(existing.activityState)) : mise à jour")
            return existing.id
        }
        let id = try launch(sessionID, store.load(), follows, log)
        await removeOthers(sessionID, keeping: id)
        return id
    }

    /// Demande une activité neuve, sans regarder celles qui existent.
    private static func launch(_ sessionID: String?, _ summary: Summary?, _ follows: FollowStore,
                               _ log: EventLog, previous: Attributes.ContentState? = nil) throws -> String {
        do {
            let state = Attributes.ContentState(summary: summary, sessionID: sessionID, previous: previous)
            let activity = try Activity.request(
                attributes: Attributes(sessionID: sessionID),
                content: content(state), pushType: nil)
            ActivityCensus.recordStart(id: activity.id)
            follows.save(ActivityFollow(sessionID: sessionID, activityID: activity.id, startedAt: .now,
                                        install: FollowStore.currentInstall))
            log.append(.app, "Live Activity lancée (\(name(sessionID))), \(running.count) en cours, "
                       + "état \(activity.activityState)")
            return activity.id
        } catch {
            log.append(.app, "Live Activity refusée (\(name(sessionID))) : \(error.localizedDescription)")
            throw error
        }
    }

    /// Retire les autres cartes de la même cible, y compris celles qu'iOS a
    /// arrêtées et laissées figées sur l'écran verrouillé.
    private static func removeOthers(_ sessionID: String?, keeping id: String?) async {
        for a in Activity<Attributes>.activities where a.attributes.sessionID == sessionID && a.id != id {
            await a.end(nil, dismissalPolicy: .immediate)
        }
    }

    private static func name(_ sessionID: String?) -> String { sessionID.map { "session \($0)" } ?? "vue globale" }

    private static func update(_ activity: Activity<Attributes>, _ summary: Summary?) async {
        await activity.update(content(.init(summary: summary, sessionID: activity.attributes.sessionID,
                                            previous: activity.content.state)))
    }

    /// À l'ouverture de l'app, après la lecture du serveur : met à jour,
    /// remplace, relance ou met en pause chaque suivi mémorisé.
    static func reconcile(store: SummaryStore = SummaryStore(), follows: FollowStore = FollowStore(),
                          log: EventLog = EventLog(), now: Date = .now) async {
        let summary = store.load()
        // Activité lancée par une version qui ne mémorisait pas le suivi.
        for a in running where !follows.all.contains(where: { $0.sessionID == a.attributes.sessionID }) {
            follows.save(ActivityFollow(sessionID: a.attributes.sessionID, activityID: a.id,
                                        startedAt: ActivityCensus.start(id: a.id) ?? now,
                                        install: FollowStore.currentInstall))
        }
        for follow in follows.all {
            let target = follow.sessionID
            let current = running.first { $0.attributes.sessionID == target }
                ?? Activity<Attributes>.activities.first { $0.id == follow.activityID }
            let present = target == nil || summary?.sessions.contains { $0.id == target } == true
            let action = follow.action(phase: phase(current?.activityState), install: FollowStore.currentInstall,
                                       auto: follows.autoResume, present: present, now: now)
            log.append(.app, "suivi (\(name(target))) : \(action.label)")
            switch action {
            case .update:
                guard let current else { continue }
                await update(current, summary)
                follows.save(ActivityFollow(sessionID: target, activityID: current.id,
                                            startedAt: follow.startedAt, install: follow.install))
            case .replace, .relaunch:
                // La neuve d'abord : si iOS la refuse, l'ancienne reste.
                if let id = try? launch(target, summary, follows, log, previous: current?.content.state) {
                    await removeOthers(target, keeping: id)
                } else if action == .replace, let current {
                    await update(current, summary)
                } else {
                    follows.pause(target, .stopped)
                }
            case .pause(let reason):
                follows.pause(target, reason)
                await removeOthers(target, keeping: nil)
            }
        }
    }

    private static func phase(_ state: ActivityState?) -> ActivityFollow.Phase {
        switch state {
        case nil: .unknown
        case .stale: .stale
        case .ended: .ended
        case .dismissed: .dismissed
        default: .active
        }
    }

    /// Reprend les suivis interrompus (« Reprendre le suivi »).
    static func resume(store: SummaryStore = SummaryStore(), follows: FollowStore = FollowStore(),
                       log: EventLog = EventLog()) async {
        for follow in follows.all where follow.pause != nil {
            _ = try? await start(sessionID: follow.sessionID, store: store, follows: follows, log: log)
        }
    }

    /// Met à jour toutes les activités avec le résumé courant.
    /// - Returns: nombre d'activités vues par ce processus.
    @discardableResult
    static func updateAll(store: SummaryStore = SummaryStore(), log: EventLog = EventLog(),
                          source: LogEntry.Source = .app) async -> Int {
        let list = running
        guard !list.isEmpty else { return 0 }
        let summary = store.load()
        for a in list { await update(a, summary) }
        log.append(source, "Live Activity mise à jour (\(list.count))")
        return list.count
    }

    /// Arrêt demandé par Kylian : oublie aussi les suivis à reprendre.
    static func endAll(follows: FollowStore = FollowStore(), log: EventLog = EventLog()) async {
        follows.clear()
        let list = Activity<Attributes>.activities
        for a in list { await a.end(nil, dismissalPolicy: .immediate) }
        log.append(.app, "Live Activity arrêtée (\(list.count))")
    }
}
