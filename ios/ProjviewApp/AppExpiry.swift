import Foundation
import UserNotifications

/// Date après laquelle iOS refuse d'ouvrir l'app : celle du profil de
/// signature, valable 7 jours avec un compte Apple gratuit.
enum AppExpiry {
    /// Le profil est un message signé qui contient une plist en clair.
    /// Absent sur le simulateur.
    static func date(profile: Data) -> Date? {
        guard let start = profile.range(of: Data("<?xml".utf8)),
              let end = profile.range(of: Data("</plist>".utf8),
                                      in: start.lowerBound..<profile.endIndex),
              let plist = try? PropertyListSerialization.propertyList(
                from: profile[start.lowerBound..<end.upperBound], format: nil) as? [String: Any]
        else { return nil }
        return plist["ExpirationDate"] as? Date
    }

    static var current: Date? {
        guard let url = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
              let data = try? Data(contentsOf: url) else { return nil }
        return date(profile: data)
    }
}

/// Rappel local programmé 24 h avant l'expiration. Il ne dépend ni du MacBook
/// ni du serveur, et reste prévu si l'app n'est plus ouverte.
enum ExpiryReminder {
    static let id = "expiration"
    static let lead: TimeInterval = 24 * 3600

    /// Moment du rappel, ou `nil` s'il est déjà passé.
    static func fireDate(expiry: Date, now: Date = .now) -> Date? {
        let date = expiry.addingTimeInterval(-lead)
        return date > now ? date : nil
    }

    static func content(expiry: Date) -> UNMutableNotificationContent {
        let content = UNMutableNotificationContent()
        content.title = "projview expire bientôt"
        let when = expiry.formatted(.dateTime.weekday(.wide).day().month(.wide).hour().minute()
            .locale(Locale(identifier: "fr_FR")))
        content.body = "L’app s’arrêtera \(when). Déverrouille l’iPhone près du MacBook pour la "
            + "renouveler. Si c’est déjà fait, ouvre-la pour décaler ce rappel."
        content.sound = .default
        return content
    }

    /// Remplace le rappel précédent. `ask` : demander l'autorisation à iOS,
    /// possible seulement avec l'app au premier plan.
    static func schedule(expiry: Date? = AppExpiry.current, ask: Bool, log: EventLog,
                         now: Date = .now) async {
        guard let expiry else { return }
        let center = UNUserNotificationCenter.current()
        if ask { _ = try? await center.requestAuthorization(options: [.alert, .sound]) }
        guard await center.notificationSettings().authorizationStatus == .authorized else {
            log.append(ask ? .app : .background, "rappel d'expiration : notifications refusées")
            return
        }
        guard let fire = fireDate(expiry: expiry, now: now) else {
            center.removePendingNotificationRequests(withIdentifiers: [id])
            return
        }
        let trigger = UNTimeIntervalNotificationTrigger(timeInterval: fire.timeIntervalSince(now),
                                                        repeats: false)
        do {
            try await center.add(UNNotificationRequest(identifier: id, content: content(expiry: expiry),
                                                       trigger: trigger))
            log.append(ask ? .app : .background, "rappel d'expiration prévu le \(fire.formatted(.iso8601))")
        } catch {
            log.append(ask ? .app : .background, "rappel d'expiration impossible : \(error.localizedDescription)")
        }
    }
}
