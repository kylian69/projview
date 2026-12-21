import Foundation
import Security

/// Secret de l'application (propre à l'appareil, révocable depuis projview),
/// gardé dans le trousseau partagé avec l'extension des widgets. Jamais dans
/// le code, les réglages ni le journal.
struct SecretStore {
    var service = "fr.lumero.projview"
    var account = "summary-secret"
    /// Groupe de trousseau partagé ; `nil` = groupe par défaut de l'application.
    var accessGroup: String? = AppGroup.keychainGroup

    private var baseQuery: [String: Any] {
        var q: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        if let accessGroup { q[kSecAttrAccessGroup as String] = accessGroup }
        return q
    }

    /// Lit le secret ; `nil` s'il n'y en a pas ou si le trousseau refuse.
    func read() -> String? {
        var q = baseQuery
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var out: CFTypeRef?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess,
              let data = out as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    /// Enregistre le secret. Lisible après le premier déverrouillage, pour que
    /// l'actualisation en arrière-plan et les widgets y aient accès ; jamais
    /// synchronisé par iCloud ni restauré sur un autre appareil.
    @discardableResult
    func save(_ secret: String) -> OSStatus {
        guard !secret.isEmpty else {
            let status = delete()
            return status == errSecItemNotFound ? errSecSuccess : status
        }
        let status = SecItemUpdate(baseQuery as CFDictionary,
                                   [kSecValueData as String: Data(secret.utf8)] as CFDictionary)
        guard status == errSecItemNotFound else { return status }
        var q = baseQuery
        q[kSecValueData as String] = Data(secret.utf8)
        q[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        return SecItemAdd(q as CFDictionary, nil)
    }

    @discardableResult
    func delete() -> OSStatus {
        SecItemDelete(baseQuery as CFDictionary)
    }
}
