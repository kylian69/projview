import SwiftUI
import WidgetKit

struct CircularView: View {
    let entry: SummaryEntry

    var body: some View {
        ZStack {
            AccessoryWidgetBackground()
            if let row = entry.top, case .session = entry.scope, let pct = row.percent {
                Gauge(value: Double(pct), in: 0...100) {
                    Image(systemName: entry.stale ? "exclamationmark.triangle" : row.state.symbol)
                } currentValueLabel: {
                    Text("\(pct)%")
                }
                .gaugeStyle(.accessoryCircularCapacity)
            } else {
                let waiting = entry.summary?.waiting ?? 0
                VStack(spacing: 0) {
                    Image(systemName: entry.stale ? "exclamationmark.triangle" :
                            (waiting > 0 ? "hand.raised.fill" : "bolt.fill"))
                        .font(.caption2)
                    Text(entry.summary.map { "\(waiting > 0 ? waiting : $0.active)" } ?? "–")
                        .font(.title3.bold())
                }
            }
        }
        .widgetURL(entry.destination)
    }
}

struct RectangularView: View {
    let entry: SummaryEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            if let row = entry.top {
                HStack(spacing: 4) {
                    Image(systemName: row.state.symbol)
                    Text(row.project).bold()
                    if entry.stale { Image(systemName: "exclamationmark.triangle.fill") }
                }
                Text("\(row.agent.label) · \(row.statusLabel)")
                HStack(spacing: 4) {
                    if let pct = row.percent { ContextBar(percent: pct) }
                    SessionClock(row: row)
                }
            } else {
                Text("projview").bold()
                Text(entry.emptyLabel)
            }
        }
        .font(.caption).lineLimit(1).minimumScaleFactor(0.75)
        .frame(maxWidth: .infinity, alignment: .leading)
        .widgetURL(entry.destination)
    }
}

struct InlineView: View {
    let entry: SummaryEntry

    var body: some View {
        Label(title, systemImage: entry.stale ? "exclamationmark.triangle" :
                (entry.top?.state.symbol ?? "rectangle.3.group"))
            .widgetURL(entry.destination)
    }

    private var title: String {
        guard let s = entry.summary else { return entry.emptyLabel }
        if case .all = entry.scope {
            let active = s.active.counted("active", "actives")
            return s.waiting > 0 ? "\(s.waiting) à traiter · \(active)" : active
        }
        guard let row = entry.top else { return entry.emptyLabel }
        return "\(row.project) · \(row.statusLabel)"
    }
}
