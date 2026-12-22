import ActivityKit
import Foundation

/// Relevé des Live Activities pour mesurer leur durée de vie réelle
/// (limite de 8 h, puis 4 h sur l'écran verrouillé). L'heure de lancement
/// est gardée dans l'App Group ; le relevé est écrit au premier plan.
enum ActivityCensus {
    private static let key = "activityStarts"

    static func recordStart(id: String, at date: Date = .now,
                            defaults: UserDefaults = AppGroup.defaults) {
        var starts = defaults.dictionary(forKey: key) as? [String: Double] ?? [:]
        starts[id] = date.timeIntervalSince1970
        defaults.set(starts, forKey: key)
    }

    static func start(id: String, defaults: UserDefaults = AppGroup.defaults) -> Date? {
        (defaults.dictionary(forKey: key) as? [String: Double])?[id].map(Date.init(timeIntervalSince1970:))
    }

    /// « 3 h 05 », « 12 min ».
    static func age(_ seconds: TimeInterval) -> String {
        let minutes = max(0, Int(seconds / 60))
        if minutes < 60 { return "\(minutes) min" }
        return String(format: "%d h %02d", minutes / 60, minutes % 60)
    }

    /// Écrit une ligne par activité connue d'iOS, puis oublie les lancements
    /// dont iOS ne garde plus trace.
    static func log(_ log: EventLog = EventLog(), now: Date = .now,
                    defaults: UserDefaults = AppGroup.defaults) {
        var starts = defaults.dictionary(forKey: key) as? [String: Double] ?? [:]
        let all = Activity<ProjviewActivityAttributes>.activities
        if all.isEmpty {
            log.append(.app, "relevé Live Activity : aucune connue d'iOS"
                       + (starts.isEmpty ? "" : " (\(starts.count) lancement(s) noté(s) disparu(s))"))
        }
        for a in all {
            let target = a.attributes.sessionID.map { "session \($0)" } ?? "vue globale"
            let since = starts[a.id].map {
                ", lancée il y a " + age(now.timeIntervalSince1970 - $0)
            } ?? ", heure de lancement inconnue"
            log.append(.app, "relevé Live Activity (\(target)) : \(a.activityState)\(since)")
        }
        let known = Set(all.map(\.id))
        starts = starts.filter { known.contains($0.key) }
        defaults.set(starts, forKey: key)
    }
}
