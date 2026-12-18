import SwiftUI
import WidgetKit

// Écran verrouillé : rendu monochrome par iOS, donc tout passe par la forme
// (symbole, chiffre) et non par la couleur. Pas de bouton ici : un toucher
// ouvre l'application.

/// Circulaire : nombre de sessions en attente, sinon nombre d'actives.
struct CircularView: View {
    let entry: SummaryEntry

    var body: some View {
        let s = entry.summary
        let waiting = s?.waiting ?? 0
        ZStack {
            AccessoryWidgetBackground()
            VStack(spacing: 0) {
                Image(systemName: waiting > 0 ? "hand.raised.fill" : "bolt.fill")
                    .font(.caption2)
                Text(s.map { "\(waiting > 0 ? waiting : $0.active)" } ?? "–")
                    .font(.title3.bold()).widgetAccentable()
            }
        }
        .widgetURL(urlForTop(entry))
    }
}

/// Rectangulaire : compteurs, session la plus urgente, compte à rebours de
/// reprise ou âge de la donnée.
struct RectangularView: View {
    let entry: SummaryEntry

    var body: some View {
        let s = entry.summary
        let top = s?.displayed(limit: 1).first
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 3) {
                Image(systemName: "rectangle.3.group")
                Text(s.map { "\($0.waiting) attente · \($0.active) actives" } ?? "projview")
            }
            .font(.headline).widgetAccentable().lineLimit(1)
            if let top {
                Label("\(top.project) · \(top.state.label)", systemImage: top.state.symbol)
                    .lineLimit(1)
            }
            if let s, let r = s.nextResume(after: .now) {
                HStack(spacing: 3) {
                    Image(systemName: "hourglass")
                    Text(timerInterval: Date.now...r).monospacedDigit()
                }
            } else if let d = entry.lastFetch {
                HStack(spacing: 3) {
                    if entry.error != nil { Image(systemName: "exclamationmark.triangle") }
                    Text(d, style: .relative)
                }
                .foregroundStyle(.secondary)
            }
        }
        .font(.caption)
        .frame(maxWidth: .infinity, alignment: .leading)
        .widgetURL(urlForTop(entry))
    }
}

/// En ligne (au-dessus de l'heure) : une seule ligne de texte.
struct InlineView: View {
    let entry: SummaryEntry

    var body: some View {
        if let s = entry.summary {
            Label(s.waiting > 0 ? "\(s.waiting) en attente · \(s.active) actives"
                                : "\(s.active) sessions actives",
                  systemImage: s.waiting > 0 ? "hand.raised.fill" : "bolt.fill")
        } else {
            Label("projview", systemImage: "rectangle.3.group")
        }
    }
}

private func urlForTop(_ entry: SummaryEntry) -> URL {
    entry.summary?.displayed(limit: 1).first.map { DeepLink.session(id: $0.id).url }
        ?? DeepLink.home.url
}
