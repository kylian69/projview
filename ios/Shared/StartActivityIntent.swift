import AppIntents
import Foundation

/// Lance la Live Activity depuis un bouton du widget. Une `LiveActivityIntent`
/// est exécutée par iOS dans le processus de l'application (lancée en
/// arrière-plan au besoin) : c'est la seule voie pour démarrer une activité
/// sans ouvrir l'application. Ce fichier est compilé dans les deux cibles,
/// comme l'exige iOS pour une intention utilisée par un widget.
struct StartActivityIntent: LiveActivityIntent {
    static let title: LocalizedStringResource = "Suivre les sessions projview"
    static let isDiscoverable = false

    @Parameter(title: "Session")
    var sessionID: String?

    init() {}

    init(sessionID: String?) {
        self.sessionID = sessionID
    }

    func perform() async throws -> some IntentResult {
        let log = EventLog()
        log.append(.widget, "bouton Live Activity"
                   + (sessionID.map { " (session \($0))" } ?? " (vue globale)"))
        try await LiveActivityController.start(sessionID: sessionID, log: log)
        return .result()
    }
}
