import Foundation
import Observation
import WidgetKit

/// État de la page unique de l'application.
@MainActor
@Observable
final class AppModel {
    var summaryURLText: String
    var webURLText: String
    var hasSecret: Bool
    var summary: Summary?
    var lastFetch: Date?
    var lastError: String?
    var loading = false
    var logEntries: [LogEntry] = []
    /// Session ouverte par un lien `projview://session/<id>`.
    var openedSession: String?
    /// Live Activities en cours et autorisation donnée par l'utilisateur.
    var activityCount = 0
    var activitiesEnabled = true

    let store: SummaryStore
    let secrets: SecretStore
    let log: EventLog

    init(store: SummaryStore = SummaryStore(), secrets: SecretStore = SecretStore(),
         log: EventLog = EventLog()) {
        self.store = store
        self.secrets = secrets
        self.log = log
        summaryURLText = store.summaryURL?.absoluteString ?? ""
        webURLText = store.webURL.absoluteString
        hasSecret = secrets.read() != nil
        reloadFromStore()
    }

    /// Relit ce qu'un réveil en arrière-plan a pu écrire entre-temps.
    func reloadFromStore() {
        summary = store.load()
        lastFetch = store.lastFetch
        lastError = store.lastError
        logEntries = Array(log.entries().suffix(200).reversed())
        activityCount = LiveActivityController.running.count
        activitiesEnabled = LiveActivityController.enabled
    }

    /// Enregistre les adresses ; renvoie un message d'erreur s'il y en a une.
    func saveSettings() -> String? {
        if summaryURLText.isEmpty {
            store.summaryURL = nil
        } else if let u = SummaryStore.validURL(summaryURLText) {
            store.summaryURL = u
        } else {
            return "Adresse du résumé invalide (http ou https)."
        }
        guard let w = SummaryStore.validURL(webURLText) else {
            return "Adresse de projview invalide (http ou https)."
        }
        store.webURL = w
        log.append(.app, "réglages enregistrés")
        return nil
    }

    func saveSecret(_ secret: String) {
        let status = secrets.save(secret.trimmingCharacters(in: .whitespacesAndNewlines))
        hasSecret = secrets.read() != nil
        log.append(.app, hasSecret ? "secret enregistré dans le trousseau"
                   : "secret non enregistré (code \(status))")
    }

    func forgetSecret() {
        secrets.delete()
        hasSecret = false
        log.append(.app, "secret effacé")
    }

    func refresh() async {
        loading = true
        defer { loading = false }
        _ = try? await SummaryClient(store: store, secrets: secrets, log: log).fetch(from: .app)
        await LiveActivityController.updateAll(store: store, log: log)
        WidgetCenter.shared.reloadAllTimelines()
        reloadFromStore()
    }

    func reloadWidgets() {
        WidgetCenter.shared.reloadAllTimelines()
        log.append(.app, "widgets rechargés à la demande")
        reloadFromStore()
    }

    func open(_ url: URL) {
        guard let link = DeepLink(url: url) else {
            log.append(.link, "lien refusé")
            return
        }
        switch link {
        case .home:
            openedSession = nil
            log.append(.link, "ouverture de l'accueil")
        case .session(let id):
            openedSession = id
            log.append(.link, "ouverture de la session \(id)")
        }
        reloadFromStore()
    }

    func startActivity(sessionID: String?) async {
        _ = try? await LiveActivityController.start(sessionID: sessionID, store: store, log: log)
        reloadFromStore()
    }

    func updateActivities() async {
        await LiveActivityController.updateAll(store: store, log: log)
        reloadFromStore()
    }

    func endActivities() async {
        await LiveActivityController.endAll(log: log)
        reloadFromStore()
    }

    #if DEBUG
    /// Essai sur le simulateur (`-projviewDemo`) : range le résumé fictif et
    /// lance la Live Activity globale, sans serveur.
    func runDemoIfAsked() async {
        guard ProcessInfo.processInfo.arguments.contains("-projviewDemo") else { return }
        try? store.save(Summary.encoder.encode(Summary.preview))
        store.lastFetch = .now
        log.append(.app, "démo : résumé fictif rangé")
        await startActivity(sessionID: nil)
    }
    #endif

    func clearLog() {
        log.clear()
        reloadFromStore()
    }
}
