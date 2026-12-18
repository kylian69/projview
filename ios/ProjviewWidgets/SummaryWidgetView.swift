import AppIntents
import SwiftUI
import WidgetKit

/// Choisit la vue selon le format demandé par iOS.
struct SummaryWidgetView: View {
    let entry: SummaryEntry
    @Environment(\.widgetFamily) private var family

    var body: some View {
        Group {
            switch family {
            case .accessoryCircular: CircularView(entry: entry)
            case .accessoryRectangular: RectangularView(entry: entry)
            case .accessoryInline: InlineView(entry: entry)
            case .systemSmall: SmallView(entry: entry)
            case .systemMedium: ListView(entry: entry, rows: 3)
            default: ListView(entry: entry, rows: 7)
            }
        }
        .containerBackground(.fill.tertiary, for: .widget)
    }
}

/// Petit : compteurs, session la plus urgente, bouton. Un petit widget n'a
/// qu'une zone touchable : tout le widget ouvre la session mise en avant.
struct SmallView: View {
    let entry: SummaryEntry

    var body: some View {
        let top = entry.summary?.displayed(limit: 1).first
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text("projview").font(.caption.bold())
                Spacer()
                RefreshButton()
            }
            if let s = entry.summary {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text("\(s.waiting)").font(.largeTitle.bold()).widgetAccentable()
                        .foregroundStyle(s.waiting > 0 ? .orange : .primary)
                    Text("en attente\n\(s.active) actives").font(.caption2)
                        .foregroundStyle(.secondary)
                }
                if let top {
                    Label(top.project, systemImage: top.state.symbol)
                        .font(.caption).lineLimit(1)
                }
            } else {
                Text("Aucun résumé").font(.caption).foregroundStyle(.secondary)
            }
            Spacer(minLength: 0)
            FreshnessView(entry: entry)
        }
        .widgetURL(top.map { DeepLink.session(id: $0.id).url } ?? DeepLink.home.url)
    }
}

/// Moyen et grand : liste des sessions, chacune avec son lien.
struct ListView: View {
    let entry: SummaryEntry
    let rows: Int

    var body: some View {
        VStack(alignment: .leading, spacing: rows > 3 ? 6 : 3) {
            HStack {
                Text("projview").font(.caption.bold())
                if let s = entry.summary {
                    Text("· \(s.waiting) en attente · \(s.active) actives")
                        .font(.caption).foregroundStyle(.secondary)
                }
                Spacer()
                // Essai : lancer la Live Activity sans ouvrir l'application.
                Button(intent: StartActivityIntent(sessionID: nil)) {
                    Image(systemName: "dot.radiowaves.left.and.right").font(.caption)
                }
                .buttonStyle(.plain)
                RefreshButton()
            }
            if let s = entry.summary, !s.sessions.isEmpty {
                ForEach(s.displayed(limit: rows)) { session in
                    Link(destination: DeepLink.session(id: session.id).url) {
                        SessionLine(session: session, detailed: rows > 3)
                    }
                }
            } else {
                Text("Aucune session").font(.caption).foregroundStyle(.secondary)
            }
            Spacer(minLength: 0)
            FreshnessView(entry: entry)
        }
        .widgetURL(DeepLink.home.url)
    }
}

struct SessionLine: View {
    let session: SessionSummary
    let detailed: Bool

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: session.state.symbol)
                .foregroundStyle(session.state.needsAction ? .orange : .secondary)
                .widgetAccentable()
                .frame(width: 16)
            Image(systemName: session.agent.symbol).font(.caption2).foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 0) {
                Text(session.project).font(.caption.bold()).lineLimit(1)
                if detailed {
                    Text(details).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                }
            }
            Spacer(minLength: 4)
            if let r = session.resumeAt, r > .now {
                // Compte à rebours calculé par iOS, sans actualisation.
                Text(timerInterval: Date.now...r).font(.caption.monospacedDigit())
                    .multilineTextAlignment(.trailing).frame(maxWidth: 64)
            } else if let pct = session.contextPct {
                Gauge(value: min(pct, 100), in: 0...100) { EmptyView() }
                    .gaugeStyle(.accessoryLinearCapacity).frame(width: 44)
                Text("\(Int(pct.rounded()))%").font(.caption2.monospacedDigit())
            }
        }
    }

    private var details: String {
        var parts = [session.state.label + (session.waitingKind.map { " (\($0))" } ?? "")]
        if let t = session.tokens { parts.append("\(t.formatted(.number.notation(.compactName))) tok") }
        if let c = session.costUsd { parts.append(c.formatted(.currency(code: "USD"))) }
        return parts.joined(separator: " · ")
    }
}

struct RefreshButton: View {
    var body: some View {
        Button(intent: RefreshIntent()) {
            Image(systemName: "arrow.clockwise").font(.caption)
        }
        .buttonStyle(.plain)
    }
}

/// Âge de la dernière donnée : `Text(…, style: .relative)` avance tout seul.
struct FreshnessView: View {
    let entry: SummaryEntry

    var body: some View {
        HStack(spacing: 3) {
            if entry.error != nil {
                Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
            }
            if let d = entry.lastFetch {
                Text("Lu il y a \(Text(d, style: .relative))")
            } else {
                Text("jamais lu")
            }
            if entry.network { Image(systemName: "network") }
        }
        .font(.caption2).foregroundStyle(.secondary).lineLimit(1)
    }
}
