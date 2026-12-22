import Foundation
import WidgetKit

/// Contenu d'un widget à un instant donné.
struct SummaryEntry: TimelineEntry {
    let date: Date
    let summary: Summary?
    /// Heure de la dernière lecture réussie du résumé.
    let lastFetch: Date?
    let error: String?
    var scope: WidgetScope = .all

    var stale: Bool { error != nil || summary?.isStale(at: date) == true }

    static func preview() -> SummaryEntry {
        SummaryEntry(date: .now, summary: .preview, lastFetch: .now, error: nil)
    }
}

struct SummaryProvider: AppIntentTimelineProvider {
    var store = SummaryStore()
    var log = EventLog()

    /// Prochaine actualisation demandée ; iOS l'avance ou la retarde à sa
    /// guise (budget de 40 à 70 par jour et par widget).
    static let refreshInterval: TimeInterval = 15 * 60

    func placeholder(in context: Context) -> SummaryEntry { .preview() }

    func snapshot(for configuration: WidgetSelection, in context: Context) async -> SummaryEntry {
        context.isPreview ? .preview() : current(configuration.scope)
    }

    func timeline(for configuration: WidgetSelection, in context: Context) async -> Timeline<SummaryEntry> {
        log.append(.widget, "getTimeline \(context.family.logName)")
        // Un bouton ou une autre famille peut venir de terminer la lecture.
        if !store.recentRead() {
            _ = try? await SummaryClient(store: store, log: log).fetch(from: .widget)
        }
        // Essai de la 11.3 : iOS laisse-t-il l'extension mettre la carte à jour ?
        // À retirer si le journal de l'iPhone montre toujours 0.
        if FollowStore().all.contains(where: { $0.pause == nil }) {
            let seen = await LiveActivityController.updateAll(store: store, log: log, source: .widget)
            if seen == 0 { log.append(.widget, "essai carte depuis le widget : 0 activité visible") }
        }
        let entry = current(configuration.scope)
        return Timeline(entries: [entry], policy: .after(entry.date.addingTimeInterval(Self.refreshInterval)))
    }

    private func current(_ scope: WidgetScope) -> SummaryEntry {
        SummaryEntry(date: .now, summary: store.load().map(scope.apply), lastFetch: store.lastFetch,
                     error: store.lastError, scope: scope)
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
