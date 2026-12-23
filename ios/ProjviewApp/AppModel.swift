import Foundation
import Observation
import UIKit
import WidgetKit

/// État de la page unique de l'application.
@MainActor
@Observable
final class AppModel {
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
    /// Suivis mémorisés, dont ceux qui attendent « Reprendre le suivi ».
    var follows: [ActivityFollow] = []
    var paused: Bool { follows.contains { $0.pause != nil } }
    var autoResume = true {
        didSet { if autoResume != oldValue { followStore.autoResume = autoResume } }
    }
    private var opening = false

    let store: SummaryStore
    let secrets: SecretStore
    let log: EventLog
    private var followStore: FollowStore { FollowStore(defaults: store.defaults) }

    init(store: SummaryStore = SummaryStore(), secrets: SecretStore = SecretStore(),
         log: EventLog = EventLog()) {
        self.store = store
        self.secrets = secrets
        self.log = log
        reloadFromStore()
    }

    /// Relit ce qu'un réveil en arrière-plan a pu écrire entre-temps.
    func reloadFromStore() {
        summary = store.load()
        lastFetch = store.lastFetch
        lastError = store.lastError
        logEntries = Array(log.entries().suffix(200).reversed())
        mirrorLog()
        activityCount = LiveActivityController.running.count
        activitiesEnabled = LiveActivityController.enabled
        follows = followStore.all
        autoResume = followStore.autoResume
    }

    /// Passage au premier plan : relit le serveur, puis met à jour, remplace
    /// ou relance la Live Activity, et recharge les widgets.
    func didBecomeActive() async {
        guard !opening else { return }
        opening = true
        loading = true
        defer { opening = false; loading = false }
        _ = try? await SummaryClient(store: store, secrets: secrets, log: log).fetch(from: .app)
        await LiveActivityController.reconcile(store: store, follows: followStore, log: log)
        // Sans attendre : la question posée par iOS ne doit rien bloquer.
        Task { [log] in await ExpiryReminder.schedule(ask: true, log: log) }
        WidgetCenter.shared.reloadAllTimelines()
        reloadFromStore()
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
        let origin = DeepLink.isFromActivity(url) ? " (Live Activity)" : ""
        switch link {
        case .home:
            openedSession = nil
            log.append(.link, "ouverture de l'accueil\(origin)")
        case .session(let id):
            openedSession = id
            log.append(.link, "ouverture de la session \(id)\(origin)")
        }
        reloadFromStore()
    }

    /// Ouvre la conversation dans l'app Claude ou ChatGPT, sinon dans Safari.
    func openExternal(_ link: ExternalLink) async {
        let inApp = await UIApplication.shared.open(link.url, options: [.universalLinksOnly: true])
        if !inApp { await UIApplication.shared.open(link.url) }
        log.append(.link, "ouverture dans \(link.app) : " + (inApp ? "app" : "app absente, Safari"))
        reloadFromStore()
    }

    func startActivity(sessionID: String?) async {
        _ = try? await LiveActivityController.start(sessionID: sessionID, store: store,
                                                       follows: followStore, log: log)
        reloadFromStore()
    }

    func resumeActivities() async {
        await LiveActivityController.resume(store: store, follows: followStore, log: log)
        reloadFromStore()
    }

    func endActivities() async {
        await LiveActivityController.endAll(follows: followStore, log: log)
        reloadFromStore()
    }

    #if DEBUG
    /// Essai sur le simulateur (`-projviewDemo`) : range le résumé fictif et
    /// lance la Live Activity globale, sans serveur.
    func runDemoIfAsked() async {
        let args = ProcessInfo.processInfo.arguments
        guard args.contains("-projviewDemo") else { return }
        var demo = Summary.preview
        // `-projviewDemoStale` : résumé vieux de 38 min (données périmées).
        if args.contains("-projviewDemoStale") { demo.generatedAt -= 38 * 60 }
        try? store.save(Summary.encoder.encode(demo))
        store.lastFetch = .now
        log.append(.app, "démo : résumé fictif rangé")
        await startActivity(sessionID: nil)
    }
    #endif

    /// Copie du journal dans `Documents/journal.txt`, que le MacBook peut lire
    /// (`devicectl device copy from --domain-type appDataContainer`) : le
    /// dossier de l'App Group, lui, ne lui est pas accessible.
    private func mirrorLog() {
        guard let docs = FileManager.default.urls(for: .documentDirectory,
                                                  in: .userDomainMask).first else { return }
        try? Data(log.exportText().utf8).write(to: docs.appendingPathComponent("journal.txt"),
                                               options: .atomic)
    }

    func clearLog() {
        log.clear()
        reloadFromStore()
    }
}
