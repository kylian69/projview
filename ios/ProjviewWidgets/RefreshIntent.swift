import AppIntents
import WidgetKit

/// Bouton « actualiser » des widgets. Lancée par un bouton du widget, cette
/// App Intent s'exécute dans l'extension, lit le résumé, puis WidgetKit
/// recharge les widgets sans entamer leur budget quotidien.
struct RefreshIntent: AppIntent {
    static let title: LocalizedStringResource = "Actualiser projview"
    static let description = IntentDescription("Relit le résumé des sessions projview.")
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        let log = EventLog()
        log.append(.widget, "bouton actualiser")
        _ = try? await SummaryClient(log: log).fetch(from: .widget)
        WidgetCenter.shared.reloadTimelines(ofKind: SummaryWidget.kind)
        return .result()
    }
}
