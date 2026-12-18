import SwiftUI

/// Page unique de la preuve de concept : réglages, résumé, journal.
struct ContentView: View {
    @Bindable var model: AppModel
    @State private var secretText = ""
    @State private var message: String?

    var body: some View {
        NavigationStack {
            Form {
                summarySection
                activitySection
                settingsSection
                journalSection
            }
            .navigationTitle("projview")
            .navigationDestination(item: $model.openedSession) { id in
                SessionView(model: model, sessionID: id)
            }
            .refreshable { await model.refresh() }
            .alert("Réglages", isPresented: Binding(
                get: { message != nil }, set: { if !$0 { message = nil } })) {
                Button("OK") {}
            } message: { Text(message ?? "") }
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
            Button("Mettre à jour", systemImage: "arrow.triangle.2.circlepath") {
                Task { await model.updateActivities() }
            }
            .disabled(model.activityCount == 0)
            Toggle("Péremption depuis la donnée", isOn: Binding(
                get: { LiveActivityController.staleFromData },
                set: { LiveActivityController.staleFromData = $0; model.reloadFromStore() }))
            Toggle("Îlot compact en texte", isOn: Binding(
                get: { LiveActivityController.compactText },
                set: { LiveActivityController.compactText = $0; model.reloadFromStore() }))
            Button("Arrêter", systemImage: "stop.circle", role: .destructive) {
                Task { await model.endActivities() }
            }
            .disabled(model.activityCount == 0)
        } header: {
            Text("Live Activity")
        } footer: {
            Text(model.activitiesEnabled
                 ? "\(model.activityCount) en cours. Mise à jour seulement quand l'application tourne."
                 : "Live Activities désactivées dans Réglages > projview.")
        }
    }

    private var settingsSection: some View {
        Section("Réglages") {
            TextField("URL du résumé", text: $model.summaryURLText)
                .keyboardType(.URL).textInputAutocapitalization(.never).autocorrectionDisabled()
            TextField("URL de projview (PWA)", text: $model.webURLText)
                .keyboardType(.URL).textInputAutocapitalization(.never).autocorrectionDisabled()
            Button("Enregistrer les adresses") {
                message = model.saveSettings() ?? "Adresses enregistrées."
            }
            SecureField(model.hasSecret ? "Secret enregistré (remplacer)" : "Secret de l'appareil",
                        text: $secretText)
                .textInputAutocapitalization(.never).autocorrectionDisabled()
            Button("Enregistrer le secret") {
                model.saveSecret(secretText)
                secretText = ""
            }
            .disabled(secretText.isEmpty)
            if model.hasSecret {
                Button("Effacer le secret", role: .destructive) { model.forgetSecret() }
            }
        }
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
                Text(session.project).lineLimit(1)
                Text(session.state.rawValue + (session.waitingKind.map { " · \($0)" } ?? ""))
                    .font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            if let pct = session.contextPct {
                Text("\(Int(pct.rounded())) %").monospacedDigit().foregroundStyle(.secondary)
            }
        }
    }
}
