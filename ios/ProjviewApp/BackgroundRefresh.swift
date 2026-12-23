import BackgroundTasks
import Foundation
import WidgetKit

/// Actualisation en arrière-plan par `BGAppRefreshTask`. iOS décide seul du
/// moment (au plus tôt `interval` après la demande, souvent bien plus tard) :
/// chaque demande et chaque réveil sont notés dans le journal, pour mesurer
/// la fréquence réellement accordée.
enum BackgroundRefresh {
    static let interval: TimeInterval = 15 * 60

    /// Demande le prochain réveil. Une seule demande est gardée par iOS :
    /// en refaire une remplace la précédente.
    static func schedule(log: EventLog = EventLog()) {
        let req = BGAppRefreshTaskRequest(identifier: AppGroup.refreshTaskID)
        req.earliestBeginDate = Date(timeIntervalSinceNow: interval)
        do {
            try BGTaskScheduler.shared.submit(req)
            log.append(.background, "réveil demandé (au plus tôt dans \(Int(interval / 60)) min)")
        } catch {
            // Simulateur : BGTaskScheduler refuse toujours (code 1, indisponible).
            log.append(.background, "demande de réveil refusée : \(error.localizedDescription)")
        }
    }

    /// Corps du réveil, appelé par `.backgroundTask(.appRefresh(…))`.
    static func run(client: SummaryClient = SummaryClient()) async {
        client.log.append(.background, "réveil accordé par iOS")
        // Le suivant d'abord : si iOS coupe la tâche, la chaîne continue.
        schedule(log: client.log)
        _ = try? await client.fetch(from: .background)
        await LiveActivityController.updateAll(store: client.store, log: client.log,
                                               source: .background)
        await ExpiryReminder.schedule(ask: false, log: client.log)
        WidgetCenter.shared.reloadAllTimelines()
    }
}
