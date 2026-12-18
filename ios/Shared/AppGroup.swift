import Foundation

/// Identifiants partagés entre l'application et l'extension.
enum AppGroup {
    static let id = "group.fr.lumero.projview"
    /// Tâche `BGAppRefreshTask`, déclarée dans `BGTaskSchedulerPermittedIdentifiers`.
    static let refreshTaskID = "fr.lumero.projview.refresh"
    /// Schéma d'URL propre (pas de liens universels avec un compte gratuit).
    static let urlScheme = "projview"

    /// Dossier commun à l'application et à l'extension. Sans le droit App Group
    /// (tests, simulateur sans signature), repli sur un dossier propre au
    /// processus : rien n'est partagé, mais rien n'échoue.
    static var containerURL: URL {
        if let url = FileManager.default.containerURL(
            forSecurityApplicationGroupIdentifier: id) {
            return url
        }
        let base = FileManager.default.urls(for: .applicationSupportDirectory,
                                            in: .userDomainMask)[0]
        let url = base.appendingPathComponent("projview", isDirectory: true)
        try? FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
        return url
    }

    /// Réglages communs (URL du résumé, URL de la PWA).
    static var defaults: UserDefaults {
        UserDefaults(suiteName: id) ?? .standard
    }

    /// Groupe de trousseau partagé, lu dans l'Info.plist où Xcode a remplacé
    /// `$(AppIdentifierPrefix)` par le Team ID. Absent : trousseau par défaut.
    static var keychainGroup: String? {
        guard let g = Bundle.main.object(forInfoDictionaryKey: "ProjviewKeychainGroup") as? String,
              !g.isEmpty, !g.contains("$(") else { return nil }
        return g
    }
}
