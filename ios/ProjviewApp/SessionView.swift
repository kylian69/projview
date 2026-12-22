import SwiftUI

/// Page minimale d'une session, ouverte par `projview://session/<id>`.
/// Le détail reste dans la PWA : le bouton l'ouvre dans Safari (cookies à
/// part de ceux de la PWA installée, connexion Access à refaire au besoin).
struct SessionView: View {
    let model: AppModel
    let sessionID: String
    @Environment(\.openURL) private var openURL

    private var session: SessionSummary? {
        model.summary?.sessions.first { $0.id == sessionID }
    }

    var body: some View {
        Form {
            if let s = session {
                Section {
                    LabeledContent("Projet", value: s.project)
                    if let b = s.branch, !b.isEmpty { LabeledContent("Branche", value: b) }
                    LabeledContent("Agent", value: s.agent == .codex ? "Codex" : "Claude Code")
                    LabeledContent("État", value: s.state.label
                                   + (s.state == .waiting ? " · \(s.statusLabel)" : ""))
                    if let pct = s.contextPct {
                        LabeledContent("Contexte") {
                            ProgressView(value: min(pct, 100), total: 100) {
                                Text("\(Int(pct.rounded())) %")
                            }
                        }
                    }
                    if let t = s.tokens { LabeledContent("Tokens", value: t.formatted()) }
                    if let c = s.costUsd {
                        LabeledContent("Coût", value: c.formatted(.currency(code: "USD")))
                    }
                    LabeledContent("Durée") {
                        Text(timerInterval: s.startedAt...Date.distantFuture, countsDown: false)
                            .monospacedDigit()
                    }
                    if let c = s.countdown, c.date > .now {
                        LabeledContent(c.label) {
                            Text(timerInterval: Date.now...c.date).monospacedDigit()
                        }
                    }
                    LabeledContent("Dernier événement",
                                   value: s.lastEventAt.formatted(date: .omitted, time: .standard))
                }
            } else {
                Section {
                    Text("Session absente du dernier résumé.").foregroundStyle(.secondary)
                    Text(sessionID).font(.caption.monospaced()).textSelection(.enabled)
                }
            }
            Section {
                Button("Suivre cette session", systemImage: "dot.radiowaves.left.and.right") {
                    Task { await model.startActivity(sessionID: sessionID) }
                }
                if let link = session.flatMap(ExternalLink.init) {
                    Button("Ouvrir dans \(link.app)", systemImage: "arrow.up.forward.app") {
                        Task { await model.openExternal(link) }
                    }
                }
                if let url = DeepLink.webURL(base: model.store.webURL, sessionID: sessionID) {
                    Button("Ouvrir dans projview", systemImage: "safari") { openURL(url) }
                }
            } footer: {
                if let d = model.lastFetch {
                    Text("Données du \(d.formatted(date: .abbreviated, time: .standard))")
                }
            }
        }
        .navigationTitle(session?.project ?? "Session")
        .navigationBarTitleDisplayMode(.inline)
    }
}
