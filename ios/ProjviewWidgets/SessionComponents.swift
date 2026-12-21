import SwiftUI
import WidgetKit

struct ContextBar: View {
    let percent: Int
    var body: some View {
        HStack(spacing: 4) {
            ProgressView(value: Double(percent), total: 100).widgetAccentable()
            Text("\(percent)%").font(.caption2.monospacedDigit())
        }
        .accessibilityLabel("Contexte utilisé à \(percent) pour cent")
    }
}

struct SessionClock: View {
    let row: SessionSummary
    var body: some View {
        let now = Date.now
        HStack(spacing: 3) {
            if let c = row.countdown, row.state == .limited {
                Image(systemName: c.symbol).accessibilityLabel(c.label)
                if c.date > now {
                    Text(timerInterval: now...c.date, countsDown: true)
                } else { Text(c.doneLabel) }
            } else if row.showsElapsed(at: now) {
                Text(row.startedAt, style: .timer)
            } else if Calendar.current.isDateInToday(row.lastEventAt) {
                Text(row.lastEventAt, style: .time)
            } else {
                Text(row.lastEventAt, format: .dateTime.day().month(.abbreviated))
            }
        }
        .monospacedDigit().multilineTextAlignment(.trailing).frame(width: 76, alignment: .trailing)
    }
}

struct FeaturedSession: View {
    let row: SessionSummary
    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack {
                Label(row.statusLabel.sentenceCased, systemImage: row.state.symbol)
                    .font(.caption.bold()).widgetAccentable()
                Spacer()
                SessionClock(row: row)
            }
            HStack {
                Text(row.title).font(.headline).lineLimit(1)
                Spacer(minLength: 4)
                Text(row.agent == .claude ? "Claude Code" : "Codex").foregroundStyle(.secondary)
            }
            if let pct = row.percent { ContextBar(percent: pct) }
            if !row.usageLabel.isEmpty { Text(row.usageLabel).foregroundStyle(.secondary) }
        }
        .padding(10)
        .background(.primary.opacity(0.07), in: RoundedRectangle(cornerRadius: 13))
    }
}

struct SessionLine: View {
    let row: SessionSummary
    let detailed: Bool
    var body: some View {
        VStack(spacing: 2) {
            HStack(spacing: 5) {
                Image(systemName: row.state.symbol).frame(width: 15).widgetAccentable()
                    .accessibilityLabel(row.statusLabel)
                Text(row.agent.label).font(.caption2).foregroundStyle(.secondary)
                Text(detailed ? row.title : row.project).bold().lineLimit(1).layoutPriority(1)
                Spacer(minLength: 0)
                if !detailed, let pct = row.percent { ContextBar(percent: pct).frame(width: 62) }
                SessionClock(row: row)
            }
            if detailed {
                HStack {
                    Text(row.statusLabel)
                    if !row.usageLabel.isEmpty { Text(row.usageLabel) }
                    Spacer(minLength: 0)
                    if let pct = row.percent { ContextBar(percent: pct).frame(width: 75) }
                }
                .font(.caption2).foregroundStyle(.secondary)
            }
        }
    }
}
