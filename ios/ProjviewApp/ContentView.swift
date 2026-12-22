import SwiftUI

struct ContentView: View {
    @Bindable var model: AppModel
    var body: some View {
        NavigationStack {
            Form {
                NavigationLink {
                    SettingsView(model: model)
                } label: {
                    Label("Réglages", systemImage: "gearshape")
                }
                summarySection
                activitySection
                journalSection
            }
            .navigationTitle("projview")
            .navigationDestination(item: $model.openedSession) { id in
                SessionView(model: model, sessionID: id)
            }
            .refreshable { await model.refresh() }

        }
    }

    private var summarySection: some View {
        Section {
            if let s = model.summary {
                LabeledContent("Actives", value: "\(s.active)")
                LabeledContent("En attente", value: "\(s.waiting)")
                ForEach(s.sessions) { session in
                    Button { model.openedSession = session.id } label: {
                        SessionRow(session: session)
                    }
                    .tint(.primary)
                }
            } else {
                Text("Aucun résumé reçu").foregroundStyle(.secondary)
            }
            if let error = model.lastError {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(.orange)
            }
            Button {
                Task { await model.refresh() }
            } label: {
                Label(model.loading ? "Actualisation…" : "Actualiser",
                      systemImage: "arrow.clockwise")
            }
            .disabled(model.loading)
            Button("Recharger les widgets", systemImage: "square.grid.2x2") {
                model.reloadWidgets()
            }
        } header: {
            Text("Résumé")
        } footer: {
            if let d = model.lastFetch {
                Text("Dernière donnée : \(d.formatted(date: .abbreviated, time: .standard))")
            }
        }
    }

    private var activitySection: some View {
        Section {
            Button("Suivre toutes les sessions", systemImage: "dot.radiowaves.left.and.right") {
                Task { await model.startActivity(sessionID: nil) }
            }
            if model.paused {
                Button("Reprendre le suivi", systemImage: "arrow.counterclockwise") {
                    Task { await model.resumeActivities() }
                }
            }
            Button("Arrêter", systemImage: "stop.circle", role: .destructive) {
                Task { await model.endActivities() }
            }
            .disabled(model.activityCount == 0 && model.follows.isEmpty)
            Toggle("Relancer automatiquement", isOn: $model.autoResume)
        } header: {
            Text("Live Activity")
        } footer: {
            Text(activityStatus)
        }
    }

    private var activityStatus: String {
        guard model.activitiesEnabled else { return "Live Activities désactivées dans Réglages > projview." }
        if let message = ActivityFollow.message(for: model.follows) { return message }
        guard model.activityCount > 0 else { return "Aucun suivi en cours." }
        return "\(model.activityCount.counted("suivi", "suivis")) en cours. Relu à l’ouverture de l’app "
            + "et avec « Actualiser » sur la carte. iOS arrête un suivi après 8 h."
    }

    private var journalSection: some View {
        Section {
            ShareLink(item: model.log.exportText(),
                      preview: SharePreview("Journal projview")) {
                Label("Exporter le journal", systemImage: "square.and.arrow.up")
            }
            ForEach(Array(model.logEntries.enumerated()), id: \.offset) { _, e in
                VStack(alignment: .leading, spacing: 2) {
                    Text("\(e.date.formatted(date: .numeric, time: .standard)) · \(e.source.rawValue)")
                        .font(.caption).foregroundStyle(.secondary)
                    Text(e.message).font(.callout)
                }
            }
            Button("Vider le journal", role: .destructive) { model.clearLog() }
        } header: {
            Text("Journal (200 dernières lignes)")
        }
    }
}

struct SessionRow: View {
    let session: SessionSummary

    var body: some View {
        HStack {
            Image(systemName: session.agent == .codex ? "chevron.left.forwardslash.chevron.right"
                                                      : "sparkle")
            VStack(alignment: .leading) {
                Text(session.title).lineLimit(1)
                Text(session.state.label + (session.state == .waiting ? " · \(session.statusLabel)" : ""))
                    .font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            if let pct = session.contextPct {
                Text("\(Int(pct.rounded())) %").monospacedDigit().foregroundStyle(.secondary)
            }
        }
    }
}
