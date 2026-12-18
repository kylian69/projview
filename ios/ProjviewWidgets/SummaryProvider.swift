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
struct SummaryProvider: TimelineProvider {
    let kind: String
    let network: Bool
    var store = SummaryStore()
    var log = EventLog()

    /// Prochaine actualisation demandée ; iOS l'avance ou la retarde à sa
    /// guise (budget de 40 à 70 par jour et par widget).
    static let refreshInterval: TimeInterval = 15 * 60

    func placeholder(in context: Context) -> SummaryEntry { .preview(network: network) }

    func getSnapshot(in context: Context, completion: @escaping (SummaryEntry) -> Void) {
        completion(context.isPreview ? .preview(network: network) : current())
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<SummaryEntry>) -> Void) {
        Task {
            log.append(.widget, "getTimeline \(kind) \(context.family.logName)")
            if network {
                _ = try? await SummaryClient(store: store, log: log).fetch(from: .widget)
            }
            let entry = current()
            completion(Timeline(entries: [entry],
                                policy: .after(entry.date.addingTimeInterval(Self.refreshInterval))))
        }
    }

    private func current() -> SummaryEntry {
        SummaryEntry(date: .now, summary: store.load(), lastFetch: store.lastFetch,
                     error: store.lastError, network: network)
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

extension Summary {
    /// Résumé fictif pour la galerie de widgets et les aperçus.
    static var preview: Summary {
        let now = Date.now
        func s(_ id: String, _ agent: Agent, _ project: String, _ state: SessionState,
               pct: Double?, cost: Double?, resume: Date? = nil, pinned: Bool = false) -> SessionSummary {
            SessionSummary(id: id, agent: agent, project: project, state: state,
                           waitingKind: state == .waiting ? "permission" : nil,
                           contextPct: pct, tokens: 182_000, costUsd: cost,
                           startedAt: now.addingTimeInterval(-3_600), lastEventAt: now,
                           resumeAt: resume, pinned: pinned)
        }
        return Summary(generatedAt: now, waiting: 1, active: 4, sessions: [
            s("a1", .claude, "projview", .waiting, pct: 42, cost: 1.84),
            s("a2", .codex, "homelab_infra", .working, pct: 67, cost: nil, pinned: true),
            s("a3", .claude, "programmesenclair", .limited, pct: 88, cost: 4.10,
              resume: now.addingTimeInterval(5_400)),
            s("a4", .claude, "cerveau", .idle, pct: 12, cost: 0.22),
        ])
    }
}
