import ActivityKit
import SwiftUI
import WidgetKit

/// Carte de l'écran verrouillé et Dynamic Island. Aucun accès réseau ici :
/// tout vient de l'état poussé par l'application. Chronomètre et compte à
/// rebours avancent sans mise à jour ; `isStale` signale une donnée périmée.
struct LiveActivityWidget: Widget {
    typealias State = ProjviewActivityAttributes.ContentState

    var body: some WidgetConfiguration {
        ActivityConfiguration(for: ProjviewActivityAttributes.self) { ctx in
            LockScreenCard(state: ctx.state, stale: ctx.isStale || ctx.state.isOld(),
                           followed: ctx.attributes.sessionID)
                .padding(14)
                .activityBackgroundTint(Color.black.opacity(0.35))
                .widgetURL(Self.url(ctx.state, ctx.attributes))
        } dynamicIsland: { ctx in
            let s = ctx.state
            let top = s.top
            return DynamicIsland {
                DynamicIslandExpandedRegion(.leading) {
                    Label("\(s.waiting)", systemImage: "hand.raised.fill")
                        .foregroundStyle(s.waiting > 0 ? .orange : .secondary)
                        .font(.headline)
                }
                DynamicIslandExpandedRegion(.trailing) {
                    Text(s.active.counted("active", "actives")).font(.caption).foregroundStyle(.secondary)
                }
                DynamicIslandExpandedRegion(.center) {
                    Text(top?.project ?? "projview").font(.headline).lineLimit(1)
                }
                DynamicIslandExpandedRegion(.bottom) {
                    VStack(spacing: 4) {
                        if let top { ActivitySessionRow(session: top) }
                        Freshness(generatedAt: s.generatedAt, stale: ctx.isStale || ctx.state.isOld())
                    }
                }
            } compactLeading: {
                Image(systemName: top?.state.symbol ?? "rectangle.3.group")
                    .foregroundStyle(top?.state.needsAction == true ? .orange : .primary)
            } compactTrailing: {
                CompactTrailing(state: s, stale: ctx.isStale || ctx.state.isOld())
            } minimal: {
                if s.waiting > 0 {
                    Text("\(s.waiting)").foregroundStyle(.orange).bold()
                } else {
                    Image(systemName: top?.state.symbol ?? "rectangle.3.group")
                }
            }
            .widgetURL(Self.url(s, ctx.attributes))
            .keylineTint(.orange)
        }
    }

    static func url(_ s: State, _ a: ProjviewActivityAttributes) -> URL {
        (a.sessionID ?? s.top?.id).map { DeepLink.session(id: $0).url } ?? DeepLink.home.url
    }
}

/// Compacte, à droite : anneau de compte à rebours, sinon jauge de contexte ;
/// un symbole si la donnée est périmée. Pas de texte : sur l'écran extérieur
/// de l'iPhone Duo, l'îlot est une capsule verticale étroite où « 63% »
/// devenait « 6… ».
struct CompactTrailing: View {
    let state: ProjviewActivityAttributes.ContentState
    let stale: Bool

    var body: some View {
        if stale {
            Image(systemName: "exclamationmark.arrow.circlepath").foregroundStyle(.yellow)
        } else if let c = state.top?.countdown, c.date > .now {
            ProgressView(timerInterval: Date.now...c.date, countsDown: true) {
                EmptyView()
            } currentValueLabel: { EmptyView() }
                .progressViewStyle(.circular).tint(c.isResume ? .orange : .red)
        } else if let pct = state.top?.contextPct {
            ProgressView(value: min(pct, 100), total: 100)
                .progressViewStyle(.circular).tint(.blue)
        } else {
            Text("\(state.active)").minimumScaleFactor(0.5)
        }
    }
}

struct LockScreenCard: View {
    let state: ProjviewActivityAttributes.ContentState
    let stale: Bool
    let followed: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text("projview").font(.headline)
                Text("· \(state.waiting) à traiter · " + state.active.counted("active", "actives"))
                    .font(.caption).foregroundStyle(.secondary)
                Spacer()
            }
            if state.sessions.isEmpty {
                Text(followed == nil ? "Aucune session" : "Session absente du résumé")
                    .font(.caption).foregroundStyle(.secondary)
            }
            ForEach(state.sessions) { ActivitySessionRow(session: $0) }
            Freshness(generatedAt: state.generatedAt, stale: stale)
        }
    }
}

struct ActivitySessionRow: View {
    let session: SessionSummary

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: session.state.symbol)
                .foregroundStyle(session.state.needsAction ? .orange : .secondary)
                .frame(width: 18)
            Image(systemName: session.agent.symbol).font(.caption2).foregroundStyle(.secondary)
            Text(session.project).font(.subheadline.bold()).lineLimit(1)
            Text(session.state.label).font(.caption).foregroundStyle(.secondary)
            Spacer(minLength: 4)
            if let c = session.countdown, c.date > .now {
                Label { Text(timerInterval: Date.now...c.date).monospacedDigit() }
                    icon: { Image(systemName: c.symbol).accessibilityLabel(c.label) }
                    .font(.caption).frame(maxWidth: 80)
            } else {
                // Durée depuis le début de la session, calculée par iOS ; heure
                // du dernier événement pour une session au repos ou très longue.
                Group {
                    if session.showsElapsed(at: .now) { Text(session.startedAt, style: .timer) }
                    else { Text(session.lastEventAt, style: .time) }
                }
                .font(.caption.monospacedDigit())
                    .multilineTextAlignment(.trailing).frame(maxWidth: 64)
            }
            if let pct = session.contextPct {
                Gauge(value: min(pct, 100), in: 0...100) { EmptyView() }
                    .gaugeStyle(.accessoryLinearCapacity).frame(width: 40)
            }
        }
    }
}

/// Heure de la dernière donnée ; en clair quand iOS la juge périmée.
struct Freshness: View {
    let generatedAt: Date
    let stale: Bool

    var body: some View {
        HStack(spacing: 4) {
            if stale { Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.yellow) }
            Text(stale ? "Données périmées, du" : "Données de")
            Text(generatedAt, style: .time)
        }
        .font(.caption2).foregroundStyle(.secondary)
    }
}
