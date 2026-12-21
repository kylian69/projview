import AppIntents
import SwiftUI
import WidgetKit

struct SummaryWidgetView: View {
    let entry: SummaryEntry
    @Environment(\.widgetFamily) private var family

    var body: some View {
        Group {
            switch family {
            case .accessoryCircular: CircularView(entry: entry)
            case .accessoryRectangular: RectangularView(entry: entry)
            case .accessoryInline: InlineView(entry: entry)
            default: HomeView(entry: entry, small: family == .systemSmall, large: family == .systemLarge)
            }
        }
        .containerBackground(.fill.tertiary, for: .widget)
    }
}

extension SummaryEntry {
    var top: SessionSummary? { summary?.displayed(limit: 1).first }
    var emptyLabel: String { summary == nil ? "Aucun résumé" : scope.empty }
    var destination: URL { top.map { DeepLink.session(id: $0.id).url } ?? DeepLink.home.url }
}

struct HomeView: View {
    let entry: SummaryEntry
    let small: Bool
    let large: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: large ? 7 : 3) {
            HStack(spacing: 5) {
                Text("projview").font(.caption.bold()).widgetAccentable()
                if !small, !large { counts }
                Spacer(minLength: 0)
                if !small {
                    Button(intent: StartActivityIntent(sessionID: nil)) {
                        Image(systemName: "dot.radiowaves.left.and.right")
                    }
                    .accessibilityLabel("Suivre toutes les sessions")
                }
                Button(intent: RefreshIntent()) {
                    Image(systemName: "arrow.clockwise").frame(width: 24, height: 24)
                }
                .accessibilityLabel("Actualiser")
            }
            .buttonStyle(.plain)
            if small || large { counts }
            if let summary = entry.summary, let top = entry.top {
                if small {
                    Spacer(minLength: 0)
                    Label(top.project, systemImage: top.state.symbol).font(.subheadline.bold())
                    Text("\(top.agent.label) · \(top.statusLabel)").font(.caption2)
                    if top.state == .limited {
                        SessionClock(row: top)
                    } else if let pct = top.percent {
                        ContextBar(percent: pct)
                    }
                } else {
                    if large {
                        Link(destination: entry.destination) {
                            FeaturedSession(row: top)
                        }
                    }
                    let rows = summary.displayed(limit: large ? 4 : 3).dropFirst(large ? 1 : 0)
                    ForEach(rows) { row in
                        Link(destination: DeepLink.session(id: row.id).url) {
                            SessionLine(row: row, detailed: large)
                        }
                    }
                }
            } else {
                Spacer(minLength: 0)
                Text(entry.emptyLabel).font(.caption).lineLimit(2)
            }
            Spacer(minLength: 0)
            HStack(spacing: 3) {
                if entry.stale {
                    Image(systemName: "exclamationmark.triangle.fill").widgetAccentable()
                    Text(entry.error == nil ? "Ancien" : "Échec")
                }
                if let date = entry.lastFetch {
                    Text("Lu à \(Text(date, style: .time))")
                } else { Text("Jamais lu") }
                if !small, let total = entry.summary?.sessions.count, total > (large ? 4 : 3) {
                    Spacer()
                    Text("+\(total - (large ? 4 : 3)) autres")
                }
            }
            .font(.caption2).foregroundStyle(.secondary)
        }
        .font(.caption).lineLimit(1).minimumScaleFactor(0.8)
        .widgetURL(small ? entry.destination : DeepLink.home.url)
    }

    @ViewBuilder private var counts: some View {
        if let s = entry.summary {
            HStack(spacing: 6) {
                Label("\(s.waiting)", systemImage: "hand.raised.fill").widgetAccentable()
                    .accessibilityLabel("\(s.waiting) en attente")
                Text("\(s.active) actives")
                if large {
                    let paused = s.sessions.filter { $0.state == .limited }.count
                    Text("· \(paused) en pause")
                }
            }
            .font(large ? .subheadline.bold() : .caption2)
        }
    }
}
