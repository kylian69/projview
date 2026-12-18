import AuthenticationServices
import SwiftUI

/// Section « Essais d'accès » (étude 11.1, étape 7). Ne modifie rien côté
/// serveur ni Cloudflare : lit `/api/health` (public sur le réseau local,
/// derrière Access par le tunnel) et ouvre la page de connexion Access.
struct AccessTestsSection: View {
    let model: AppModel
    @Environment(\.webAuthenticationSession) private var webAuth
    @State private var running = false
    @State private var results: [String] = []

    var body: some View {
        Section {
            Button("Réseau local : /api/health", systemImage: "wifi") {
                run { [await AccessProbe.probe(AccessProbe.lanHealth, label: "réseau local")] }
            }
            Button("Access sans connexion : /api/health", systemImage: "lock") {
                run {
                    [await AccessProbe.probe(AccessProbe.accessHealth, label: "Access, sans connexion")]
                }
            }
            Button("Connexion Access (navigateur intégré)", systemImage: "person.badge.key") {
                run { await loginThenProbe() }
            }
            ForEach(results, id: \.self) { Text($0).font(.caption) }
        } header: {
            Text("Essais d'accès")
        } footer: {
            Text("Connexion Access : connecte-toi, puis ferme la fenêtre avec « Annuler » "
                 + "une fois la page projview affichée. L'app vérifie ensuite si elle "
                 + "peut réutiliser la connexion.")
        }
        .disabled(running)
    }

    private func run(_ body: @escaping () async -> [String]) {
        running = true
        Task {
            results = await body()
            running = false
            model.reloadFromStore()
        }
    }

    /// Ouvre projview.lumero.fr dans le navigateur intégré, session partagée
    /// avec Safari. Access ne renverra jamais vers `projview://` : la fenêtre
    /// se ferme par « Annuler », ce qui est l'issue attendue.
    private func loginThenProbe() async -> [String] {
        let log = model.log
        var out: [String] = []
        log.append(.app, "connexion Access : ouverture du navigateur intégré")
        do {
            let url = try await webAuth.authenticate(using: AccessProbe.accessHome,
                                                     callbackURLScheme: AppGroup.urlScheme,
                                                     preferredBrowserSession: .shared)
            out.append("navigateur fermé par un rappel \(url.scheme ?? "?")://")
        } catch let e as ASWebAuthenticationSessionError where e.code == .canceledLogin {
            out.append("navigateur fermé par l'utilisateur")
        } catch {
            out.append("navigateur : \(error.localizedDescription)")
        }
        log.append(.app, "connexion Access : " + out[0])
        let names = AccessProbe.cookieNames(for: AccessProbe.accessHome, log: log)
        out.append("cookies de l'app : " + (names.isEmpty ? "aucun" : names.joined(separator: ", ")))
        out.append(await AccessProbe.probe(AccessProbe.accessHealth, label: "Access, après connexion"))
        return out
    }
}
