import SwiftUI

struct SettingsView: View {
    let model: AppModel
    @State private var draft: Connection
    @State private var busy = false
    @State private var message: String?
    @Environment(\.dismiss) private var dismiss

    init(model: AppModel) {
        self.model = model
        _draft = State(initialValue: Connection.saved(model.store, model.secrets))
    }

    var body: some View {
        Form {
            Section("Serveur") {
                address("Réseau local", $draft.localURL)
                address("Tunnel HTTPS", $draft.tunnelURL)
                Button("Rétablir les adresses autorisées") {
                    draft.localURL = Connection.local
                    draft.tunnelURL = Connection.tunnel
                }
            }
            if Connection.local == Connection.server {
                Section("projview") {
                    SecureField("Jeton mobile", text: $draft.bearer)
                }
                Section {
                    SecureField("Identifiant du client", text: $draft.clientID)
                    SecureField("Secret du client", text: $draft.clientSecret)
                } header: {
                    Text("Cloudflare Access")
                } footer: {
                    Text("Laissez les deux champs vides pour utiliser uniquement le réseau local.")
                }
            } else {
                Text("Résumé d’essai du MacBook · aucun identifiant envoyé.")
            }
            Section {
                Button {
                    busy = true
                    message = nil
                    let settings = draft
                    Task {
                        defer { busy = false }
                        do {
                            let client = SummaryClient(store: model.store, secrets: model.secrets, log: model.log)
                            message = try await client.fetch(from: .app, trial: settings).message
                        } catch { message = error.localizedDescription }
                    }
                } label: {
                    HStack {
                        Text("Essayer")
                        if busy { Spacer(); ProgressView() }
                    }
                }
                if let message { Text(message).font(.callout) }
                Button("Enregistrer", action: save)
            }
            if let expiry = AppExpiry.current {
                Section {
                    LabeledContent("Expire le", value: expiry.formatted(date: .abbreviated, time: .shortened))
                } footer: {
                    Text("Un rappel est prévu 24 h avant, si les notifications sont autorisées.")
                }
            }
        }
        .navigationTitle("Réglages")
        .autocorrectionDisabled()
        .textInputAutocapitalization(.never)
        .disabled(busy)
    }

    private func address(_ title: String, _ text: Binding<String>) -> some View {
        VStack(alignment: .leading) {
            Text(title).font(.caption).foregroundStyle(.secondary)
            TextField(title, text: text, axis: .vertical).keyboardType(.URL)
        }
    }

    private func save() {
        do {
            try draft.validate()
            if !draft.fixture {
                guard draft.clientID.isEmpty == draft.clientSecret.isEmpty else {
                    message = "Renseignez les deux champs Access ou laissez-les vides."
                    return
                }
                let keys = model.secrets
                guard keys.save(draft.bearer) == 0,
                      keys.accessID.save(draft.clientID) == 0,
                      keys.accessSecret.save(draft.clientSecret) == 0 else {
                    message = "Enregistrement incomplet dans le trousseau."
                    return
                }
                model.store.summaryURL = URL(string: draft.localURL)
                model.store.defaults.set(draft.tunnelURL, forKey: "tunnelURL")
            }
            Task { await model.refresh() }
            dismiss()
        } catch { message = error.localizedDescription }
    }
}
