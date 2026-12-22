import Foundation

/// Suivi demandé par Kylian, gardé dans l'App Group : iOS arrête une activité
/// après 8 h et peut l'oublier, l'app doit savoir quoi reprendre.
struct ActivityFollow: Codable, Equatable {
    /// Session suivie ; `nil` = vue globale.
    var sessionID: String?
    var activityID: String
    var startedAt: Date
    /// Installation de l'app au lancement : une réinstallation arrête l'activité.
    var install: String
    /// Suivi interrompu, en attente de « Reprendre le suivi ».
    var pause: Pause?

    enum Pause: String, Codable {
        /// Arrêté par iOS, relance automatique coupée ou refusée.
        case stopped
        /// Carte sans doute retirée à la main : jamais de relance automatique.
        case removed
        /// La session suivie n'est plus dans le résumé.
        case gone
    }
}

extension ActivityFollow {
    /// État de l'activité vu par iOS ; `unknown` : iOS ne la connaît plus.
    enum Phase: CaseIterable { case active, stale, ended, dismissed, unknown }
    enum Action: Equatable {
        case update, replace, relaunch, pause(Pause)

        /// Texte du journal.
        var label: String {
            switch self {
            case .update: "mise à jour"
            case .replace: "remplacement après 4 h"
            case .relaunch: "relance"
            case .pause(.stopped): "arrêté par iOS, à reprendre"
            case .pause(.removed): "carte retirée, à reprendre"
            case .pause(.gone): "session absente du résumé, à reprendre"
            }
        }
    }

    /// iOS arrête une activité au bout de 8 h.
    static let systemLimit: TimeInterval = 8 * 3600
    /// À l'ouverture, une activité plus vieille est remplacée par une neuve.
    static let renewAfter: TimeInterval = 4 * 3600

    /// Que faire à l'ouverture de l'app.
    /// - Parameter present: la session suivie est dans le résumé (toujours vrai en vue globale).
    func action(phase: Phase, install current: String, auto: Bool, present: Bool, now: Date) -> Action {
        let age = now.timeIntervalSince(startedAt)
        if phase == .active || phase == .stale {
            return age >= Self.renewAfter && present ? .replace : .update
        }
        if pause == .removed { return .pause(.removed) }
        // `dismissed` : retirée par une personne ou par iOS (documentation
        // d'Apple). Seule la durée les distingue, comme pour `unknown`.
        let bySystem = pause != nil || phase == .ended || age >= Self.systemLimit || install != current
        guard bySystem else { return .pause(.removed) }
        guard present else { return .pause(.gone) }
        return auto ? .relaunch : .pause(.stopped)
    }

    /// Explication affichée dans l'app quand le suivi est interrompu.
    static func message(for follows: [ActivityFollow]) -> String? {
        let pauses = follows.compactMap(\.pause)
        if pauses.contains(.stopped) { return "Suivi arrêté par iOS (8 h au plus, ou réinstallation)." }
        if pauses.contains(.removed) { return "Carte retirée de l’écran verrouillé." }
        if pauses.contains(.gone) { return "La session suivie n’est plus dans le résumé." }
        return nil
    }
}

/// Suivis mémorisés, un par cible, et réglage de la relance automatique.
struct FollowStore {
    var defaults: UserDefaults = AppGroup.defaults
    private static let key = "activityFollows"
    private static let autoKey = "activityAutoResume"

    var all: [ActivityFollow] {
        guard let data = defaults.data(forKey: Self.key) else { return [] }
        return (try? JSONDecoder().decode([ActivityFollow].self, from: data)) ?? []
    }

    var autoResume: Bool {
        get { defaults.object(forKey: Self.autoKey) as? Bool ?? true }
        nonmutating set { defaults.set(newValue, forKey: Self.autoKey) }
    }

    /// Ajoute un suivi, ou remplace celui de la même cible.
    func save(_ follow: ActivityFollow) {
        write(all.filter { $0.sessionID != follow.sessionID } + [follow])
    }

    func pause(_ sessionID: String?, _ reason: ActivityFollow.Pause) {
        guard var follow = all.first(where: { $0.sessionID == sessionID }) else { return }
        follow.pause = reason
        save(follow)
    }

    func clear() { defaults.removeObject(forKey: Self.key) }

    private func write(_ follows: [ActivityFollow]) {
        defaults.set(try? JSONEncoder().encode(follows), forKey: Self.key)
    }

    /// Le dossier de l'app change à chaque installation.
    static var currentInstall: String { Bundle.main.bundleURL.deletingLastPathComponent().lastPathComponent }
}
