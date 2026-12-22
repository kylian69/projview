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
                .padding(.horizontal, 14).padding(.vertical, 8)
                // Trois sessions occupent 156 des 160 points permis par iOS.
                .dynamicTypeSize(...DynamicTypeSize.large)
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
                    RefreshActivityButton()
                }
                DynamicIslandExpandedRegion(.center) {
                    Text(top?.project ?? "projview").font(.headline).lineLimit(1)
                }
                DynamicIslandExpandedRegion(.bottom) {
                    VStack(alignment: .leading, spacing: 4) {
                        if let top { ActivitySessionRow(session: top, gone: s.gone == true) }
                        else { EmptyFollow(state: s, followed: ctx.attributes.sessionID) }
                        Freshness(generatedAt: s.generatedAt, stale: ctx.isStale || s.isOld())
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
        (a.sessionID ?? s.top?.id).map { DeepLink.session(id: $0).activityURL }
            ?? DeepLink.home.activityURL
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
            Image(systemName: "circle.dotted").foregroundStyle(.secondary)
        }
    }
}

/// Carte de l'écran verrouillé, 160 points de haut au plus : l'heure de la
/// donnée est dans l'en-tête pour laisser la place à trois sessions.
struct LockScreenCard: View {
    let state: ProjviewActivityAttributes.ContentState
    let stale: Bool
    let followed: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack {
                VStack(alignment: .leading, spacing: 0) {
                    Text("\(state.waiting) à traiter · " + state.active.counted("active", "actives"))
                        .font(.caption.bold())
                    Freshness(generatedAt: state.generatedAt, stale: stale)
                }
                Spacer()
                RefreshActivityButton()
            }
            if state.sessions.isEmpty { EmptyFollow(state: state, followed: followed) }
            ForEach(state.sessions) { session in
                Link(destination: DeepLink.session(id: session.id).activityURL) {
                    ActivitySessionRow(session: session, gone: state.gone == true)
                }
            }
        }
    }
}

struct RefreshActivityButton: View {
    var body: some View {
        Button(intent: RefreshActivityIntent()) {
            Image(systemName: "arrow.clockwise").font(.caption.bold())
        }
        .buttonStyle(.bordered).buttonBorderShape(.circle).controlSize(.small)
        .accessibilityLabel("Actualiser")
    }
}

struct EmptyFollow: View {
    let state: ProjviewActivityAttributes.ContentState
    let followed: String?

    var body: some View {
        Text(followed == nil ? "Aucune session" : "Plus dans le résumé")
            .font(.caption).foregroundStyle(.secondary)
    }
}

/// Projet et branche, état ou motif d'attente, agent, jauge, durée ou compte
/// à rebours. Ni prompt, ni commande, ni chemin.
struct ActivitySessionRow: View {
    let session: SessionSummary
    var gone = false

    private var status: String { gone ? "Plus dans le résumé" : session.statusLabel.sentenceCased }

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: session.state.symbol)
                .foregroundStyle(session.state.needsAction && !gone ? .orange : .secondary)
                .frame(width: 18)
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 6) {
                    Text(session.project).font(.subheadline.bold()).lineLimit(1)
                    Spacer(minLength: 4)
                    time
                    if let pct = session.contextPct {
                        Gauge(value: min(max(pct, 0), 100), in: 0...100) { EmptyView() }
                            .gaugeStyle(.accessoryLinearCapacity).frame(width: 36)
                            .accessibilityLabel("Contexte")
                    }
                }
                HStack(spacing: 4) {
                    Image(systemName: session.agent.symbol).accessibilityLabel(session.agent.label)
                    Text(status).layoutPriority(1)
                    if let branch = session.branch, !branch.isEmpty {
                        Text("· \(branch)").truncationMode(.middle)
                    }
                }
                .font(.caption2).foregroundStyle(.secondary).lineLimit(1)
            }
        }
        // Dans un lien, le texte prendrait sinon la couleur d'accent.
        .foregroundStyle(Color.primary)
    }

    @ViewBuilder private var time: some View {
        if !gone, let c = session.countdown, c.date > .now {
            Label { Text(timerInterval: Date.now...c.date).monospacedDigit() }
                icon: { Image(systemName: c.symbol).accessibilityLabel(c.label) }
                .font(.caption).frame(maxWidth: 80)
        } else {
            // Durée depuis le début de la session, calculée par iOS ; heure du
            // dernier événement pour une session au repos, très longue ou absente.
            Group {
                if !gone, session.showsElapsed(at: .now) { Text(session.startedAt, style: .timer) }
                else { Text(session.lastEventAt, style: .time) }
            }
            .font(.caption.monospacedDigit())
            .multilineTextAlignment(.trailing).lineLimit(1).minimumScaleFactor(0.7)
            .frame(maxWidth: 68, alignment: .trailing)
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
