import AppIntents
import WidgetKit

/// Bouton « Actualiser » de la carte et de l'îlot étendu. Une
/// `LiveActivityIntent` s'exécute dans le processus de l'application, seul à
/// pouvoir mettre l'activité à jour ; compilée dans les deux cibles.
struct RefreshActivityIntent: LiveActivityIntent {
    static let title: LocalizedStringResource = "Actualiser le suivi projview"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        let log = EventLog()
        log.append(.app, "bouton actualiser de la Live Activity")
        _ = try? await SummaryClient(log: log).fetch(from: .app)
        await LiveActivityController.updateAll(log: log)
        WidgetCenter.shared.reloadAllTimelines()
        return .result()
    }
}
