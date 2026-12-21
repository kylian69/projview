import Foundation
import WidgetKit

/// Contenu d'un widget à un instant donné.
struct SummaryEntry: TimelineEntry {
    let date: Date
    let summary: Summary?
    /// Heure de la dernière lecture réussie du résumé.
    let lastFetch: Date?
    let error: String?
    /// Vrai pour la variante qui fait sa propre requête réseau.
    let network: Bool
    var scope: WidgetScope = .all

    static func preview(network: Bool = false) -> SummaryEntry {
        SummaryEntry(date: .now, summary: .preview, lastFetch: .now, error: nil, network: network)
    }
}

/// Deux variantes pour l'étude :
/// - `network == false` : lit le résumé que l'application a rangé dans
///   l'App Group (aucune requête depuis le widget) ;
/// - `network == true` : fait sa propre requête à chaque `getTimeline`,
///   pour mesurer ce que iOS laisse faire à une extension.
/// Chaque `getTimeline` est noté dans le journal, avec la taille demandée.
struct SummaryProvider: AppIntentTimelineProvider {
    let kind: String
    let network: Bool
    var store = SummaryStore()
    var log = EventLog()

    /// Prochaine actualisation demandée ; iOS l'avance ou la retarde à sa
    /// guise (budget de 40 à 70 par jour et par widget).
    static let refreshInterval: TimeInterval = 15 * 60

    func placeholder(in context: Context) -> SummaryEntry { .preview(network: network) }

    func snapshot(for configuration: WidgetSelection, in context: Context) async -> SummaryEntry {
        context.isPreview ? .preview(network: network) : current(configuration.scope)
    }

    func timeline(for configuration: WidgetSelection, in context: Context) async -> Timeline<SummaryEntry> {
        log.append(.widget, "getTimeline \(kind) \(context.family.logName)")
        if network {
            _ = try? await SummaryClient(store: store, log: log).fetch(from: .widget)
        }
        let entry = current(configuration.scope)
        return Timeline(entries: [entry], policy: .after(entry.date.addingTimeInterval(Self.refreshInterval)))
    }

    private func current(_ scope: WidgetScope) -> SummaryEntry {
        SummaryEntry(date: .now, summary: store.load().map(scope.apply), lastFetch: store.lastFetch,
                     error: store.lastError, network: network, scope: scope)
    }
}

extension WidgetFamily {
    var logName: String {
        switch self {
        case .systemSmall: "petit"
        case .systemMedium: "moyen"
        case .systemLarge: "grand"
        case .systemExtraLarge: "très grand"
        case .accessoryCircular: "circulaire"
        case .accessoryRectangular: "rectangulaire"
        case .accessoryInline: "en ligne"
        default: "autre"
        }
    }
}
